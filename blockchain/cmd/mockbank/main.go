package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"golang-blockchain/internal/config"
	internalhttp "golang-blockchain/internal/http"
	"golang-blockchain/internal/payment/mockbank"
)

func main() {
	cfg, err := config.LoadMockBankConfig()
	if err != nil {
		slog.Error("failed to load mockbank config", slog.Any("error", err))
		os.Exit(1)
	}

	logger := internalhttp.NewLogger("mockbank", "", cfg.LogLevel)
	srv := mockbank.NewServer(
		cfg.BankAPIKey,
		time.Duration(cfg.PendingDelayMs)*time.Millisecond,
		time.Duration(cfg.TimeoutDelayMs)*time.Millisecond,
		logger,
	)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if err := internalhttp.RunServer(ctx, cfg.HTTPAddr, srv.Router(), logger); err != nil {
		logger.Error("mockbank server exited with error", slog.Any("error", err))
		os.Exit(1)
	}
}
