package app_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"golang-blockchain/internal/app"
	"golang-blockchain/internal/blockchain"
	"golang-blockchain/internal/nodeclient"
	"golang-blockchain/internal/smartcontract"
	"golang-blockchain/internal/storage/memstore"
)

type inProcessNetwork struct {
	mu      sync.RWMutex
	routers map[string]http.Handler
	online  map[string]bool
}

func newInProcessNetwork() *inProcessNetwork {
	return &inProcessNetwork{
		routers: map[string]http.Handler{},
		online:  map[string]bool{},
	}
}

func (n *inProcessNetwork) Register(host string, h http.Handler) {
	n.mu.Lock()
	n.routers[host] = h
	n.online[host] = true
	n.mu.Unlock()
}

func (n *inProcessNetwork) SetOnline(host string, up bool) {
	n.mu.Lock()
	n.online[host] = up
	n.mu.Unlock()
}

func (n *inProcessNetwork) RoundTrip(req *http.Request) (*http.Response, error) {
	if err := req.Context().Err(); err != nil {
		return nil, err
	}
	n.mu.RLock()
	h, ok := n.routers[req.URL.Host]
	up := n.online[req.URL.Host]
	n.mu.RUnlock()

	if !ok || !up {
		return nil, fmt.Errorf("dial %s: connection refused", req.URL.Host)
	}

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Result(), nil
}

type testCluster struct {
	genesis *blockchain.Genesis
	net     *inProcessNetwork
	nodes   map[string]*app.NodeApp
	stores  map[string]*memstore.Store
	urls    map[string]string
	client  *nodeclient.Client
}

func newTestCluster(t *testing.T) *testCluster {
	t.Helper()
	ctx := context.Background()
	genesis, err := blockchain.LoadGenesis("../../deployments/genesis.json")
	require.NoError(t, err)

	net := newInProcessNetwork()
	httpClient := &http.Client{Transport: net, Timeout: 2 * time.Second}
	apiKey := "test-node-key"

	urls := map[string]string{
		"node1": "http://node1",
		"node2": "http://node2",
		"node3": "http://node3",
	}

	c := &testCluster{
		genesis: genesis,
		net:     net,
		nodes:   map[string]*app.NodeApp{},
		stores:  map[string]*memstore.Store{},
		urls:    urls,
		client:  nodeclient.NewWithHTTPClient([]string{urls["node1"], urls["node2"], urls["node3"]}, apiKey, httpClient),
	}

	discardLogger := slog.New(slog.NewTextHandler(io.Discard, nil))

	for _, id := range []string{"node1", "node2", "node3"} {
		store := memstore.New()
		c.stores[id] = store
		_, priv := blockchain.DeterministicKeyPair(genesis.ChainID, id)
		peerClient := nodeclient.NewWithHTTPClient(nil, apiKey, httpClient)
		na, err := app.NewNodeApp(ctx, app.NodeDeps{
			NodeID:         id,
			PrivKey:        priv,
			Genesis:        genesis,
			Peers:          urls,
			NodeAPIKey:     apiKey,
			Store:          store,
			PeerClient:     peerClient,
			Logger:         discardLogger,
			BlockInterval:  50 * time.Millisecond,
			MaxTxPerBlock:  5,
			ProposeTimeout: time.Second,
			SyncInterval:   100 * time.Millisecond,
		})
		require.NoError(t, err)
		na.Consensus.SetReady(true)
		c.nodes[id] = na
		net.Register(id, na.Router)
	}

	return c
}

func makeProjectTx(t *testing.T, chainID, id, nonce string) blockchain.Transaction {
	t.Helper()
	payload, err := json.Marshal(smartcontract.ProjectCreatedPayload{
		ProjectID:     id,
		Code:          "CODE-" + id,
		Name:          "Project " + id,
		Agency:        "Dinas PUPR",
		Location:      "Desa",
		FiscalYear:    2026,
		BudgetCeiling: 1000000000,
		Contractor: smartcontract.Contractor{
			Name:          "CV Test",
			BankCode:      "002",
			AccountNumber: "1234567000",
			AccountName:   "CV TEST",
		},
		Milestones: []smartcontract.MilestoneInput{
			{
				MilestoneID:      "M1",
				Seq:              1,
				Name:             "Termin 1",
				Amount:           1000000000,
				RequiredProgress: 100,
				RequiredDocTypes: smartcontract.DefaultRequiredDocTypes(true),
			},
		},
	})
	require.NoError(t, err)

	_, apiPriv := blockchain.DeterministicKeyPair(chainID, "api-gateway")
	tx := blockchain.Transaction{
		ChainID:     chainID,
		Type:        blockchain.TxProjectCreated,
		Signer:      "api-gateway",
		Actor:       "admin",
		ActorRole:   blockchain.RoleAdmin,
		Nonce:       nonce,
		TimestampMs: time.Now().UnixMilli(),
		Payload:     payload,
	}
	require.NoError(t, blockchain.SignTransaction(&tx, apiPriv))
	return tx
}

func TestClusterThreeNodes20RandomTxsConverge(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	cluster := newTestCluster(t)
	rng := rand.New(rand.NewPCG(99, 77))
	nodeList := []string{"node1", "node2", "node3"}

	for i := range 20 {
		target := nodeList[rng.IntN(len(nodeList))]
		tx := makeProjectTx(t, cluster.genesis.ChainID, fmt.Sprintf("prj-%02d", i), fmt.Sprintf("nonce-%02d", i))
		require.NoError(t, cluster.client.ForwardTx(ctx, cluster.urls[target], tx))
	}

	// Produce blocks until mempool empties (20 txs with MaxTxPerBlock=5 -> 4 blocks).
	for cluster.nodes["node1"].Consensus.Mempool().Len() > 0 {
		require.NoError(t, cluster.nodes["node1"].Consensus.ProduceBlockOnce(ctx))
	}

	h1 := cluster.nodes["node1"].Chain.Head()
	h2 := cluster.nodes["node2"].Chain.Head()
	h3 := cluster.nodes["node3"].Chain.Head()

	assert.Equal(t, uint64(4), h1.Height)
	assert.Equal(t, h1.Hash, h2.Hash)
	assert.Equal(t, h1.Hash, h3.Hash)

	projects, err := cluster.client.ListProjects(ctx)
	require.NoError(t, err)
	assert.Len(t, projects, 20)
}

func TestClusterFollowerDownAndSyncRecovery(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	cluster := newTestCluster(t)

	// Take node3 offline -> quorum 2/3 still commits.
	cluster.net.SetOnline("node3", false)

	for i := range 3 {
		tx := makeProjectTx(t, cluster.genesis.ChainID, fmt.Sprintf("down-%d", i), fmt.Sprintf("dn-%d", i))
		require.NoError(t, cluster.client.ForwardTx(ctx, cluster.urls["node2"], tx))
		require.NoError(t, cluster.nodes["node1"].Consensus.ProduceBlockOnce(ctx))
	}

	assert.Equal(t, uint64(3), cluster.nodes["node1"].Chain.Head().Height)
	assert.Equal(t, cluster.nodes["node1"].Chain.Head().Hash, cluster.nodes["node2"].Chain.Head().Hash)
	assert.Equal(t, uint64(0), cluster.nodes["node3"].Chain.Head().Height)

	// Bring node3 back online -> SyncOnce catches up to identical head hash.
	cluster.net.SetOnline("node3", true)
	cluster.nodes["node3"].Consensus.SyncOnce(ctx)

	assert.Equal(t, cluster.nodes["node1"].Chain.Head().Height, cluster.nodes["node3"].Chain.Head().Height)
	assert.Equal(t, cluster.nodes["node1"].Chain.Head().Hash, cluster.nodes["node3"].Chain.Head().Hash)
	assert.False(t, cluster.nodes["node3"].Consensus.ForkDetected())
}

func TestClusterTwoFollowersDownHoldsMempoolUntilRecovery(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	cluster := newTestCluster(t)

	cluster.net.SetOnline("node2", false)
	cluster.net.SetOnline("node3", false)

	tx := makeProjectTx(t, cluster.genesis.ChainID, "held-1", "held-n1")
	require.NoError(t, cluster.client.ForwardTx(ctx, cluster.urls["node1"], tx))
	require.NoError(t, cluster.nodes["node1"].Consensus.ProduceBlockOnce(ctx))

	// No quorum -> height still 0, tx remains in mempool.
	assert.Equal(t, uint64(0), cluster.nodes["node1"].Chain.Head().Height)
	assert.Equal(t, 1, cluster.nodes["node1"].Consensus.Mempool().Len())

	// Followers return -> next production commits and broadcasts.
	cluster.net.SetOnline("node2", true)
	cluster.net.SetOnline("node3", true)
	require.NoError(t, cluster.nodes["node1"].Consensus.ProduceBlockOnce(ctx))

	assert.Equal(t, uint64(1), cluster.nodes["node1"].Chain.Head().Height)
	assert.Equal(t, 0, cluster.nodes["node1"].Consensus.Mempool().Len())
	assert.Equal(t, cluster.nodes["node1"].Chain.Head().Hash, cluster.nodes["node2"].Chain.Head().Hash)
	assert.Equal(t, cluster.nodes["node1"].Chain.Head().Hash, cluster.nodes["node3"].Chain.Head().Hash)
}

func TestClusterSecurityManipulatedProposalSingleSigCommitAndDuplicates(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	cluster := newTestCluster(t)

	tx := makeProjectTx(t, cluster.genesis.ChainID, "sec-1", "sec-n1")
	cand, err := cluster.nodes["node1"].Chain.BuildCandidateBlock([]blockchain.Transaction{tx}, "node1", time.Now().UnixMilli())
	require.NoError(t, err)

	// 1. Manipulated receipt -> follower rejects propose vote.
	tampered := cand
	tampered.Receipts = []blockchain.Receipt{{TxHash: tx.Hash, Status: blockchain.ReceiptRejected, Codes: []string{"FAKE"}}}
	tampered.ReceiptRoot, err = blockchain.ComputeReceiptRoot(tampered.Receipts)
	require.NoError(t, err)
	tampered.Hash = blockchain.HashBlockHeader(tampered)
	_, err = cluster.client.ProposeBlock(ctx, cluster.urls["node2"], tampered)
	require.Error(t, err)

	// 2. Commit with only 1 signature -> follower rejects.
	_, n1Priv := blockchain.DeterministicKeyPair(cluster.genesis.ChainID, "node1")
	v1, err := blockchain.SignVote("node1", cand.Hash, n1Priv)
	require.NoError(t, err)
	singleSig := cand
	singleSig.Signatures = []blockchain.Vote{v1}
	err = cluster.client.CommitBlock(ctx, cluster.urls["node2"], singleSig)
	require.Error(t, err)

	// 3. Submit valid tx, then duplicate hash and duplicate nonce -> 409 CodedError.
	require.NoError(t, cluster.client.ForwardTx(ctx, cluster.urls["node1"], tx))
	err = cluster.client.ForwardTx(ctx, cluster.urls["node1"], tx)
	var coded *blockchain.CodedError
	require.ErrorAs(t, err, &coded)
	assert.Equal(t, blockchain.ErrCodeDuplicateTx, coded.ErrorCode())

	dupNonce := makeProjectTx(t, cluster.genesis.ChainID, "sec-2", "sec-n1")
	err = cluster.client.ForwardTx(ctx, cluster.urls["node1"], dupNonce)
	require.ErrorAs(t, err, &coded)
	assert.Equal(t, blockchain.ErrCodeDuplicateNonce, coded.ErrorCode())
}

func TestNodeRestartReplayRestoresIdenticalState(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	cluster := newTestCluster(t)

	for i := range 3 {
		tx := makeProjectTx(t, cluster.genesis.ChainID, fmt.Sprintf("rep-%d", i), fmt.Sprintf("rep-n-%d", i))
		require.NoError(t, cluster.client.ForwardTx(ctx, cluster.urls["node1"], tx))
		require.NoError(t, cluster.nodes["node1"].Consensus.ProduceBlockOnce(ctx))
	}

	beforeHead := cluster.nodes["node1"].Chain.Head()
	beforeSnap := cluster.nodes["node1"].Engine.Snapshot()

	// Create a brand new NodeApp pointing to the SAME store (simulating restart).
	_, n1Priv := blockchain.DeterministicKeyPair(cluster.genesis.ChainID, "node1")
	restarted, err := app.NewNodeApp(ctx, app.NodeDeps{
		NodeID:     "node1",
		PrivKey:    n1Priv,
		Genesis:    cluster.genesis,
		Peers:      cluster.urls,
		NodeAPIKey: "test-node-key",
		Store:      cluster.stores["node1"],
		Logger:     slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	require.NoError(t, err)

	assert.Equal(t, beforeHead.Hash, restarted.Chain.Head().Hash)
	assert.Equal(t, beforeHead.Height, restarted.Chain.Head().Height)
	assert.Equal(t, beforeSnap, restarted.Engine.Snapshot())

	verifyRes := restarted.Chain.VerifyFromStore(ctx, func() blockchain.Executor {
		return smartcontract.NewEngine()
	})
	assert.True(t, verifyRes.Valid)
	assert.Equal(t, uint64(3), verifyRes.Height)
}

func TestLeaderDownAnotherValidatorProduces(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	cluster := newTestCluster(t)
	cluster.net.SetOnline("node1", false)

	// No fixed leader any more: the API falls back to node2, which relays to node3, and node2 commits with node3's vote.
	tx := makeProjectTx(t, cluster.genesis.ChainID, "no-leader", "nl-1")
	_, err := cluster.client.SubmitTx(ctx, tx)
	require.NoError(t, err)
	require.NoError(t, cluster.nodes["node2"].Consensus.ProduceBlockOnce(ctx))

	assert.Equal(t, uint64(1), cluster.nodes["node2"].Chain.Head().Height)
	assert.Equal(t, "node2", cluster.nodes["node2"].Chain.Head().Proposer)
	assert.Equal(t, cluster.nodes["node2"].Chain.Head().Hash, cluster.nodes["node3"].Chain.Head().Hash)
}

func TestOutsiderAppliesGetsApprovedAndProposes(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	cluster := newTestCluster(t)
	const apiKey = "test-node-key"

	// A node run by another organization: its own random key, not in genesis.
	_, priv, err := blockchain.GenerateKeyPair()
	require.NoError(t, err)
	httpClient := &http.Client{Transport: cluster.net, Timeout: 2 * time.Second}
	outsider, err := app.NewNodeApp(ctx, app.NodeDeps{
		NodeID:     "lembaga-x",
		PrivKey:    priv,
		Genesis:    cluster.genesis,
		Peers:      cluster.urls,
		NodeAPIKey: apiKey,
		Store:      memstore.New(),
		PeerClient: nodeclient.NewWithHTTPClient(nil, apiKey, httpClient),
		Logger:     slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	require.NoError(t, err)
	cluster.net.Register("lembaga-x", outsider.Router)
	require.False(t, outsider.Consensus.IsValidator())

	operatorPost := func(h http.Handler, path, body string) {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		req.Header.Set("X-Node-Key", apiKey)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		require.Equal(t, http.StatusAccepted, rec.Code, rec.Body.String())
	}

	// 1. The outsider applies; its node relays the signed join request to the validators.
	operatorPost(outsider.Router, "/internal/validators/apply", `{"url":"http://lembaga-x","organization":"Lembaga X"}`)
	require.NoError(t, cluster.nodes["node1"].Consensus.ProduceBlockOnce(ctx))

	// 2. Operators of node1 and node2 approve -> majority of 3.
	vote := `{"candidate_id":"lembaga-x","action":"ADD"}`
	operatorPost(cluster.nodes["node1"].Router, "/internal/validators/vote", vote)
	operatorPost(cluster.nodes["node2"].Router, "/internal/validators/vote", vote)
	require.NoError(t, cluster.nodes["node3"].Consensus.ProduceBlockOnce(ctx))
	require.True(t, cluster.nodes["node1"].Chain.Validators().IsMember("lembaga-x"))

	// 3. The outsider syncs, sees itself in the validator set, and proposes the next block itself.
	outsider.Consensus.SyncOnce(ctx)
	require.True(t, outsider.Consensus.IsValidator())

	tx := makeProjectTx(t, cluster.genesis.ChainID, "by-outsider", "bo-1")
	require.NoError(t, cluster.client.ForwardTx(ctx, cluster.urls["node1"], tx))
	require.NoError(t, outsider.Consensus.ProduceBlockOnce(ctx))

	head := cluster.nodes["node1"].Chain.Head()
	assert.Equal(t, uint64(3), head.Height)
	assert.Equal(t, "lembaga-x", head.Proposer)
	assert.Equal(t, head.Hash, outsider.Chain.Head().Hash)
	assert.GreaterOrEqual(t, len(head.Signatures), 3, "quorum is now 3 of 4")
}
