package blockchain

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"sync"
	"sync/atomic"
	"time"
)

// HeadInfo summarizes a node's chain head and status (Section 12.4).
type HeadInfo struct {
	NodeID       string `json:"node_id"`
	LeaderID     string `json:"leader_id"` // validator whose proposer slot is active right now
	Height       uint64 `json:"height"`
	Hash         string `json:"hash"`
	ForkDetected bool   `json:"fork_detected"`
}

// ErrCodeLocked means a validator already voted for a different block at this height.
const ErrCodeLocked = "ERR_CONSENSUS_LOCKED"

// PeerClient abstracts node-to-node HTTP calls so blockchain does not depend on transport packages.
type PeerClient interface {
	RelayTx(ctx context.Context, peerURL string, tx Transaction) error
	ProposeBlock(ctx context.Context, peerURL string, block Block) (Vote, error)
	CommitBlock(ctx context.Context, peerURL string, block Block) error
	GetHead(ctx context.Context, peerURL string) (HeadInfo, error)
	GetBlocks(ctx context.Context, peerURL string, from uint64, limit int) ([]Block, error)
	GetLock(ctx context.Context, peerURL string, height uint64) (*Block, error)
}

// ConsensusOptions configures a Consensus node controller.
type ConsensusOptions struct {
	NodeID         string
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
	RoundTimeout   time.Duration // length of each validator's proposer slot
	LockFile       string        // persists the one-vote-per-height lock across restarts ("" = memory only)
	NowFn          func() int64
}

// Consensus implements rotating-proposer Proof-of-Authority over an on-chain validator set.
//
// Safety: a validator votes for at most one block per height (its lock), so two different blocks can
// never both reach a majority. Liveness: proposer slots rotate over the sorted validator set; a new
// proposer first re-proposes any block a validator is already locked on.
type Consensus struct {
	nodeID         string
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
	roundTimeout   time.Duration
	lockFile       string
	nowFn          func() int64

	peersMu sync.RWMutex

	lockMu sync.Mutex
	lock   *Block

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
	roundTimeout := opts.RoundTimeout
	if roundTimeout < time.Millisecond {
		roundTimeout = 3 * time.Second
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

	c := &Consensus{
		nodeID:         opts.NodeID,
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
		roundTimeout:   roundTimeout,
		lockFile:       opts.LockFile,
		nowFn:          nowFn,
		syncCh:         make(chan struct{}, 1),
		forkedPeers:    map[string]bool{},
	}
	if c.lockFile != "" {
		if data, err := os.ReadFile(c.lockFile); err == nil {
			var b Block
			if err := json.Unmarshal(data, &b); err != nil {
				logger.Warn("consensus: ignoring unreadable lock file", slog.String("path", c.lockFile), slog.Any("error", err))
			} else {
				c.lock = &b
			}
		}
	}
	return c
}

// SlotLeader returns the validator whose proposer slot is active: sorted validators rotated by
// height plus the number of RoundTimeout slots elapsed since the head block.
func (c *Consensus) SlotLeader() string {
	members := c.chain.Validators().Members()
	if len(members) == 0 {
		return ""
	}
	head := c.chain.Head()
	elapsed := max(c.nowFn()-head.TimestampMs, 0)
	round := uint64(elapsed / c.roundTimeout.Milliseconds())
	return members[(head.Height+1+round)%uint64(len(members))].ID
}

// IsLeader reports whether this node's proposer slot is active right now.
func (c *Consensus) IsLeader() bool {
	return c.IsValidator() && c.SlotLeader() == c.nodeID
}

// IsValidator reports whether this node holds a seat in the current on-chain validator set
// (otherwise it is an observer full node that verifies and relays but never votes).
func (c *Consensus) IsValidator() bool {
	return c.privKey != nil && c.chain.Validators().IsMember(c.nodeID)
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
		LeaderID:     c.SlotLeader(),
		Height:       head.Height,
		Hash:         head.Hash,
		ForkDetected: c.ForkDetected(),
	}
}

// Mempool returns the node's mempool.
func (c *Consensus) Mempool() *Mempool {
	return c.mempool
}

// SubmitTx validates and queues tx, then relays it to every validator so whichever validator holds
// the next proposer slot can include it.
func (c *Consensus) SubmitTx(ctx context.Context, tx Transaction) error {
	if err := c.ReceiveTx(tx); err != nil {
		return err
	}
	if c.peerClient != nil {
		c.fanOut(ctx, c.validatorPeers(), func(pctx context.Context, peerID, url string) {
			if err := c.peerClient.RelayTx(pctx, url, tx); err != nil {
				c.logger.Debug("tx relay failed", slog.String("peer_id", peerID), slog.String("tx_hash", tx.Hash), slog.Any("error", err))
			}
		})
	}
	return nil
}

// RelayPendingTxs relays currently queued mempool transactions to a newly discovered validator peer.
func (c *Consensus) RelayPendingTxs(ctx context.Context, peerID, url string) {
	if c.peerClient == nil || peerID == "" || url == "" || peerID == c.nodeID || !c.isValidatorID(peerID) {
		return
	}
	txs := c.mempool.Peek(c.maxTxPerBlock)
	for _, tx := range txs {
		if ctx.Err() != nil {
			return
		}
		err := func() error {
			pctx, cancel := context.WithTimeout(ctx, c.proposeTimeout)
			defer cancel()
			return c.peerClient.RelayTx(pctx, url, tx)
		}()
		if err == nil {
			continue
		}
		var coded *CodedError
		if errors.As(err, &coded) && (coded.ErrorCode() == ErrCodeDuplicateTx || coded.ErrorCode() == ErrCodeDuplicateNonce) {
			continue
		}
		c.logger.Debug("relay pending tx failed", slog.String("peer_id", peerID), slog.String("tx_hash", tx.Hash), slog.Any("error", err))
		return
	}
}

// ReceiveTx validates and queues a tx relayed by another node without relaying it again (no loops).
func (c *Consensus) ReceiveTx(tx Transaction) error {
	hasTx := func(hash string) bool {
		return c.chain.HasTx(hash) || c.mempool.HasTx(hash)
	}
	hasNonce := func(signer, nonce string) bool {
		return c.chain.HasNonce(signer, nonce) || c.mempool.HasNonce(signer, nonce)
	}
	if err := c.chain.Validator().ValidateTxStateless(tx, c.nowFn(), hasTx, hasNonce); err != nil {
		return err
	}
	if err := c.mempool.Add(tx); err != nil {
		return err
	}
	c.logger.Info("tx accepted into mempool", slog.String("tx_hash", tx.Hash))
	return nil
}

// LockedBlock returns the block this validator voted for at height, if any.
func (c *Consensus) LockedBlock(height uint64) (Block, bool) {
	c.lockMu.Lock()
	defer c.lockMu.Unlock()
	if c.lock == nil || c.lock.Height != height {
		return Block{}, false
	}
	return *c.lock, true
}

// tryLock records that this validator votes for block at its height; voting for a different block at
// the same height is refused. The lock is persisted before any vote leaves the node.
func (c *Consensus) tryLock(block Block) error {
	c.lockMu.Lock()
	defer c.lockMu.Unlock()
	if c.lock != nil && c.lock.Height == block.Height {
		if c.lock.Hash != block.Hash {
			return NewCodedError(ErrCodeLocked, fmt.Sprintf("already voted for block %s at height %d", c.lock.Hash, block.Height))
		}
		return nil
	}
	if c.lockFile != "" {
		data, err := json.Marshal(block)
		if err != nil {
			return fmt.Errorf("marshal consensus lock: %w", err)
		}
		tmp := c.lockFile + ".tmp"
		if err := os.WriteFile(tmp, data, 0o644); err != nil {
			return fmt.Errorf("persist consensus lock: %w", err)
		}
		if err := os.Rename(tmp, c.lockFile); err != nil {
			return fmt.Errorf("persist consensus lock: %w", err)
		}
	}
	b := block
	c.lock = &b
	return nil
}

// HandlePropose validates a signed proposal and returns this validator's vote if it is not locked on another block.
func (c *Consensus) HandlePropose(block Block) (Vote, error) {
	if !c.IsValidator() {
		return Vote{}, errors.New("this node is not a validator")
	}
	head := c.chain.Head()
	if block.Height > head.Height+1 {
		c.TriggerSync()
	}

	if err := c.chain.ValidateProposal(block, c.nowFn()); err != nil {
		return Vote{}, err
	}
	if err := c.checkProposerSignature(block); err != nil {
		return Vote{}, err
	}
	if err := c.tryLock(block); err != nil {
		return Vote{}, err
	}

	vote, err := SignVote(c.nodeID, block.Hash, c.privKey)
	if err != nil {
		return Vote{}, fmt.Errorf("sign proposal vote: %w", err)
	}
	return vote, nil
}

// checkProposerSignature authenticates a proposal: it must carry its proposer's vote. Consensus RPCs
// can be public, so this (not a shared API key) is what stops anyone from proposing in a validator's name.
func (c *Consensus) checkProposerSignature(block Block) error {
	for _, v := range block.Signatures {
		if v.ValidatorID == block.Proposer {
			return c.chain.Validator().ValidateVote(block.Hash, v)
		}
	}
	return fmt.Errorf("proposal is missing proposer %q signature", block.Proposer)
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

// ProduceBlockOnce runs one proposer round: pick the block (own lock > a validator's lock > new block
// from mempool), collect votes, and on quorum commit and broadcast. The Run loop only calls it during
// this node's slot; tests may call it directly.
func (c *Consensus) ProduceBlockOnce(ctx context.Context) error {
	if !c.IsValidator() {
		return nil
	}

	c.produceMu.Lock()
	defer c.produceMu.Unlock()

	c.mempool.Prune(func(tx Transaction) bool {
		return c.chain.HasTx(tx.Hash) || c.chain.HasNonce(tx.Signer, tx.Nonce)
	})

	height := c.chain.Head().Height + 1
	cand, locked := c.LockedBlock(height)
	if !locked {
		if adopted, ok := c.adoptPeerLock(ctx, height); ok {
			cand = adopted
			c.logger.Info("re-proposing block a validator is locked on", slog.Uint64("height", height), slog.String("block_hash", cand.Hash))
		} else {
			txs := c.mempool.Peek(c.maxTxPerBlock)
			if len(txs) == 0 {
				return nil
			}
			built, err := c.chain.BuildCandidateBlock(txs, c.nodeID, c.nowFn())
			if err != nil {
				return fmt.Errorf("build candidate block: %w", err)
			}
			proposerVote, err := SignVote(c.nodeID, built.Hash, c.privKey)
			if err != nil {
				return fmt.Errorf("sign proposal: %w", err)
			}
			built.Signatures = []Vote{proposerVote}
			cand = built
		}
		if err := c.tryLock(cand); err != nil {
			return err
		}
	}

	// Signatures already carried by the block (the proposer's) count toward quorum.
	votes := map[string]Vote{}
	for _, v := range cand.Signatures {
		if c.chain.Validator().ValidateVote(cand.Hash, v) == nil {
			votes[v.ValidatorID] = v
		}
	}
	selfVote, err := SignVote(c.nodeID, cand.Hash, c.privKey)
	if err != nil {
		return fmt.Errorf("sign vote: %w", err)
	}
	votes[c.nodeID] = selfVote

	if c.peerClient != nil {
		var mu sync.Mutex
		c.fanOut(ctx, c.validatorPeers(), func(pctx context.Context, peerID, url string) {
			vote, err := c.peerClient.ProposeBlock(pctx, url, cand)
			if err != nil {
				c.logger.Warn("peer rejected or failed propose",
					slog.String("peer_id", peerID), slog.Uint64("height", cand.Height), slog.Any("error", err))
				return
			}
			if vote.ValidatorID != peerID {
				c.logger.Warn("peer vote validator_id mismatch", slog.String("peer_id", peerID), slog.String("vote_validator", vote.ValidatorID))
				return
			}
			if err := c.chain.Validator().ValidateVote(cand.Hash, vote); err != nil {
				c.logger.Warn("invalid peer vote signature", slog.String("peer_id", peerID), slog.Any("error", err))
				return
			}
			mu.Lock()
			votes[peerID] = vote
			mu.Unlock()
		})
	}

	quorum := c.chain.Validators().Quorum()
	if len(votes) < quorum {
		c.logger.Warn("quorum not reached; keeping transactions in mempool",
			slog.Uint64("height", cand.Height),
			slog.Int("votes", len(votes)),
			slog.Int("quorum", quorum),
			slog.Int("validator_peers", len(c.validatorPeers())),
		)
		return nil
	}

	all := make([]Vote, 0, len(votes))
	for _, v := range votes {
		all = append(all, v)
	}
	cand.Signatures = SortVotes(all)

	if err := c.chain.CommitBlock(ctx, cand, ValidateCommit, c.nowFn()); err != nil {
		return fmt.Errorf("commit block %d: %w", cand.Height, err)
	}
	c.mempool.Remove(cand.Transactions)
	c.logger.Info("committed block",
		slog.Uint64("height", cand.Height),
		slog.String("block_hash", cand.Hash),
		slog.String("proposer", cand.Proposer),
		slog.Int("tx_count", len(cand.Transactions)),
		slog.Int("votes", len(cand.Signatures)),
	)

	// Best-effort broadcast of the committed block to the other validators (observers pull via sync).
	if c.peerClient != nil {
		c.fanOut(ctx, c.validatorPeers(), func(pctx context.Context, peerID, url string) {
			if err := c.peerClient.CommitBlock(pctx, url, cand); err != nil {
				c.logger.Warn("broadcast commit failed",
					slog.String("peer_id", peerID), slog.Uint64("height", cand.Height), slog.Any("error", err))
			}
		})
	}
	return nil
}

// adoptPeerLock asks the other validators whether they already voted for a block at height. If so,
// re-proposing that exact block lets the chain continue after a failed round without ever creating a
// second block at the same height.
func (c *Consensus) adoptPeerLock(ctx context.Context, height uint64) (Block, bool) {
	if c.peerClient == nil {
		return Block{}, false
	}
	var mu sync.Mutex
	counts := map[string]int{}
	blocks := map[string]Block{}
	c.fanOut(ctx, c.validatorPeers(), func(pctx context.Context, _, url string) {
		b, err := c.peerClient.GetLock(pctx, url, height)
		if err != nil || b == nil || b.Height != height {
			return
		}
		mu.Lock()
		counts[b.Hash]++
		blocks[b.Hash] = *b
		mu.Unlock()
	})

	best := ""
	for h, n := range counts {
		if n > counts[best] || (n == counts[best] && h < best) {
			best = h
		}
	}
	if best == "" {
		return Block{}, false
	}
	b := blocks[best]
	if c.chain.ValidateProposal(b, c.nowFn()) != nil || c.checkProposerSignature(b) != nil {
		return Block{}, false
	}
	return b, true
}

// fanOut calls fn for every peer in parallel, each bounded by proposeTimeout, and waits for all.
func (c *Consensus) fanOut(ctx context.Context, peers map[string]string, fn func(ctx context.Context, peerID, url string)) {
	var wg sync.WaitGroup
	for id, u := range peers {
		wg.Go(func() {
			pctx, cancel := context.WithTimeout(ctx, c.proposeTimeout)
			defer cancel()
			fn(pctx, id, u)
		})
	}
	wg.Wait()
}

// Run starts background sync and block production loops until ctx is canceled. Production is checked
// every tick, so a node approved as validator while running starts proposing in its slot automatically.
func (c *Consensus) Run(ctx context.Context) {
	var wg sync.WaitGroup

	wg.Go(func() { c.runSyncLoop(ctx) })
	wg.Go(func() {
		ticker := time.NewTicker(c.blockInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if !c.IsLeader() {
					continue
				}
				if err := c.ProduceBlockOnce(ctx); err != nil && !errors.Is(err, context.Canceled) {
					c.logger.Error("block production round failed", slog.Any("error", err))
				}
			}
		}
	})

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
	// Only a validator disagreeing is a real fork; a lying public peer is just banned from sync.
	if c.isValidatorID(peerID) {
		c.forkDetected = true
	}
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

func (c *Consensus) sortedPeerIDs(peers map[string]string) []string {
	ids := make([]string, 0, len(peers))
	for id := range peers {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids
}

func (c *Consensus) isValidatorID(id string) bool {
	return c.chain.Validators().IsMember(id)
}

// Peers returns a snapshot of the current address book (nodeID -> base URL).
func (c *Consensus) Peers() map[string]string {
	c.peersMu.RLock()
	defer c.peersMu.RUnlock()
	out := make(map[string]string, len(c.peers))
	for id, u := range c.peers {
		out[id] = u
	}
	return out
}

// validatorPeers maps every other current validator to its URL: the address book (DNS seed discovery)
// wins, otherwise the URL registered on-chain in its join request.
func (c *Consensus) validatorPeers() map[string]string {
	peers := c.Peers()
	out := map[string]string{}
	for _, m := range c.chain.Validators().Members() {
		if m.ID == c.nodeID {
			continue
		}
		if u, ok := peers[m.ID]; ok {
			out[m.ID] = u
		} else if m.URL != "" {
			out[m.ID] = m.URL
		}
	}
	return out
}

// AddPeer records or updates a peer found by DNS seed discovery. It reports whether the address book changed;
// self is never added.
func (c *Consensus) AddPeer(id, url string) bool {
	if id == "" || url == "" || id == c.nodeID {
		return false
	}
	c.peersMu.Lock()
	defer c.peersMu.Unlock()
	if c.peers[id] == url {
		return false
	}
	c.peers[id] = url
	return true
}
