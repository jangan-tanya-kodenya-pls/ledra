package app

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"golang-blockchain/internal/blockchain"
	"golang-blockchain/internal/config"
	internalhttp "golang-blockchain/internal/http"
	"golang-blockchain/internal/nodeclient"
	"golang-blockchain/internal/payment"
)

// RunWorker wires and starts the stateless payment orchestrator worker and its /healthz endpoint.
func RunWorker(ctx context.Context, cfg config.WorkerConfig, logger *slog.Logger) error {
	privKey, err := blockchain.DecodePrivateKeySeed(cfg.SignerPrivateKey)
	if err != nil {
		return fmt.Errorf("decode SIGNER_PRIVATE_KEY: %w", err)
	}

	nodes := nodeclient.New(cfg.NodeURLs, cfg.NodeAPIKey, 5*time.Second)
	bank := payment.NewHTTPBankAdapter(
		cfg.BankBaseURL,
		cfg.BankAPIKey,
		time.Duration(cfg.BankTimeoutMs)*time.Millisecond,
	)

	orch := payment.NewOrchestrator(payment.OrchestratorOptions{
		ChainID:           cfg.ChainID,
		SignerID:          cfg.SignerID,
		SignerPrivKey:     privKey,
		Nodes:             nodes,
		Bank:              bank,
		Logger:            logger,
		BankTimeout:       time.Duration(cfg.BankTimeoutMs) * time.Millisecond,
		MaxRetries:        cfg.BankMaxRetries,
		RetryBaseDelay:    time.Duration(cfg.BankRetryBaseMs) * time.Millisecond,
		PollInterval:      time.Duration(cfg.PollIntervalMs) * time.Millisecond,
		ReconcileInterval: time.Duration(cfg.ReconcileIntervalMs) * time.Millisecond,
	})

	engine := internalhttp.NewEngine(logger)

	loopCtx, cancelLoop := context.WithCancel(ctx)
	loopDone := make(chan struct{})
	go func() {
		defer close(loopDone)
		orch.Run(loopCtx)
	}()

	srvErr := internalhttp.RunServer(ctx, cfg.HTTPAddr, engine, logger)
	cancelLoop()
	<-loopDone
	return srvErr
}
