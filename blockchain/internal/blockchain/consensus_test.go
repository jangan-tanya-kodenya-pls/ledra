package blockchain_test

import (
	"context"
	"crypto/ed25519"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"golang-blockchain/internal/blockchain"
	"golang-blockchain/internal/storage/memstore"
)

type fakePeerClient struct {
	mu      sync.RWMutex
	nodes   map[string]*blockchain.Consensus
	chains  map[string]*blockchain.Chain
	offline map[string]bool
}

func (f *fakePeerClient) get(peerURL string) (*blockchain.Consensus, *blockchain.Chain, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	if f.offline[peerURL] {
		return nil, nil, errors.New("peer offline")
	}
	return f.nodes[peerURL], f.chains[peerURL], nil
}

func (f *fakePeerClient) RelayTx(_ context.Context, peerURL string, tx blockchain.Transaction) error {
	cons, _, err := f.get(peerURL)
	if err != nil {
		return err
	}
	return cons.ReceiveTx(tx)
}

func (f *fakePeerClient) GetLock(_ context.Context, peerURL string, height uint64) (*blockchain.Block, error) {
	cons, _, err := f.get(peerURL)
	if err != nil {
		return nil, err
	}
	if b, ok := cons.LockedBlock(height); ok {
		return &b, nil
	}
	return nil, nil
}

func (f *fakePeerClient) ProposeBlock(_ context.Context, peerURL string, block blockchain.Block) (blockchain.Vote, error) {
	cons, _, err := f.get(peerURL)
	if err != nil {
		return blockchain.Vote{}, err
	}
	return cons.HandlePropose(block)
}

func (f *fakePeerClient) CommitBlock(ctx context.Context, peerURL string, block blockchain.Block) error {
	cons, _, err := f.get(peerURL)
	if err != nil {
		return err
	}
	return cons.HandleCommit(ctx, block)
}

func (f *fakePeerClient) GetHead(_ context.Context, peerURL string) (blockchain.HeadInfo, error) {
	cons, _, err := f.get(peerURL)
	if err != nil {
		return blockchain.HeadInfo{}, err
	}
	return cons.HeadInfo(), nil
}

func (f *fakePeerClient) GetBlocks(ctx context.Context, peerURL string, from uint64, limit int) ([]blockchain.Block, error) {
	_, ch, err := f.get(peerURL)
	if err != nil {
		return nil, err
	}
	return ch.RangeBlocks(ctx, from, limit)
}

func TestConsensusProposeCommitSyncAndForkDetection(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	g := loadDevGenesis(t)
	nowMs := g.GenesisTimeMs + 100_000
	nowFn := func() int64 { return nowMs }

	peerNet := &fakePeerClient{
		nodes:   map[string]*blockchain.Consensus{},
		chains:  map[string]*blockchain.Chain{},
		offline: map[string]bool{},
	}
	peers := map[string]string{
		"node1": "node1",
		"node2": "node2",
		"node3": "node3",
	}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	for _, id := range []string{"node1", "node2", "node3"} {
		store := memstore.New()
		ch := blockchain.NewChain(g, store, &acceptAllExecutor{})
		require.NoError(t, ch.Init(ctx))
		_, priv := blockchain.DeterministicKeyPair(g.ChainID, id)
		cons := blockchain.NewConsensus(blockchain.ConsensusOptions{
			NodeID:         id,
			PrivKey:        priv,
			Peers:          peers,
			Chain:          ch,
			PeerClient:     peerNet,
			Logger:         logger,
			BlockInterval:  20 * time.Millisecond,
			MaxTxPerBlock:  10,
			ProposeTimeout: time.Second,
			SyncInterval:   20 * time.Millisecond,
			NowFn:          nowFn,
		})
		cons.SetReady(true)
		peerNet.nodes[id] = cons
		peerNet.chains[id] = ch
	}

	// Exactly one validator holds the active proposer slot.
	leaders := 0
	for _, n := range peerNet.nodes {
		if n.IsLeader() {
			leaders++
		}
	}
	assert.Equal(t, 1, leaders)
	assert.True(t, peerNet.nodes["node1"].IsReady())

	_, apiPriv := blockchain.DeterministicKeyPair(g.ChainID, "api-gateway")

	// Submit via node2 -> relayed to every validator's mempool, so any proposer can include it.
	tx1 := makeSignedTx(t, g.ChainID, blockchain.TxProjectCreated, "api-gateway", "c-1", nowMs, "p1", "one", apiPriv)
	require.NoError(t, peerNet.nodes["node2"].SubmitTx(ctx, tx1))
	require.NoError(t, peerNet.nodes["node1"].ProduceBlockOnce(ctx))

	assert.Equal(t, uint64(1), peerNet.nodes["node1"].HeadInfo().Height)
	assert.Equal(t, peerNet.nodes["node1"].HeadInfo().Hash, peerNet.nodes["node2"].HeadInfo().Hash)
	assert.Equal(t, peerNet.nodes["node1"].HeadInfo().Hash, peerNet.nodes["node3"].HeadInfo().Hash)

	// Take node3 offline, commit block 2, bring node3 online and sync.
	peerNet.mu.Lock()
	peerNet.offline["node3"] = true
	peerNet.mu.Unlock()

	nowMs += 1000
	tx2 := makeSignedTx(t, g.ChainID, blockchain.TxProjectCreated, "api-gateway", "c-2", nowMs, "p2", "two", apiPriv)
	require.NoError(t, peerNet.nodes["node1"].SubmitTx(ctx, tx2))
	require.NoError(t, peerNet.nodes["node1"].ProduceBlockOnce(ctx))
	assert.Equal(t, uint64(2), peerNet.nodes["node1"].HeadInfo().Height)
	assert.Equal(t, uint64(1), peerNet.nodes["node3"].HeadInfo().Height)

	peerNet.mu.Lock()
	peerNet.offline["node3"] = false
	peerNet.mu.Unlock()

	peerNet.nodes["node3"].SyncOnce(ctx)
	assert.Equal(t, peerNet.nodes["node1"].HeadInfo().Hash, peerNet.nodes["node3"].HeadInfo().Hash)

	// Idempotent HandleCommit on already-committed height succeeds.
	b2, err := peerNet.chains["node1"].GetBlock(ctx, 2)
	require.NoError(t, err)
	require.NoError(t, peerNet.nodes["node3"].HandleCommit(ctx, b2))

	// Take node2 & node3 offline -> no quorum, tx stays in mempool.
	peerNet.mu.Lock()
	peerNet.offline["node2"] = true
	peerNet.offline["node3"] = true
	peerNet.mu.Unlock()

	nowMs += 1000
	tx3 := makeSignedTx(t, g.ChainID, blockchain.TxProjectCreated, "api-gateway", "c-3", nowMs, "p3", "three", apiPriv)
	require.NoError(t, peerNet.nodes["node1"].SubmitTx(ctx, tx3))
	require.NoError(t, peerNet.nodes["node1"].ProduceBlockOnce(ctx))
	assert.Equal(t, uint64(2), peerNet.nodes["node1"].HeadInfo().Height)
	assert.Equal(t, 1, peerNet.nodes["node1"].Mempool().Len())

	// node1 is now locked on its height-3 block. Restore followers and run every node's loop: whichever
	// validator holds the slot must re-propose node1's locked block (not a conflicting one) and commit it.
	locked, ok := peerNet.nodes["node1"].LockedBlock(3)
	require.True(t, ok)
	peerNet.mu.Lock()
	peerNet.offline["node2"] = false
	peerNet.offline["node3"] = false
	peerNet.mu.Unlock()

	runCtx, cancel := context.WithCancel(ctx)
	var wg sync.WaitGroup
	for _, n := range peerNet.nodes {
		wg.Go(func() { n.Run(runCtx) })
	}

	require.Eventually(t, func() bool {
		return peerNet.nodes["node1"].HeadInfo().Height == 3
	}, 2*time.Second, 10*time.Millisecond)
	cancel()
	wg.Wait()
	assert.Equal(t, locked.Hash, peerNet.nodes["node1"].HeadInfo().Hash)

	// Simulate fork: commit with different block hash at already committed height 2 -> fork_detected = true.
	forked := b2
	forked.Hash = blockchain.HashBytes([]byte("forked-hash"))
	err = peerNet.nodes["node2"].HandleCommit(ctx, forked)
	require.Error(t, err)
	assert.True(t, peerNet.nodes["node2"].ForkDetected())
}

func TestAddPeerAndObserver(t *testing.T) {
	t.Parallel()

	g := loadDevGenesis(t)
	ch := blockchain.NewChain(g, memstore.New(), &acceptAllExecutor{})
	require.NoError(t, ch.Init(context.Background()))
	cons := blockchain.NewConsensus(blockchain.ConsensusOptions{
		NodeID: "observer-x",
		Peers:  map[string]string{"node1": "http://node1:9000"},
		Chain:  ch,
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})

	// Observer (no validator seat) never votes.
	assert.False(t, cons.IsValidator())
	_, err := cons.HandlePropose(blockchain.Block{})
	require.Error(t, err)

	// Discovery adds new peers, updates a moved one, and never adds self.
	assert.True(t, cons.AddPeer("node2", "http://node2:9000"))
	assert.False(t, cons.AddPeer("node2", "http://node2:9000"), "unchanged")
	assert.True(t, cons.AddPeer("node2", "http://node2-new:9000"))
	assert.False(t, cons.AddPeer("observer-x", "http://self:9000"), "never add self")

	assert.Equal(t, map[string]string{"node1": "http://node1:9000", "node2": "http://node2-new:9000"}, cons.Peers())
}

func TestValidatorVotesOnlyOncePerHeightAndLockSurvivesRestart(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	g := loadDevGenesis(t)
	nowMs := g.GenesisTimeMs + 100_000
	ch := blockchain.NewChain(g, memstore.New(), &acceptAllExecutor{})
	require.NoError(t, ch.Init(ctx))
	lockFile := t.TempDir() + "/consensus-lock.json"
	_, n2Priv := blockchain.DeterministicKeyPair(g.ChainID, "node2")
	newNode2 := func() *blockchain.Consensus {
		return blockchain.NewConsensus(blockchain.ConsensusOptions{
			NodeID: "node2", PrivKey: n2Priv, Chain: ch, LockFile: lockFile,
			Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), NowFn: func() int64 { return nowMs },
		})
	}
	node2 := newNode2()

	_, apiPriv := blockchain.DeterministicKeyPair(g.ChainID, "api-gateway")
	proposal := func(proposer, nonce string) blockchain.Block {
		tx := makeSignedTx(t, g.ChainID, blockchain.TxProjectCreated, "api-gateway", nonce, nowMs, "p-"+nonce, nonce, apiPriv)
		blk, err := ch.BuildCandidateBlock([]blockchain.Transaction{tx}, proposer, nowMs)
		require.NoError(t, err)
		_, priv := blockchain.DeterministicKeyPair(g.ChainID, proposer)
		v, err := blockchain.SignVote(proposer, blk.Hash, priv)
		require.NoError(t, err)
		blk.Signatures = []blockchain.Vote{v}
		return blk
	}
	a := proposal("node1", "a")
	b := proposal("node3", "b")

	// Unsigned proposals are refused: anyone could otherwise propose in a validator's name.
	unsigned := a
	unsigned.Signatures = nil
	_, err := node2.HandlePropose(unsigned)
	require.Error(t, err)

	_, err = node2.HandlePropose(a)
	require.NoError(t, err)
	_, err = node2.HandlePropose(b)
	var coded *blockchain.CodedError
	require.ErrorAs(t, err, &coded)
	assert.Equal(t, blockchain.ErrCodeLocked, coded.ErrorCode())
	_, err = node2.HandlePropose(a)
	require.NoError(t, err, "re-voting the same block is fine")

	// After a crash/restart the lock is still there, so node2 still cannot be made to vote for b.
	restarted := newNode2()
	locked, ok := restarted.LockedBlock(1)
	require.True(t, ok)
	assert.Equal(t, a.Hash, locked.Hash)
	_, err = restarted.HandlePropose(b)
	require.ErrorAs(t, err, &coded)
	assert.Equal(t, blockchain.ErrCodeLocked, coded.ErrorCode())
}

// A brand-new node (no key, empty store, one known peer) must download and verify the whole chain by itself,
// across several sync batches.
func TestFreshObserverDownloadsWholeChainFromPeers(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	g := loadDevGenesis(t)
	nowMs := g.GenesisTimeMs + 100_000
	nowFn := func() int64 { return nowMs }
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	peerNet := &fakePeerClient{
		nodes:   map[string]*blockchain.Consensus{},
		chains:  map[string]*blockchain.Chain{},
		offline: map[string]bool{},
	}
	newNode := func(id string, priv ed25519.PrivateKey, peers map[string]string) *blockchain.Consensus {
		ch := blockchain.NewChain(g, memstore.New(), &acceptAllExecutor{})
		require.NoError(t, ch.Init(ctx))
		cons := blockchain.NewConsensus(blockchain.ConsensusOptions{
			NodeID: id, PrivKey: priv, Peers: peers, Chain: ch, PeerClient: peerNet,
			Logger: logger, NowFn: nowFn, ProposeTimeout: time.Second,
		})
		peerNet.nodes[id], peerNet.chains[id] = cons, ch
		return cons
	}
	validators := map[string]string{"node1": "node1", "node2": "node2", "node3": "node3"}
	for _, id := range []string{"node1", "node2", "node3"} {
		_, priv := blockchain.DeterministicKeyPair(g.ChainID, id)
		newNode(id, priv, validators)
	}

	const blocks = 250 // > 2 full sync batches (100) plus a remainder
	_, apiPriv := blockchain.DeterministicKeyPair(g.ChainID, "api-gateway")
	for i := range blocks {
		nowMs += 1000
		tx := makeSignedTx(t, g.ChainID, blockchain.TxProjectCreated, "api-gateway", fmt.Sprintf("n-%d", i), nowMs, fmt.Sprintf("p%d", i), "x", apiPriv)
		require.NoError(t, peerNet.nodes["node1"].SubmitTx(ctx, tx))
		require.NoError(t, peerNet.nodes["node1"].ProduceBlockOnce(ctx))
	}
	want := peerNet.nodes["node1"].HeadInfo()
	require.Equal(t, uint64(blocks), want.Height)

	// Joins knowing only node1; no private key, so it can never vote.
	obs := newNode("observer-new", nil, map[string]string{"node1": "node1"})
	require.Equal(t, uint64(0), obs.HeadInfo().Height)
	obs.SyncOnce(ctx)

	got := obs.HeadInfo()
	assert.Equal(t, want.Height, got.Height)
	assert.Equal(t, want.Hash, got.Hash)
	assert.False(t, obs.IsValidator())
	assert.False(t, obs.ForkDetected())
}

func TestRelayPendingTxsOnNewPeer(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	g := loadDevGenesis(t)
	nowMs := g.GenesisTimeMs + 100_000
	nowFn := func() int64 { return nowMs }
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	peerNet := &fakePeerClient{
		nodes:   map[string]*blockchain.Consensus{},
		chains:  map[string]*blockchain.Chain{},
		offline: map[string]bool{},
	}

	// Start node1 and node2 with empty peer books (simulating startup before discovery).
	for _, id := range []string{"node1", "node2"} {
		ch := blockchain.NewChain(g, memstore.New(), &acceptAllExecutor{})
		require.NoError(t, ch.Init(ctx))
		_, priv := blockchain.DeterministicKeyPair(g.ChainID, id)
		cons := blockchain.NewConsensus(blockchain.ConsensusOptions{
			NodeID:         id,
			PrivKey:        priv,
			Peers:          map[string]string{},
			Chain:          ch,
			PeerClient:     peerNet,
			Logger:         logger,
			ProposeTimeout: time.Second,
			NowFn:          nowFn,
		})
		peerNet.nodes[id] = cons
		peerNet.chains[id] = ch
	}

	_, apiPriv := blockchain.DeterministicKeyPair(g.ChainID, "api-gateway")
	tx := makeSignedTx(t, g.ChainID, blockchain.TxProjectCreated, "api-gateway", "relay-1", nowMs, "p-relay", "relay", apiPriv)
	require.NoError(t, peerNet.nodes["node1"].SubmitTx(ctx, tx))

	// Discover node2 later and relay queued mempool transactions -> node2 can now propose and commit.
	require.True(t, peerNet.nodes["node1"].AddPeer("node2", "node2"))
	require.True(t, peerNet.nodes["node2"].AddPeer("node1", "node1"))
	peerNet.nodes["node1"].RelayPendingTxs(ctx, "node2", "node2")

	assert.Equal(t, 1, peerNet.nodes["node2"].Mempool().Len())
	require.NoError(t, peerNet.nodes["node2"].ProduceBlockOnce(ctx))

	assert.Equal(t, uint64(1), peerNet.nodes["node2"].HeadInfo().Height)
	assert.Equal(t, uint64(1), peerNet.nodes["node1"].HeadInfo().Height)
	assert.Equal(t, peerNet.nodes["node2"].HeadInfo().Hash, peerNet.nodes["node1"].HeadInfo().Hash)
}
