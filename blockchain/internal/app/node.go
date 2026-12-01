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
}

// NodeDeps groups constructor dependencies for NewNodeApp (enables both Postgres and in-memory test wiring).
type NodeDeps struct {
	NodeID         string
	LeaderID       string
	PrivKey        ed25519.PrivateKey
	Genesis        *blockchain.Genesis
	Peers          map[string]string
	NodeAPIKey     string
	Store          blockchain.BlockStore
	PeerClient     blockchain.PeerClient
	Logger         *slog.Logger
	BlockInterval  time.Duration
	MaxTxPerBlock  int
	ProposeTimeout time.Duration
	SyncInterval   time.Duration
}

// NewNodeApp creates and initializes a NodeApp (without starting background goroutines yet).
func NewNodeApp(ctx context.Context, deps NodeDeps) (*NodeApp, error) {
	if deps.Logger == nil {
		deps.Logger = slog.Default()
	}

	engine := smartcontract.NewEngine()
	chain := blockchain.NewChain(deps.Genesis, deps.LeaderID, deps.Store, engine)
	if err := chain.Init(ctx); err != nil {
		return nil, fmt.Errorf("init chain: %w", err)
	}

	mempool := blockchain.NewMempool(0)
	cons := blockchain.NewConsensus(blockchain.ConsensusOptions{
		NodeID:         deps.NodeID,
		LeaderID:       deps.LeaderID,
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
	})

	app := &NodeApp{
		Chain:     chain,
		Engine:    engine,
		Consensus: cons,
		Logger:    deps.Logger,
	}
	app.Router = app.buildRouter(deps.NodeAPIKey)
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

	privKey, err := blockchain.DecodePrivateKeySeed(cfg.NodePrivateKey)
	if err != nil {
		return fmt.Errorf("decode NODE_PRIVATE_KEY: %w", err)
	}

	peers, err := cfg.PeerMap()
	if err != nil {
		return fmt.Errorf("parse peers: %w", err)
	}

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
		LeaderID:       cfg.LeaderID,
		PrivKey:        privKey,
		Genesis:        genesis,
		Peers:          peers,
		NodeAPIKey:     cfg.NodeAPIKey,
		Store:          store,
		PeerClient:     peerClient,
		Logger:         logger,
		BlockInterval:  time.Duration(cfg.BlockIntervalMs) * time.Millisecond,
		MaxTxPerBlock:  cfg.MaxTxPerBlock,
		ProposeTimeout: time.Duration(cfg.ProposeTimeoutMs) * time.Millisecond,
		SyncInterval:   time.Duration(cfg.SyncIntervalMs) * time.Millisecond,
	})
	if err != nil {
		return err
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

	srvErr := internalhttp.RunServer(ctx, cfg.HTTPAddr, nodeApp.Router, logger)
	cancelLoop()
	<-loopDone
	return srvErr
}

func (a *NodeApp) buildRouter(nodeAPIKey string) *gin.Engine {
	r := internalhttp.NewEngine(a.Logger)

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
		internal.GET("/chain/verify", a.handleVerifyChain)
		internal.GET("/blocks", a.handleRangeBlocks)
		internal.GET("/blocks/:height", a.handleGetBlock)
		internal.POST("/consensus/propose", a.handlePropose)
		internal.POST("/consensus/commit", a.handleCommit)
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
