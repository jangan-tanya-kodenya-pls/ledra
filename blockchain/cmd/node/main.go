package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"golang-blockchain/internal/app"
	"golang-blockchain/internal/config"
	internalhttp "golang-blockchain/internal/http"
)

func main() {
	cfg, err := config.LoadNodeConfig()
	if err != nil {
		slog.Error("failed to load node config", slog.Any("error", err))
		os.Exit(1)
	}

	logger := internalhttp.NewLogger("node", cfg.NodeID, cfg.LogLevel)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if err := app.RunNode(ctx, cfg, logger); err != nil {
		logger.Error("node exited with error", slog.Any("error", err))
		os.Exit(1)
	}
}
