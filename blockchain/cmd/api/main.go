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
	cfg, err := config.LoadAPIConfig()
	if err != nil {
		slog.Error("failed to load api config", slog.Any("error", err))
		os.Exit(1)
	}

	logger := internalhttp.NewLogger("api", "", cfg.LogLevel)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if err := app.RunAPI(ctx, cfg, logger); err != nil {
		logger.Error("api server exited with error", slog.Any("error", err))
		os.Exit(1)
	}
}
