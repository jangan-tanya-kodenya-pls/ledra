package http

import (
	"context"
	"crypto/subtle"
	"log/slog"
	nethttp "net/http"
	"runtime/debug"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type ctxKey string

const (
	requestIDCtxKey ctxKey = "request_id"
	requestIDGinKey        = "request_id"
	headerRequestID        = "X-Request-ID"
	headerNodeKey          = "X-Node-Key"
)

// RequestIDFromContext retrieves the request ID stored in ctx.
func RequestIDFromContext(ctx context.Context) string {
	v, _ := ctx.Value(requestIDCtxKey).(string)
	return v
}

// RequestIDFromGin retrieves the request ID from Gin context.
func RequestIDFromGin(c *gin.Context) string {
	if v, ok := c.Get(requestIDGinKey); ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return RequestIDFromContext(c.Request.Context())
}

// RequestIDMiddleware attaches a unique request ID to each request and response.
func RequestIDMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		reqID := strings.TrimSpace(c.GetHeader(headerRequestID))
		if reqID == "" || len(reqID) > 128 {
			id, err := uuid.NewV7()
			if err != nil {
				id = uuid.New()
			}
			reqID = id.String()
		}

		c.Set(requestIDGinKey, reqID)
		ctx := context.WithValue(c.Request.Context(), requestIDCtxKey, reqID)
		c.Request = c.Request.WithContext(ctx)
		c.Writer.Header().Set(headerRequestID, reqID)

		c.Next()
	}
}

// AccessLogMiddleware emits structured HTTP request logs without sensitive headers or bodies.
func AccessLogMiddleware(logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()

		path := c.FullPath()
		if path == "" {
			path = c.Request.URL.Path
		}

		logger.Info(
			"http request",
			slog.String("request_id", RequestIDFromGin(c)),
			slog.String("method", c.Request.Method),
			slog.String("path", path),
			slog.Int("status", c.Writer.Status()),
			slog.Int64("duration_ms", time.Since(start).Milliseconds()),
		)
	}
}

// RecoveryMiddleware catches panics and returns a standard 500 JSON envelope.
func RecoveryMiddleware(logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if rec := recover(); rec != nil {
				logger.Error(
					"panic recovered",
					slog.String("request_id", RequestIDFromGin(c)),
					slog.Any("panic", rec),
					slog.String("stack", string(debug.Stack())),
				)
				WriteError(c, nethttp.StatusInternalServerError, ErrInternal, "internal server error", nil)
			}
		}()

		c.Next()
	}
}

// NodeKeyMiddleware enforces the internal X-Node-Key header using constant-time comparison.
func NodeKeyMiddleware(expectedKey string) gin.HandlerFunc {
	expected := []byte(expectedKey)
	return func(c *gin.Context) {
		provided := []byte(c.GetHeader(headerNodeKey))
		if len(expected) == 0 || subtle.ConstantTimeCompare(provided, expected) != 1 {
			WriteError(c, nethttp.StatusUnauthorized, ErrUnauthorized, "invalid node api key", nil)
			return
		}
		c.Next()
	}
}
