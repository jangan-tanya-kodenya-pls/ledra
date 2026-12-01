package blockchain

import (
	"context"
	"crypto/ed25519"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"sync/atomic"
	"time"
)

// HeadInfo summarizes a node's chain head and status (Section 12.4).
type HeadInfo struct {
	NodeID       string `json:"node_id"`
	LeaderID     string `json:"leader_id"`
	Height       uint64 `json:"height"`
	Hash         string `json:"hash"`
	ForkDetected bool   `json:"fork_detected"`
}

// PeerClient abstracts node-to-node HTTP calls so blockchain does not depend on transport packages.
type PeerClient interface {
	ForwardTx(ctx context.Context, peerURL string, tx Transaction) error
	ProposeBlock(ctx context.Context, peerURL string, block Block) (Vote, error)
	CommitBlock(ctx context.Context, peerURL string, block Block) error
	GetHead(ctx context.Context, peerURL string) (HeadInfo, error)
	GetBlocks(ctx context.Context, peerURL string, from uint64, limit int) ([]Block, error)
}

// ConsensusOptions configures a Consensus node controller.
type ConsensusOptions struct {
	NodeID         string
	LeaderID       string
	PrivKey        ed25519.PrivateKey
	Peers          map[string]string
	Chain          *Chain
	Mempool        *Mempool
	PeerClient     PeerClient
	Logger         *slog.Logger
	BlockInterval  time.Duration
	MaxTxPerBlock  int
	ProposeTimeout time.Duration
	SyncInterval   time.Duration
	NowFn          func() int64
}

// Consensus implements static-leader Proof-of-Authority block production, voting, commit, and sync (Section 8.6 & 8.8).
type Consensus struct {
	nodeID         string
	leaderID       string
	privKey        ed25519.PrivateKey
	peers          map[string]string
	chain          *Chain
	mempool        *Mempool
	peerClient     PeerClient
	logger         *slog.Logger
	blockInterval  time.Duration
	maxTxPerBlock  int
	proposeTimeout time.Duration
	syncInterval   time.Duration
	nowFn          func() int64

	produceMu sync.Mutex
	syncMu    sync.Mutex
	syncCh    chan struct{}

	forkMu       sync.RWMutex
	forkDetected bool
	forkedPeers  map[string]bool

	ready atomic.Bool
}

// NewConsensus creates a Consensus controller.
func NewConsensus(opts ConsensusOptions) *Consensus {
	logger := opts.Logger
	if logger == nil {
		logger = slog.Default()
	}
	nowFn := opts.NowFn
	if nowFn == nil {
		nowFn = func() int64 { return time.Now().UnixMilli() }
	}
	blockInterval := opts.BlockInterval
	if blockInterval <= 0 {
		blockInterval = time.Second
	}
	maxTx := opts.MaxTxPerBlock
	if maxTx <= 0 {
		maxTx = 200
	}
	proposeTimeout := opts.ProposeTimeout
	if proposeTimeout <= 0 {
		proposeTimeout = 2 * time.Second
	}
	syncInterval := opts.SyncInterval
	if syncInterval <= 0 {
		syncInterval = 3 * time.Second
	}
	peersCopy := make(map[string]string, len(opts.Peers))
	for id, u := range opts.Peers {
		if id != opts.NodeID && u != "" {
			peersCopy[id] = u
		}
	}
	mempool := opts.Mempool
	if mempool == nil {
		mempool = NewMempool(defaultMaxMempoolSize)
	}

	return &Consensus{
		nodeID:         opts.NodeID,
		leaderID:       opts.LeaderID,
		privKey:        opts.PrivKey,
		peers:          peersCopy,
		chain:          opts.Chain,
		mempool:        mempool,
		peerClient:     opts.PeerClient,
		logger:         logger,
		blockInterval:  blockInterval,
		maxTxPerBlock:  maxTx,
		proposeTimeout: proposeTimeout,
		syncInterval:   syncInterval,
		nowFn:          nowFn,
		syncCh:         make(chan struct{}, 1),
		forkedPeers:    map[string]bool{},
	}
}

// IsLeader reports whether this node is the configured static leader.
func (c *Consensus) IsLeader() bool {
	return c.nodeID == c.leaderID
}

// SetReady marks this node ready after initial startup sync completes (Section 8.9).
func (c *Consensus) SetReady(ready bool) {
	c.ready.Store(ready)
}

// IsReady reports whether startup sync completed and the node can serve traffic.
func (c *Consensus) IsReady() bool {
	return c.ready.Load()
}

// ForkDetected reports whether a conflicting chain fork was observed from any peer.
func (c *Consensus) ForkDetected() bool {
	c.forkMu.RLock()
	defer c.forkMu.RUnlock()
	return c.forkDetected
}

// HeadInfo returns the current chain head summary.
func (c *Consensus) HeadInfo() HeadInfo {
	head := c.chain.Head()
	return HeadInfo{
		NodeID:       c.nodeID,
		LeaderID:     c.leaderID,
		Height:       head.Height,
		Hash:         head.Hash,
		ForkDetected: c.ForkDetected(),
	}
}

// Mempool returns the node's mempool.
func (c *Consensus) Mempool() *Mempool {
	return c.mempool
}

// SubmitTx validates tx statelessly; the leader queues it in mempool while followers forward it to the leader.
func (c *Consensus) SubmitTx(ctx context.Context, tx Transaction) error {
	nowMs := c.nowFn()
	hasTx := func(hash string) bool {
		return c.chain.HasTx(hash) || c.mempool.HasTx(hash)
	}
	hasNonce := func(signer, nonce string) bool {
		return c.chain.HasNonce(signer, nonce) || c.mempool.HasNonce(signer, nonce)
	}

	if err := c.chain.Validator().ValidateTxStateless(tx, nowMs, hasTx, hasNonce); err != nil {
		return err
	}

	if c.IsLeader() {
		if err := c.mempool.Add(tx); err != nil {
			return err
		}
		c.logger.Info("tx accepted into mempool", slog.String("tx_hash", tx.Hash))
		return nil
	}

	leaderURL, ok := c.peers[c.leaderID]
	if !ok || c.peerClient == nil {
		return NewCodedError(ErrCodeLeaderUnavailable, "leader peer URL is not configured")
	}

	forwardCtx, cancel := context.WithTimeout(ctx, c.proposeTimeout)
	defer cancel()
	if err := c.peerClient.ForwardTx(forwardCtx, leaderURL, tx); err != nil {
		var coded *CodedError
		if errors.As(err, &coded) {
			return coded
		}
		c.logger.Warn("failed to forward tx to leader", slog.String("tx_hash", tx.Hash), slog.Any("error", err))
		return &CodedError{
			Code:    ErrCodeLeaderUnavailable,
			Message: "failed to forward transaction to leader",
			Err:     err,
		}
	}
	return nil
}

// HandlePropose validates a candidate block from the leader and returns a signed Vote if valid.
func (c *Consensus) HandlePropose(block Block) (Vote, error) {
	head := c.chain.Head()
	if block.Height > head.Height+1 {
		c.TriggerSync()
	}

	if err := c.chain.ValidateProposal(block, c.nowFn()); err != nil {
		return Vote{}, err
	}

	vote, err := SignVote(c.nodeID, block.Hash, c.privKey)
	if err != nil {
		return Vote{}, fmt.Errorf("sign proposal vote: %w", err)
	}
	return vote, nil
}

// HandleCommit validates a quorum-signed block and commits it locally.
func (c *Consensus) HandleCommit(ctx context.Context, block Block) error {
	head := c.chain.Head()
	if block.Height <= head.Height {
		existing, err := c.chain.GetBlock(ctx, block.Height)
		if err != nil {
			return err
		}
		if existing.Hash == block.Hash {
			return nil
		}
		c.markFork(block.Proposer)
		return fmt.Errorf("fork detected at height %d: local %s != commit %s", block.Height, existing.Hash, block.Hash)
	}

	if block.Height != head.Height+1 {
		c.TriggerSync()
		return fmt.Errorf("%w: got %d want %d", ErrInvalidHeight, block.Height, head.Height+1)
	}

	if err := c.chain.CommitBlock(ctx, block, ValidateCommit, c.nowFn()); err != nil {
		return err
	}
	c.mempool.Remove(block.Transactions)
	c.logger.Info("follower committed block", slog.Uint64("height", block.Height), slog.String("block_hash", block.Hash))
	return nil
}

// ProduceBlockOnce executes one leader block production round (propose -> collect quorum -> commit -> broadcast).
func (c *Consensus) ProduceBlockOnce(ctx context.Context) error {
	if !c.IsLeader() {
		return nil
	}

	c.produceMu.Lock()
	defer c.produceMu.Unlock()

	c.mempool.Prune(func(tx Transaction) bool {
		return c.chain.HasTx(tx.Hash) || c.chain.HasNonce(tx.Signer, tx.Nonce)
	})

	txs := c.mempool.Peek(c.maxTxPerBlock)
	if len(txs) == 0 {
		return nil
	}

	nowMs := c.nowFn()
	cand, err := c.chain.BuildCandidateBlock(txs, c.nodeID, nowMs)
	if err != nil {
		return fmt.Errorf("build candidate block: %w", err)
	}

	selfVote, err := SignVote(c.nodeID, cand.Hash, c.privKey)
	if err != nil {
		return fmt.Errorf("sign leader vote: %w", err)
	}

	votesByValidator := map[string]Vote{
		c.nodeID: selfVote,
	}

	if c.peerClient != nil && len(c.peers) > 0 {
		type voteResult struct {
			peerID string
			vote   Vote
			err    error
		}
		results := make(chan voteResult, len(c.peers))
		var wg sync.WaitGroup
		for peerID, peerURL := range c.peers {
			wg.Add(1)
			go func(pid, url string) {
				defer wg.Done()
				pCtx, cancel := context.WithTimeout(ctx, c.proposeTimeout)
				defer cancel()
				vote, err := c.peerClient.ProposeBlock(pCtx, url, cand)
				results <- voteResult{peerID: pid, vote: vote, err: err}
			}(peerID, peerURL)
		}
		wg.Wait()
		close(results)

		for res := range results {
			if res.err != nil {
				c.logger.Warn("peer rejected or failed propose",
					slog.String("peer_id", res.peerID),
					slog.Uint64("height", cand.Height),
					slog.Any("error", res.err),
				)
				continue
			}
			if res.vote.ValidatorID != res.peerID {
				c.logger.Warn("peer vote validator_id mismatch",
					slog.String("peer_id", res.peerID),
					slog.String("vote_validator", res.vote.ValidatorID),
				)
				continue
			}
			if err := c.chain.Validator().ValidateVote(cand.Hash, res.vote); err != nil {
				c.logger.Warn("invalid peer vote signature",
					slog.String("peer_id", res.peerID),
					slog.Any("error", err),
				)
				continue
			}
			votesByValidator[res.vote.ValidatorID] = res.vote
		}
	}

	quorum := c.chain.Genesis().Quorum()
	if len(votesByValidator) < quorum {
		c.logger.Warn("quorum not reached; keeping transactions in mempool",
			slog.Uint64("height", cand.Height),
			slog.Int("votes", len(votesByValidator)),
			slog.Int("quorum", quorum),
		)
		return nil
	}

	votes := make([]Vote, 0, len(votesByValidator))
	for _, v := range votesByValidator {
		votes = append(votes, v)
	}
	cand.Signatures = SortVotes(votes)

	if err := c.chain.CommitBlock(ctx, cand, ValidateCommit, c.nowFn()); err != nil {
		return fmt.Errorf("leader commit block %d: %w", cand.Height, err)
	}
	c.mempool.Remove(txs)
	c.logger.Info("leader committed block",
		slog.Uint64("height", cand.Height),
		slog.String("block_hash", cand.Hash),
		slog.Int("tx_count", len(txs)),
		slog.Int("votes", len(cand.Signatures)),
	)

	// Best-effort parallel broadcast commit to followers.
	if c.peerClient != nil && len(c.peers) > 0 {
		var wg sync.WaitGroup
		for peerID, peerURL := range c.peers {
			wg.Add(1)
			go func(pid, url string) {
				defer wg.Done()
				cCtx, cancel := context.WithTimeout(ctx, c.proposeTimeout)
				defer cancel()
				if err := c.peerClient.CommitBlock(cCtx, url, cand); err != nil {
					c.logger.Warn("broadcast commit failed",
						slog.String("peer_id", pid),
						slog.Uint64("height", cand.Height),
						slog.Any("error", err),
					)
				}
			}(peerID, peerURL)
		}
		wg.Wait()
	}

	return nil
}

// Run starts background sync and (for the leader) block production loops until ctx is canceled.
func (c *Consensus) Run(ctx context.Context) {
	var wg sync.WaitGroup

	wg.Add(1)
	go func() {
		defer wg.Done()
		c.runSyncLoop(ctx)
	}()

	if c.IsLeader() {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ticker := time.NewTicker(c.blockInterval)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					if err := c.ProduceBlockOnce(ctx); err != nil && !errors.Is(err, context.Canceled) {
						c.logger.Error("block production round failed", slog.Any("error", err))
					}
				}
			}
		}()
	}

	<-ctx.Done()
	wg.Wait()
}

// TriggerSync schedules an out-of-band sync pass without blocking the caller.
func (c *Consensus) TriggerSync() {
	select {
	case c.syncCh <- struct{}{}:
	default:
	}
}

func (c *Consensus) markFork(peerID string) {
	c.forkMu.Lock()
	c.forkDetected = true
	if peerID != "" {
		c.forkedPeers[peerID] = true
	}
	c.forkMu.Unlock()
	c.logger.Error("fork detected; halting sync from peer", slog.String("peer_id", peerID))
}

func (c *Consensus) isPeerForked(peerID string) bool {
	c.forkMu.RLock()
	defer c.forkMu.RUnlock()
	return c.forkedPeers[peerID]
}

func (c *Consensus) sortedPeerIDs() []string {
	ids := make([]string, 0, len(c.peers))
	for id := range c.peers {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids
}
