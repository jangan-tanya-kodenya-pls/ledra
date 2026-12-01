package blockchain_test

import (
	"context"
	"errors"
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

func (f *fakePeerClient) ForwardTx(ctx context.Context, peerURL string, tx blockchain.Transaction) error {
	cons, _, err := f.get(peerURL)
	if err != nil {
		return err
	}
	return cons.SubmitTx(ctx, tx)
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
		ch := blockchain.NewChain(g, "node1", store, &acceptAllExecutor{})
		require.NoError(t, ch.Init(ctx))
		_, priv := blockchain.DeterministicKeyPair(g.ChainID, id)
		cons := blockchain.NewConsensus(blockchain.ConsensusOptions{
			NodeID:         id,
			LeaderID:       "node1",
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

	assert.True(t, peerNet.nodes["node1"].IsLeader())
	assert.False(t, peerNet.nodes["node2"].IsLeader())
	assert.True(t, peerNet.nodes["node1"].IsReady())

	_, apiPriv := blockchain.DeterministicKeyPair(g.ChainID, "api-gateway")

	// Submit via follower node2 -> forwards to leader node1.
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

	// Restore followers and verify Run loop commits and cancels cleanly.
	peerNet.mu.Lock()
	peerNet.offline["node2"] = false
	peerNet.offline["node3"] = false
	peerNet.mu.Unlock()

	runCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		peerNet.nodes["node1"].Run(runCtx)
	}()

	require.Eventually(t, func() bool {
		return peerNet.nodes["node1"].HeadInfo().Height == 3
	}, 2*time.Second, 10*time.Millisecond)
	cancel()
	<-done

	// Simulate fork: commit with different block hash at already committed height 2 -> fork_detected = true.
	forked := b2
	forked.Hash = blockchain.HashBytes([]byte("forked-hash"))
	err = peerNet.nodes["node2"].HandleCommit(ctx, forked)
	require.Error(t, err)
	assert.True(t, peerNet.nodes["node2"].ForkDetected())
}
