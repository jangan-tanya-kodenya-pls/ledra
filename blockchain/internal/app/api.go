package app

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	nethttp "net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"golang-blockchain/internal/auth"
	"golang-blockchain/internal/blockchain"
	"golang-blockchain/internal/config"
	"golang-blockchain/internal/disbursement"
	"golang-blockchain/internal/document"
	"golang-blockchain/internal/explorer"
	internalhttp "golang-blockchain/internal/http"
	"golang-blockchain/internal/nodeclient"
	"golang-blockchain/internal/project"
	"golang-blockchain/internal/report"
	"golang-blockchain/internal/smartcontract"
	"golang-blockchain/internal/storage/postgres"
)

// APINodeClient unifies all node client operations required by the REST API gateway.
type APINodeClient interface {
	NodeURLs() []string
	PingAny(ctx context.Context) error
	SubmitTx(ctx context.Context, tx blockchain.Transaction) (string, error)
	GetTx(ctx context.Context, hash string) (nodeclient.TxStatusResponse, error)
	GetHead(ctx context.Context, peerURL string) (blockchain.HeadInfo, error)
	GetAnyHead(ctx context.Context) (blockchain.HeadInfo, error)
	GetValidators(ctx context.Context) (nodeclient.ValidatorsResponse, error)
	VerifyChain(ctx context.Context, nodeURL string) (blockchain.VerifyResult, error)
	GetRangeBlocks(ctx context.Context, from uint64, limit int) ([]blockchain.Block, error)
	GetBlock(ctx context.Context, height uint64) (blockchain.Block, error)
	SimulateTx(ctx context.Context, tx blockchain.Transaction) (blockchain.Receipt, error)
	ListProjects(ctx context.Context) ([]*smartcontract.Project, error)
	GetProject(ctx context.Context, id string) (*smartcontract.Project, error)
	GetProjectTxs(ctx context.Context, id string) ([]blockchain.TxLocation, error)
	GetProjectDocuments(ctx context.Context, id string) ([]*smartcontract.Document, error)
	GetRejections(ctx context.Context, projectID string) ([]blockchain.TxLocation, error)
	ListPayments(ctx context.Context, statusFilter, projectID string) ([]*smartcontract.Payment, error)
	GetPayment(ctx context.Context, id string) (*smartcontract.Payment, error)
	GetDocument(ctx context.Context, sha256Hex string) (*smartcontract.Document, error)
}

// APIStore unifies all off-chain database operations required by the REST API gateway.
type APIStore interface {
	Ping(ctx context.Context) error
	UpsertUser(ctx context.Context, user postgres.User) error
	GetUserByUsername(ctx context.Context, username string) (postgres.User, error)
	GetIdempotencyKey(ctx context.Context, actor, key string) (postgres.IdempotencyRecord, bool, error)
	InsertIdempotencyKey(ctx context.Context, rec postgres.IdempotencyRecord) (postgres.IdempotencyRecord, bool, error)
	UpsertFile(ctx context.Context, f postgres.FileRecord) error
	GetFileBySHA256(ctx context.Context, sha256Hex string) (postgres.FileRecord, error)
	CreateCitizenReport(ctx context.Context, rep postgres.CitizenReportRecord) error
	UpdateCitizenReportTxHash(ctx context.Context, id, txHash string) error
	ListCitizenReportsByProject(ctx context.Context, projectID string, limit, offset int) ([]postgres.CitizenReportRecord, error)
}

// APIDeps holds constructor dependencies for NewAPIApp.
type APIDeps struct {
	ChainID           string
	SignerID          string
	SignerPrivKey     ed25519.PrivateKey
	JWTSecret         string
	JWTTTL            time.Duration
	UploadDir         string
	MaxUploadMB       int64
	PublicBaseURL     string
	CitizenRatePerMin  int
	TxWaitTimeout      time.Duration
	TxPollInterval     time.Duration
	CORSAllowedOrigins []string
	Store              APIStore
	Nodes             APINodeClient
	Logger            *slog.Logger
}

// APIApp holds the wired REST API gateway services and router.
type APIApp struct {
	Auth   *auth.Service
	Router *gin.Engine
	Logger *slog.Logger
}

// txSubmitter signs transactions with api-gateway's Ed25519 key and polls for commit on ?wait=true.
type txSubmitter struct {
	chainID      string
	signerID     string
	privKey      ed25519.PrivateKey
	nodes        APINodeClient
	waitTimeout  time.Duration
	pollInterval time.Duration
}

func (s *txSubmitter) BuildUnsignedTx(txType, actor, actorRole string, payload any) (blockchain.Transaction, error) {
	rawPayload, err := json.Marshal(payload)
	if err != nil {
		return blockchain.Transaction{}, fmt.Errorf("marshal tx payload: %w", err)
	}
	nonceID, err := uuid.NewV7()
	if err != nil {
		nonceID = uuid.New()
	}
	tx := blockchain.Transaction{
		ChainID:     s.chainID,
		Type:        txType,
		Signer:      s.signerID,
		Actor:       actor,
		ActorRole:   actorRole,
		Nonce:       nonceID.String(),
		TimestampMs: time.Now().UnixMilli(),
		Payload:     rawPayload,
	}
	tx.Hash = blockchain.HashTransaction(tx)
	return tx, nil
}

func (s *txSubmitter) SubmitAndMaybeWait(
	ctx context.Context,
	txType, actor, actorRole string,
	payload any,
	wait bool,
) (project.SubmitOutcome, error) {
	tx, err := s.BuildUnsignedTx(txType, actor, actorRole, payload)
	if err != nil {
		return project.SubmitOutcome{}, err
	}
	if err := blockchain.SignTransaction(&tx, s.privKey); err != nil {
		return project.SubmitOutcome{}, fmt.Errorf("sign tx: %w", err)
	}

	txHash, err := s.nodes.SubmitTx(ctx, tx)
	if err != nil {
		return project.SubmitOutcome{}, err
	}
	if txHash == "" {
		txHash = tx.Hash
	}

	if !wait {
		return project.SubmitOutcome{
			TxHash:    txHash,
			Committed: false,
		}, nil
	}

	return s.WaitForTx(ctx, txHash)
}

func (s *txSubmitter) WaitForTx(ctx context.Context, txHash string) (project.SubmitOutcome, error) {
	deadline := time.Now().Add(s.waitTimeout)
	poll := s.pollInterval
	if poll <= 0 {
		poll = 200 * time.Millisecond
	}

	for {
		info, err := s.nodes.GetTx(ctx, txHash)
		if err == nil && info.Status == "COMMITTED" && info.Receipt != nil {
			rec := *info.Receipt
			return project.SubmitOutcome{
				TxHash:      txHash,
				Committed:   true,
				BlockHeight: info.BlockHeight,
				Receipt:     &rec,
			}, nil
		}
		if err != nil && !errors.Is(err, nodeclient.ErrNotFound) {
			// Transient error while polling: retry until deadline.
		}

		if time.Now().After(deadline) {
			return project.SubmitOutcome{
				TxHash:    txHash,
				Committed: false,
			}, nil
		}

		timer := time.NewTimer(poll)
		select {
		case <-ctx.Done():
			timer.Stop()
			return project.SubmitOutcome{TxHash: txHash, Committed: false}, nil
		case <-timer.C:
		}
	}
}

// NewAPIApp builds the REST API Gin engine with all endpoints from Section 12.2.
func NewAPIApp(deps APIDeps) *APIApp {
	logger := deps.Logger
	if logger == nil {
		logger = slog.Default()
	}
	waitTimeout := deps.TxWaitTimeout
	if waitTimeout <= 0 {
		waitTimeout = 10 * time.Second
	}
	pollInterval := deps.TxPollInterval
	if pollInterval <= 0 {
		pollInterval = 200 * time.Millisecond
	}

	authSvc := auth.NewService(deps.Store, deps.JWTSecret, deps.JWTTTL)
	txSvc := &txSubmitter{
		chainID:      deps.ChainID,
		signerID:     deps.SignerID,
		privKey:      deps.SignerPrivKey,
		nodes:        deps.Nodes,
		waitTimeout:  waitTimeout,
		pollInterval: pollInterval,
	}

	projHandler := project.NewHandler(deps.Nodes, txSvc, deps.Store, deps.PublicBaseURL)
	docHandler := document.NewHandler(deps.Store, deps.Nodes, txSvc, deps.UploadDir, deps.MaxUploadMB)
	disbHandler := disbursement.NewHandler(deps.Store, deps.Nodes, txSvc)
	reportLimiter := report.NewIPRateLimiter(deps.CitizenRatePerMin)
	reportHandler := report.NewHandler(deps.Store, deps.Nodes, txSvc, deps.UploadDir, deps.MaxUploadMB)
	explorerHandler := explorer.NewHandler(deps.Nodes)

	var extraMiddleware []gin.HandlerFunc
	if len(deps.CORSAllowedOrigins) > 0 {
		extraMiddleware = append(extraMiddleware, internalhttp.CORSMiddleware(deps.CORSAllowedOrigins))
	}
	r := internalhttp.NewEngine(logger, extraMiddleware...)

	r.GET("/readyz", func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 3*time.Second)
		defer cancel()
		if err := deps.Store.Ping(ctx); err != nil {
			internalhttp.WriteError(c, nethttp.StatusServiceUnavailable, internalhttp.ErrNodeUnavailable, "database unavailable", nil)
			return
		}
		if err := deps.Nodes.PingAny(ctx); err != nil {
			internalhttp.WriteError(c, nethttp.StatusServiceUnavailable, internalhttp.ErrNodeUnavailable, "no blockchain node reachable", nil)
			return
		}
		internalhttp.WriteData(c, nethttp.StatusOK, gin.H{"status": "ready"})
	})

	requireAdmin := authSvc.RequireRoles(blockchain.RoleAdmin)
	requireAuditor := authSvc.RequireRoles(blockchain.RoleAuditor)
	requireAdminOrAuditor := authSvc.RequireRoles(blockchain.RoleAdmin, blockchain.RoleAuditor)
	optionalAuth := authSvc.OptionalAuth()

	v1 := r.Group("/api/v1")
	{
		v1.POST("/auth/login", authSvc.HandleLogin)

		v1.POST("/projects", requireAdmin, projHandler.HandleCreate)
		v1.GET("/projects", optionalAuth, projHandler.HandleList)
		v1.GET("/projects/:id", optionalAuth, projHandler.HandleGet)
		v1.POST("/projects/:id/milestones/:mid/progress", requireAdmin, projHandler.HandleUpdateProgress)

		v1.POST("/projects/:id/documents", requireAdmin, docHandler.HandleUpload)
		v1.GET("/projects/:id/documents", docHandler.HandleListProjectDocuments)
		v1.GET("/documents/:sha256", requireAdminOrAuditor, docHandler.HandleDownload)
		v1.POST("/documents/verify", docHandler.HandleVerify)

		v1.POST("/projects/:id/disbursements", requireAdmin, disbHandler.HandleSubmit)
		v1.POST("/projects/:id/disbursements/simulate", requireAdmin, disbHandler.HandleSimulate)
		v1.GET("/projects/:id/payments", optionalAuth, disbHandler.HandleListProjectPayments)
		v1.GET("/payments/:payment_id", optionalAuth, disbHandler.HandleGetPayment)

		v1.POST("/projects/:id/freeze", requireAuditor, projHandler.HandleFreeze)
		v1.POST("/projects/:id/unfreeze", requireAuditor, projHandler.HandleUnfreeze)

		v1.GET("/projects/:id/qr.png", projHandler.HandleQR)
		v1.GET("/public/projects/:id", projHandler.HandlePublicSummary)

		v1.POST("/reports", reportLimiter.Middleware(), reportHandler.HandleCreate)
		v1.GET("/projects/:id/reports", reportHandler.HandleListByProject)

		v1.GET("/explorer/blocks", optionalAuth, explorerHandler.HandleListBlocks)
		v1.GET("/explorer/blocks/:height", optionalAuth, explorerHandler.HandleGetBlock)
		v1.GET("/explorer/tx/:hash", optionalAuth, explorerHandler.HandleGetTx)
		v1.GET("/explorer/verify", explorerHandler.HandleVerify)
		v1.GET("/explorer/nodes", explorerHandler.HandleNodes)
		v1.GET("/explorer/validators", explorerHandler.HandleValidators)

		v1.GET("/audit/projects/:id/trail", requireAdminOrAuditor, explorerHandler.HandleAuditProjectTrail)
		v1.GET("/audit/rejections", requireAdminOrAuditor, explorerHandler.HandleAuditRejections)
	}

	return &APIApp{
		Auth:   authSvc,
		Router: r,
		Logger: logger,
	}
}

// RunAPI initializes DB, seeds users, wires the REST API gateway, and runs the HTTP server.
func RunAPI(ctx context.Context, cfg config.APIConfig, logger *slog.Logger) error {
	privKey, err := blockchain.DecodePrivateKeySeed(cfg.SignerPrivateKey)
	if err != nil {
		return fmt.Errorf("decode SIGNER_PRIVATE_KEY: %w", err)
	}

	if cfg.AutoMigrate {
		if err := postgres.MigrateAPI(cfg.DatabaseURL); err != nil {
			return fmt.Errorf("auto-migrate api db: %w", err)
		}
	}

	pool, err := postgres.OpenPool(ctx, cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("open api postgres pool: %w", err)
	}
	defer pool.Close()

	repo := postgres.NewAPIRepo(pool)
	nodes := nodeclient.New(cfg.NodeURLs, cfg.NodeAPIKey, 5*time.Second)

	apiApp := NewAPIApp(APIDeps{
		ChainID:           cfg.ChainID,
		SignerID:          cfg.SignerID,
		SignerPrivKey:     privKey,
		JWTSecret:         cfg.JWTSecret,
		JWTTTL:            cfg.JWTTTL,
		UploadDir:         cfg.UploadDir,
		MaxUploadMB:       cfg.MaxUploadMB,
		PublicBaseURL:     cfg.PublicBaseURL,
		CitizenRatePerMin:  cfg.CitizenRatePerMin,
		TxWaitTimeout:      time.Duration(cfg.TxWaitTimeoutMs) * time.Millisecond,
		CORSAllowedOrigins: cfg.CORSAllowedOrigins,
		Store:              repo,
		Nodes:             nodes,
		Logger:            logger,
	})

	seedUsers, err := cfg.ParseSeedUsers()
	if err != nil {
		return fmt.Errorf("parse SEED_USERS: %w", err)
	}
	if len(seedUsers) > 0 {
		if err := apiApp.Auth.SeedUsers(ctx, seedUsers); err != nil {
			return fmt.Errorf("seed users: %w", err)
		}
	}

	return internalhttp.RunServer(ctx, cfg.HTTPAddr, apiApp.Router, logger)
}
