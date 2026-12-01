package http

import (
	"io"
	"log/slog"
	"os"
	"strings"
)

// NewLogger creates a JSON structured logger with standard service metadata.
func NewLogger(service, nodeID, levelStr string) *slog.Logger {
	return NewLoggerWithWriter(os.Stdout, service, nodeID, levelStr)
}

// NewLoggerWithWriter creates a JSON structured logger writing to w.
func NewLoggerWithWriter(w io.Writer, service, nodeID, levelStr string) *slog.Logger {
	level := parseLogLevel(levelStr)
	handler := slog.NewJSONHandler(w, &slog.HandlerOptions{
		Level: level,
	})
	logger := slog.New(handler).With(slog.String("service", service))
	if nodeID != "" {
		logger = logger.With(slog.String("node_id", nodeID))
	}
	return logger
}

func parseLogLevel(levelStr string) slog.Level {
	switch strings.ToLower(strings.TrimSpace(levelStr)) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}
