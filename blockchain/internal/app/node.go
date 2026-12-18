package app

import (
	"context"
	"crypto/ed25519"
	"errors"
	"fmt"
	"log/slog"
	nethttp "net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"golang-blockchain/internal/blockchain"
	"golang-blockchain/internal/config"
	internalhttp "golang-blockchain/internal/http"
	"golang-blockchain/internal/nodeclient"
	"golang-blockchain/internal/p2p"
	"golang-blockchain/internal/smartcontract"
	"golang-blockchain/internal/storage/filestore"
	"golang-blockchain/internal/storage/postgres"
)

// NodeApp wires a validator node's chain, smart contract engine, consensus, and internal HTTP API.
type NodeApp struct {
	Chain     *blockchain.Chain
	Engine    *smartcontract.Engine
	Consensus *blockchain.Consensus
	Router    *gin.Engine
	Logger    *slog.Logger

	nodeID  string
	privKey ed25519.PrivateKey
}

// NodeDeps groups constructor dependencies for NewNodeApp (enables both Postgres and in-memory test wiring).
type NodeDeps struct {
	NodeID         string
	PrivKey        ed25519.PrivateKey
	Genesis        *blockchain.Genesis
	Peers          map[string]string
	NodeAPIKey     string
	P2PPublic      bool // serve /p2p/* without X-Node-Key so anyone can run a full node
	Store          blockchain.BlockStore
	PeerClient     blockchain.PeerClient
	Logger         *slog.Logger
	BlockInterval  time.Duration
	MaxTxPerBlock  int
	ProposeTimeout time.Duration
	SyncInterval   time.Duration
	RoundTimeout   time.Duration
	LockFile       string
}

// NewNodeApp creates and initializes a NodeApp (without starting background goroutines yet).
func NewNodeApp(ctx context.Context, deps NodeDeps) (*NodeApp, error) {
	if deps.Logger == nil {
		deps.Logger = slog.Default()
	}

	engine := smartcontract.NewEngine()
	chain := blockchain.NewChain(deps.Genesis, deps.Store, engine)
	if err := chain.Init(ctx); err != nil {
		return nil, fmt.Errorf("init chain: %w", err)
	}

	mempool := blockchain.NewMempool(0)
	cons := blockchain.NewConsensus(blockchain.ConsensusOptions{
		NodeID:         deps.NodeID,
		PrivKey:        deps.PrivKey,
		Peers:          deps.Peers,
		Chain:          chain,
		Mempool:        mempool,
		PeerClient:     deps.PeerClient,
		Logger:         deps.Logger,
		BlockInterval:  deps.BlockInterval,
		MaxTxPerBlock:  deps.MaxTxPerBlock,
		ProposeTimeout: deps.ProposeTimeout,
		SyncInterval:   deps.SyncInterval,
		RoundTimeout:   deps.RoundTimeout,
		LockFile:       deps.LockFile,
	})

	app := &NodeApp{
		Chain:     chain,
		Engine:    engine,
		Consensus: cons,
		Logger:    deps.Logger,
		nodeID:    deps.NodeID,
		privKey:   deps.PrivKey,
	}
	app.Router = app.buildRouter(deps.NodeAPIKey, deps.P2PPublic)
	return app, nil
}

// RunNode runs the production node binary startup lifecycle per Section 8.9.
func RunNode(ctx context.Context, cfg config.NodeConfig, logger *slog.Logger) error {
	// 1. Load genesis and run migrations if AUTO_MIGRATE=true.
	genesis, err := blockchain.LoadGenesis(cfg.GenesisFile)
	if err != nil {
		return fmt.Errorf("load genesis: %w", err)
	}
	if genesis.ChainID != cfg.ChainID {
		return fmt.Errorf("CHAIN_ID %q does not match genesis chain_id %q", cfg.ChainID, genesis.ChainID)
	}

	// NODE_PRIVATE_KEY is optional: without it the node is an observer; with it the node can join
	// as a validator directly via /internal/validators/apply and starts voting/proposing next block.
	var privKey ed25519.PrivateKey
	if cfg.NodePrivateKey != "" {
		if privKey, err = blockchain.DecodePrivateKeySeed(cfg.NodePrivateKey); err != nil {
			return fmt.Errorf("decode NODE_PRIVATE_KEY: %w", err)
		}
	}

	staticPeers, err := cfg.ParsePeers()
	if err != nil {
		return fmt.Errorf("parse PEERS: %w", err)
	}
	delete(staticPeers, cfg.NodeID)

	peers := make(map[string]string, len(staticPeers))
	for id, u := range staticPeers {
		peers[id] = u
	}

	resolver := p2p.NewResolver(cfg.DNSResolver)
	discover := func(ctx context.Context) map[string]string {
		return p2p.Discover(ctx, p2p.Sources{
			DNSSeeds: cfg.DNSSeeds, LookupHost: resolver.LookupHost, Probe: p2p.NewHTTPProbe(cfg.NodeAPIKey),
			SeedPorts: cfg.DNSSeedPorts, Logger: logger,
		})
	}
	if len(cfg.DNSSeeds) > 0 {
		discoverCtx, cancelDiscover := context.WithTimeout(ctx, 3*time.Second)
		discovered := discover(discoverCtx)
		cancelDiscover()
		for id, u := range discovered {
			if id == cfg.NodeID {
				continue
			}
			if _, pinned := staticPeers[id]; pinned {
				continue
			}
			peers[id] = u
		}
	}
	logger.Info("p2p: initial peers configured", slog.Int("peers", len(peers)), slog.Int("static_peers", len(staticPeers)))

	var store blockchain.BlockStore
	if cfg.BlocksDir != "" {
		// Bitcoin-style nc00000.dat, nc00001.dat, ... with genesis at the start of nc00000.dat.
		if store, err = filestore.Open(cfg.BlocksDir, 0); err != nil {
			return fmt.Errorf("open block files: %w", err)
		}
	} else {
		if cfg.AutoMigrate {
			if err := postgres.MigrateNode(cfg.DatabaseURL); err != nil {
				return fmt.Errorf("auto-migrate node db: %w", err)
			}
		}
		pool, err := postgres.OpenPool(ctx, cfg.DatabaseURL)
		if err != nil {
			return fmt.Errorf("open postgres pool: %w", err)
		}
		defer pool.Close()
		store = postgres.NewBlockStore(pool)
	}
	peerClient := nodeclient.New(nil, cfg.NodeAPIKey, time.Duration(cfg.ProposeTimeoutMs)*time.Millisecond)

	// 2 & 3. Init genesis / replay all blocks from DB.
	nodeApp, err := NewNodeApp(ctx, NodeDeps{
		NodeID:         cfg.NodeID,
		PrivKey:        privKey,
		Genesis:        genesis,
		Peers:          peers,
		NodeAPIKey:     cfg.NodeAPIKey,
		P2PPublic:      cfg.P2PPublic,
		Store:          store,
		PeerClient:     peerClient,
		Logger:         logger,
		BlockInterval:  time.Duration(cfg.BlockIntervalMs) * time.Millisecond,
		MaxTxPerBlock:  cfg.MaxTxPerBlock,
		ProposeTimeout: time.Duration(cfg.ProposeTimeoutMs) * time.Millisecond,
		SyncInterval:   time.Duration(cfg.SyncIntervalMs) * time.Millisecond,
		RoundTimeout:   time.Duration(cfg.RoundTimeoutMs) * time.Millisecond,
		LockFile:       cfg.LockFile,
	})
	if err != nil {
		return err
	}
	// A validator seat (genesis or approved on-chain) is only usable with the matching key.
	if pub, isValidator := nodeApp.Chain.Validators().MemberKey(cfg.NodeID); isValidator {
		if privKey == nil || !pub.Equal(privKey.Public()) {
			return fmt.Errorf("NODE_ID %q is a validator but NODE_PRIVATE_KEY is missing or does not match its public key", cfg.NodeID)
		}
	} else {
		logger.Info("NODE_ID is not a current validator; running as observer full node", slog.String("node_id", cfg.NodeID))
	}

	// 4. Initial sync from peers before marking /readyz healthy.
	nodeApp.Consensus.SyncOnce(ctx)
	nodeApp.Consensus.SetReady(true)

	// 5. Start background consensus/sync loops and HTTP server.
	loopCtx, cancelLoop := context.WithCancel(ctx)
	loopDone := make(chan struct{})
	go func() {
		defer close(loopDone)
		nodeApp.Consensus.Run(loopCtx)
	}()
	if len(cfg.DNSSeeds) > 0 {
		go runDiscovery(loopCtx, nodeApp.Consensus, discover, staticPeers, time.Duration(cfg.DiscoveryIntervalMs)*time.Millisecond, logger)
	}

	srvErr := internalhttp.RunServer(ctx, cfg.HTTPAddr, nodeApp.Router, logger)
	cancelLoop()
	<-loopDone
	return srvErr
}

// runDiscovery asks the DNS seed again so nodes that start later (or that the seed only just saw) are
// added to the address book. With no peers yet it retries every 2s instead of waiting a full interval.
func runDiscovery(ctx context.Context, cons *blockchain.Consensus, discover func(context.Context) map[string]string,
	pinnedPeers map[string]string, interval time.Duration, logger *slog.Logger) {
	if interval <= 0 {
		interval = 30 * time.Second
	}
	for {
		for id, u := range discover(ctx) {
			if _, pinned := pinnedPeers[id]; pinned {
				continue
			}
			if cons.AddPeer(id, u) {
				logger.Info("p2p: discovered peer", slog.String("peer_id", id), slog.String("url", u))
				cons.TriggerSync()
				cons.RelayPendingTxs(ctx, id, u)
			}
		}
		wait := interval
		if len(cons.Peers()) == 0 {
			wait = 2 * time.Second
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

func (a *NodeApp) buildRouter(nodeAPIKey string, p2pPublic bool) *gin.Engine {
	r := internalhttp.NewEngine(a.Logger)

	// /p2p/* is the read-only replication surface (head, blocks, peer list). Blocks are quorum-signed,
	// so any full node can verify what it downloads; public access is opt-in via P2P_PUBLIC.
	p2pGroup := r.Group("/p2p")
	if !p2pPublic {
		p2pGroup.Use(internalhttp.NodeKeyMiddleware(nodeAPIKey))
	}
	p2pGroup.GET("/head", a.handleGetHead)
	p2pGroup.GET("/blocks", a.handleRangeBlocks)
	p2pGroup.GET("/validators", a.handleGetValidators)
	// Consensus and tx relay are authenticated by signatures (proposer vote, quorum votes, tx signer),
	// so validators run by other organizations can take part without sharing NODE_API_KEY.
	p2pGroup.POST("/tx", a.handleRelayTx)
	p2pGroup.POST("/consensus/propose", a.handlePropose)
	p2pGroup.POST("/consensus/commit", a.handleCommit)
	p2pGroup.GET("/consensus/lock", a.handleGetLock)

	r.GET("/readyz", func(c *gin.Context) {
		if !a.Consensus.IsReady() {
			internalhttp.WriteError(c, nethttp.StatusServiceUnavailable, internalhttp.ErrNodeUnavailable, "node not ready", nil)
			return
		}
		internalhttp.WriteData(c, nethttp.StatusOK, gin.H{"status": "ready"})
	})

	internal := r.Group("/internal", internalhttp.NodeKeyMiddleware(nodeAPIKey))
	{
		internal.POST("/tx", a.handleSubmitTx)
		internal.GET("/tx/:hash", a.handleGetTx)
		internal.GET("/chain/head", a.handleGetHead)
		internal.GET("/peers", func(c *gin.Context) { internalhttp.WriteData(c, nethttp.StatusOK, a.Consensus.Peers()) }) // address book from DNS seed discovery
		internal.GET("/chain/verify", a.handleVerifyChain)
		internal.GET("/blocks", a.handleRangeBlocks)
		internal.GET("/blocks/:height", a.handleGetBlock)
		internal.POST("/validators/apply", a.handleValidatorApply)
		internal.POST("/validators/vote", a.handleValidatorVote)
		internal.POST("/contract/simulate", a.handleSimulate)
		internal.GET("/state/projects", a.handleListProjects)
		internal.GET("/state/projects/:id", a.handleGetProject)
		internal.GET("/state/projects/:id/txs", a.handleGetProjectTxs)
		internal.GET("/state/projects/:id/documents", a.handleGetProjectDocuments)
		internal.GET("/state/rejections", a.handleGetRejections)
		internal.GET("/state/payments", a.handleListPayments)
		internal.GET("/state/payments/:id", a.handleGetPayment)
		internal.GET("/state/documents/:sha256", a.handleGetDocument)
	}

	return r
}

func (a *NodeApp) handleSubmitTx(c *gin.Context) {
	var tx blockchain.Transaction
	if err := c.ShouldBindJSON(&tx); err != nil {
		internalhttp.WriteError(c, nethttp.StatusBadRequest, internalhttp.ErrInvalidPayload, "invalid transaction JSON", nil)
		return
	}

	if err := a.Consensus.SubmitTx(c.Request.Context(), tx); err != nil {
		internalhttp.WriteDomainError(c, err)
		return
	}

	internalhttp.WriteData(c, nethttp.StatusAccepted, gin.H{"tx_hash": tx.Hash})
}

func (a *NodeApp) handleRelayTx(c *gin.Context) {
	var tx blockchain.Transaction
	if err := c.ShouldBindJSON(&tx); err != nil {
		internalhttp.WriteError(c, nethttp.StatusBadRequest, internalhttp.ErrInvalidPayload, "invalid transaction JSON", nil)
		return
	}
	if err := a.Consensus.ReceiveTx(tx); err != nil {
		internalhttp.WriteDomainError(c, err)
		return
	}
	internalhttp.WriteData(c, nethttp.StatusAccepted, gin.H{"tx_hash": tx.Hash})
}

func (a *NodeApp) handleGetLock(c *gin.Context) {
	h, err := strconv.ParseUint(c.Query("height"), 10, 64)
	if err != nil {
		internalhttp.WriteError(c, nethttp.StatusBadRequest, internalhttp.ErrValidation, "invalid height", nil)
		return
	}
	blk, ok := a.Consensus.LockedBlock(h)
	if !ok {
		internalhttp.WriteError(c, nethttp.StatusNotFound, internalhttp.ErrNotFound, "no lock at height", nil)
		return
	}
	internalhttp.WriteData(c, nethttp.StatusOK, blk)
}

func (a *NodeApp) handleGetValidators(c *gin.Context) {
	snap := a.Chain.Validators().Snapshot()
	internalhttp.WriteData(c, nethttp.StatusOK, gin.H{
		"quorum":       snap.Quorum,
		"validators":   snap.Validators,
		"applications": snap.Applications,
		"votes":        snap.Votes,
		"slot_leader":  a.Consensus.SlotLeader(),
	})
}

// handleValidatorApply lets this node's operator join the validator set immediately (self-signed with NODE_PRIVATE_KEY).
func (a *NodeApp) handleValidatorApply(c *gin.Context) {
	var req struct {
		URL          string `json:"url" binding:"required"`
		Organization string `json:"organization"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		internalhttp.WriteError(c, nethttp.StatusBadRequest, internalhttp.ErrValidation, "url is required", nil)
		return
	}
	a.submitGovernanceTx(c, blockchain.TxValidatorJoinRequested, blockchain.ValidatorJoinPayload{
		ValidatorID:  a.nodeID,
		PublicKey:    blockchain.EncodePublicKey(a.privKey.Public().(ed25519.PublicKey)),
		URL:          req.URL,
		Organization: req.Organization,
	})
}

// handleValidatorVote lets a validator operator vote ADD/REJECT on an application or REMOVE on a validator.
func (a *NodeApp) handleValidatorVote(c *gin.Context) {
	var req blockchain.ValidatorVotePayload
	if err := c.ShouldBindJSON(&req); err != nil {
		internalhttp.WriteError(c, nethttp.StatusBadRequest, internalhttp.ErrInvalidPayload, "invalid vote JSON", nil)
		return
	}
	a.submitGovernanceTx(c, blockchain.TxValidatorVote, req)
}

func (a *NodeApp) submitGovernanceTx(c *gin.Context, txType string, payload any) {
	if a.privKey == nil {
		internalhttp.WriteError(c, nethttp.StatusBadRequest, internalhttp.ErrValidation, "NODE_PRIVATE_KEY is not configured on this node", nil)
		return
	}
	tx, err := blockchain.NewGovernanceTx(a.Chain.Genesis().ChainID, txType, a.nodeID, payload, a.privKey, time.Now().UnixMilli())
	if err != nil {
		internalhttp.WriteDomainError(c, err)
		return
	}
	if err := a.Consensus.SubmitTx(c.Request.Context(), tx); err != nil {
		internalhttp.WriteDomainError(c, err)
		return
	}
	internalhttp.WriteData(c, nethttp.StatusAccepted, gin.H{"tx_hash": tx.Hash})
}

func (a *NodeApp) handleGetTx(c *gin.Context) {
	hash := c.Param("hash")
	if loc, ok := a.Chain.GetTx(hash); ok {
		receipt := loc.Receipt
		internalhttp.WriteData(c, nethttp.StatusOK, nodeclient.TxStatusResponse{
			Status:      "COMMITTED",
			BlockHeight: loc.BlockHeight,
			Tx:          loc.Tx,
			Receipt:     &receipt,
		})
		return
	}

	if tx, ok := a.Consensus.Mempool().Get(hash); ok {
		internalhttp.WriteData(c, nethttp.StatusOK, nodeclient.TxStatusResponse{
			Status: "PENDING",
			Tx:     tx,
		})
		return
	}

	internalhttp.WriteError(c, nethttp.StatusNotFound, internalhttp.ErrNotFound, "transaction not found", nil)
}

func (a *NodeApp) handleGetHead(c *gin.Context) {
	internalhttp.WriteData(c, nethttp.StatusOK, a.Consensus.HeadInfo())
}

func (a *NodeApp) handleVerifyChain(c *gin.Context) {
	res := a.Chain.VerifyFromStore(c.Request.Context(), func() blockchain.Executor {
		return smartcontract.NewEngine()
	})
	internalhttp.WriteData(c, nethttp.StatusOK, res)
}

func (a *NodeApp) handleRangeBlocks(c *gin.Context) {
	from := uint64(0)
	if rawFrom := c.Query("from"); rawFrom != "" {
		v, err := strconv.ParseUint(rawFrom, 10, 64)
		if err != nil {
			internalhttp.WriteError(c, nethttp.StatusBadRequest, internalhttp.ErrValidation, "invalid from height", nil)
			return
		}
		from = v
	}

	limit := 20
	if rawLimit := c.Query("limit"); rawLimit != "" {
		v, err := strconv.Atoi(rawLimit)
		if err != nil || v <= 0 {
			internalhttp.WriteError(c, nethttp.StatusBadRequest, internalhttp.ErrValidation, "invalid limit", nil)
			return
		}
		limit = v
	}
	if limit > 100 {
		limit = 100
	}

	blocks, err := a.Chain.RangeBlocks(c.Request.Context(), from, limit)
	if err != nil {
		internalhttp.WriteDomainError(c, err)
		return
	}
	internalhttp.WriteData(c, nethttp.StatusOK, blocks)
}

func (a *NodeApp) handleGetBlock(c *gin.Context) {
	h, err := strconv.ParseUint(c.Param("height"), 10, 64)
	if err != nil {
		internalhttp.WriteError(c, nethttp.StatusBadRequest, internalhttp.ErrValidation, "invalid block height", nil)
		return
	}

	blk, err := a.Chain.GetBlock(c.Request.Context(), h)
	if err != nil {
		if errors.Is(err, blockchain.ErrBlockNotFound) {
			internalhttp.WriteError(c, nethttp.StatusNotFound, internalhttp.ErrNotFound, "block not found", nil)
			return
		}
		internalhttp.WriteDomainError(c, err)
		return
	}
	internalhttp.WriteData(c, nethttp.StatusOK, blk)
}

func (a *NodeApp) handlePropose(c *gin.Context) {
	var blk blockchain.Block
	if err := c.ShouldBindJSON(&blk); err != nil {
		internalhttp.WriteError(c, nethttp.StatusBadRequest, internalhttp.ErrInvalidPayload, "invalid proposal block JSON", nil)
		return
	}

	vote, err := a.Consensus.HandlePropose(blk)
	if err != nil {
		internalhttp.WriteError(c, nethttp.StatusConflict, internalhttp.ErrConflict, err.Error(), nil)
		return
	}
	internalhttp.WriteData(c, nethttp.StatusOK, vote)
}

func (a *NodeApp) handleCommit(c *gin.Context) {
	var blk blockchain.Block
	if err := c.ShouldBindJSON(&blk); err != nil {
		internalhttp.WriteError(c, nethttp.StatusBadRequest, internalhttp.ErrInvalidPayload, "invalid commit block JSON", nil)
		return
	}

	if err := a.Consensus.HandleCommit(c.Request.Context(), blk); err != nil {
		internalhttp.WriteError(c, nethttp.StatusConflict, internalhttp.ErrConflict, err.Error(), nil)
		return
	}
	internalhttp.WriteData(c, nethttp.StatusOK, gin.H{"status": "committed"})
}

func (a *NodeApp) handleSimulate(c *gin.Context) {
	var tx blockchain.Transaction
	if err := c.ShouldBindJSON(&tx); err != nil {
		internalhttp.WriteError(c, nethttp.StatusBadRequest, internalhttp.ErrInvalidPayload, "invalid simulation tx JSON", nil)
		return
	}

	receipt := a.Engine.Simulate(tx, time.Now().UnixMilli())
	internalhttp.WriteData(c, nethttp.StatusOK, receipt)
}

func (a *NodeApp) handleListProjects(c *gin.Context) {
	snap := a.Engine.Snapshot()
	out := make([]*smartcontract.Project, 0, len(snap.Projects))
	for _, p := range snap.Projects {
		out = append(out, p)
	}
	slices.SortFunc(out, func(x, y *smartcontract.Project) int {
		if x.CreatedAtMs != y.CreatedAtMs {
			if x.CreatedAtMs > y.CreatedAtMs {
				return -1
			}
			return 1
		}
		return strings.Compare(x.ID, y.ID)
	})
	internalhttp.WriteData(c, nethttp.StatusOK, out)
}

func (a *NodeApp) handleGetProject(c *gin.Context) {
	snap := a.Engine.Snapshot()
	p, ok := snap.Projects[c.Param("id")]
	if !ok {
		internalhttp.WriteError(c, nethttp.StatusNotFound, internalhttp.ErrNotFound, "project not found", nil)
		return
	}
	internalhttp.WriteData(c, nethttp.StatusOK, p)
}

func (a *NodeApp) handleGetProjectTxs(c *gin.Context) {
	txs := a.Chain.ProjectTxs(c.Param("id"))
	internalhttp.WriteData(c, nethttp.StatusOK, txs)
}

func (a *NodeApp) handleGetProjectDocuments(c *gin.Context) {
	snap := a.Engine.Snapshot()
	docsMap := snap.ProjectDocuments[c.Param("id")]
	out := make([]*smartcontract.Document, 0, len(docsMap))
	for _, d := range docsMap {
		out = append(out, d)
	}
	slices.SortFunc(out, func(x, y *smartcontract.Document) int {
		if x.RegisteredAtMs != y.RegisteredAtMs {
			if x.RegisteredAtMs < y.RegisteredAtMs {
				return -1
			}
			return 1
		}
		return strings.Compare(x.SHA256, y.SHA256)
	})
	internalhttp.WriteData(c, nethttp.StatusOK, out)
}

func (a *NodeApp) handleGetRejections(c *gin.Context) {
	projectID := c.Query("project_id")
	rejs := a.Chain.Rejections(projectID)
	internalhttp.WriteData(c, nethttp.StatusOK, rejs)
}

func (a *NodeApp) handleListPayments(c *gin.Context) {
	statusFilter := parseCSVSet(c.Query("status"))
	projectID := strings.TrimSpace(c.Query("project_id"))

	snap := a.Engine.Snapshot()
	out := make([]*smartcontract.Payment, 0, len(snap.Payments))
	for _, pay := range snap.Payments {
		if projectID != "" && pay.ProjectID != projectID {
			continue
		}
		if len(statusFilter) > 0 {
			if _, ok := statusFilter[pay.Status]; !ok {
				continue
			}
		}
		out = append(out, pay)
	}
	slices.SortFunc(out, func(x, y *smartcontract.Payment) int {
		if x.CreatedAtMs != y.CreatedAtMs {
			if x.CreatedAtMs < y.CreatedAtMs {
				return -1
			}
			return 1
		}
		return strings.Compare(x.ID, y.ID)
	})
	internalhttp.WriteData(c, nethttp.StatusOK, out)
}

func (a *NodeApp) handleGetPayment(c *gin.Context) {
	snap := a.Engine.Snapshot()
	pay, ok := snap.Payments[c.Param("id")]
	if !ok {
		internalhttp.WriteError(c, nethttp.StatusNotFound, internalhttp.ErrNotFound, "payment not found", nil)
		return
	}
	internalhttp.WriteData(c, nethttp.StatusOK, pay)
}

func (a *NodeApp) handleGetDocument(c *gin.Context) {
	snap := a.Engine.Snapshot()
	doc, ok := snap.Documents[c.Param("sha256")]
	if !ok {
		internalhttp.WriteError(c, nethttp.StatusNotFound, internalhttp.ErrNotFound, "document not found", nil)
		return
	}
	internalhttp.WriteData(c, nethttp.StatusOK, doc)
}

func parseCSVSet(raw string) map[string]struct{} {
	out := map[string]struct{}{}
	for _, part := range strings.Split(raw, ",") {
		p := strings.TrimSpace(part)
		if p != "" {
			out[p] = struct{}{}
		}
	}
	return out
}
