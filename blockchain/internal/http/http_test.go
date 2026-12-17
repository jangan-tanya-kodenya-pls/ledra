package http_test

import (
	"bytes"
	"encoding/json"
	nethttp "net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	internalhttp "golang-blockchain/internal/http"
)

func TestHealthzAndRequestID(t *testing.T) {
	var logBuf bytes.Buffer
	logger := internalhttp.NewLoggerWithWriter(&logBuf, "test-svc", "node1", "info")
	engine := internalhttp.NewEngine(logger)

	req := httptest.NewRequest(nethttp.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	require.Equal(t, nethttp.StatusOK, rec.Code)
	assert.NotEmpty(t, rec.Header().Get("X-Request-ID"))

	var env internalhttp.Envelope
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &env))
	assert.Nil(t, env.Error)
	data, ok := env.Data.(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "ok", data["status"])
	assert.Contains(t, logBuf.String(), `"service":"test-svc"`)
	assert.Contains(t, logBuf.String(), `"node_id":"node1"`)
}

func TestRecoveryMiddleware(t *testing.T) {
	var logBuf bytes.Buffer
	logger := internalhttp.NewLoggerWithWriter(&logBuf, "test-svc", "", "info")
	engine := internalhttp.NewEngine(logger)
	engine.GET("/boom", func(_ *gin.Context) {
		panic("boom")
	})

	req := httptest.NewRequest(nethttp.MethodGet, "/boom", nil)
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	require.Equal(t, nethttp.StatusInternalServerError, rec.Code)

	var env internalhttp.Envelope
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &env))
	require.NotNil(t, env.Error)
	assert.Equal(t, internalhttp.ErrInternal, env.Error.Code)
	assert.Nil(t, env.Data)
}

func TestStatusFromCode(t *testing.T) {
	tests := []struct {
		code   string
		status int
	}{
		{internalhttp.ErrValidation, nethttp.StatusBadRequest},
		{internalhttp.ErrChainIDMismatch, nethttp.StatusBadRequest},
		{internalhttp.ErrUnauthorized, nethttp.StatusUnauthorized},
		{internalhttp.ErrForbidden, nethttp.StatusForbidden},
		{internalhttp.ErrNotFound, nethttp.StatusNotFound},
		{internalhttp.ErrIdempotencyConflict, nethttp.StatusConflict},
		{internalhttp.ErrDuplicateTx, nethttp.StatusConflict},
		{internalhttp.ErrFileTooLarge, nethttp.StatusRequestEntityTooLarge},
		{internalhttp.ErrUnsupportedMedia, nethttp.StatusUnsupportedMediaType},
		{internalhttp.ErrRateLimited, nethttp.StatusTooManyRequests},
		{internalhttp.ErrLeaderUnavailable, nethttp.StatusServiceUnavailable},
		{internalhttp.ErrMempoolFull, nethttp.StatusServiceUnavailable},
		{"UNKNOWN_CODE", nethttp.StatusInternalServerError},
	}

	for _, tc := range tests {
		t.Run(tc.code, func(t *testing.T) {
			assert.Equal(t, tc.status, internalhttp.StatusFromCode(tc.code))
		})
	}
}

func TestNodeKeyMiddleware(t *testing.T) {
	var logBuf bytes.Buffer
	logger := internalhttp.NewLoggerWithWriter(&logBuf, "node", "node1", "info")
	engine := internalhttp.NewEngine(logger)
	internal := engine.Group("/internal", internalhttp.NodeKeyMiddleware("secret-key"))
	internal.GET("/ping", func(c *gin.Context) {
		internalhttp.WriteData(c, nethttp.StatusOK, gin.H{"pong": true})
	})

	req := httptest.NewRequest(nethttp.MethodGet, "/internal/ping", nil)
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)
	assert.Equal(t, nethttp.StatusUnauthorized, rec.Code)

	reqOK := httptest.NewRequest(nethttp.MethodGet, "/internal/ping", nil)
	reqOK.Header.Set("X-Node-Key", "secret-key")
	recOK := httptest.NewRecorder()
	engine.ServeHTTP(recOK, reqOK)
	assert.Equal(t, nethttp.StatusOK, recOK.Code)
}

func TestCORSMiddleware(t *testing.T) {
	var logBuf bytes.Buffer
	logger := internalhttp.NewLoggerWithWriter(&logBuf, "api", "", "info")
	engine := internalhttp.NewEngine(logger, internalhttp.CORSMiddleware([]string{"http://localhost:3000/"}))
	engine.GET("/api/v1/projects", func(c *gin.Context) {
		internalhttp.WriteData(c, nethttp.StatusOK, gin.H{"ok": true})
	})

	// Allowed origin on GET
	reqGet := httptest.NewRequest(nethttp.MethodGet, "/healthz", nil)
	reqGet.Header.Set("Origin", "http://localhost:3000")
	recGet := httptest.NewRecorder()
	engine.ServeHTTP(recGet, reqGet)
	require.Equal(t, nethttp.StatusOK, recGet.Code)
	assert.Equal(t, "http://localhost:3000", recGet.Header().Get("Access-Control-Allow-Origin"))
	assert.Equal(t, "Content-Disposition, X-Request-ID", recGet.Header().Get("Access-Control-Expose-Headers"))
	assert.Contains(t, recGet.Header().Values("Vary"), "Origin")

	// Allowed origin preflight OPTIONS (unmatched route in Gin)
	reqOpt := httptest.NewRequest(nethttp.MethodOptions, "/api/v1/projects", nil)
	reqOpt.Header.Set("Origin", "http://localhost:3000")
	reqOpt.Header.Set("Access-Control-Request-Method", "POST")
	reqOpt.Header.Set("Access-Control-Request-Headers", "Authorization, Idempotency-Key")
	recOpt := httptest.NewRecorder()
	engine.ServeHTTP(recOpt, reqOpt)
	require.Equal(t, nethttp.StatusNoContent, recOpt.Code)
	assert.Equal(t, "http://localhost:3000", recOpt.Header().Get("Access-Control-Allow-Origin"))
	assert.Contains(t, recOpt.Header().Get("Access-Control-Allow-Headers"), "Authorization")
	assert.Contains(t, recOpt.Header().Get("Access-Control-Allow-Headers"), "Idempotency-Key")
	assert.Contains(t, recOpt.Header().Get("Access-Control-Allow-Methods"), "POST")
	assert.Equal(t, "600", recOpt.Header().Get("Access-Control-Max-Age"))

	// Disallowed origin on GET -> proceeds without ACAO header
	reqBadGet := httptest.NewRequest(nethttp.MethodGet, "/healthz", nil)
	reqBadGet.Header.Set("Origin", "http://evil.example")
	recBadGet := httptest.NewRecorder()
	engine.ServeHTTP(recBadGet, reqBadGet)
	require.Equal(t, nethttp.StatusOK, recBadGet.Code)
	assert.Empty(t, recBadGet.Header().Get("Access-Control-Allow-Origin"))

	// Disallowed origin preflight OPTIONS -> 403 without ACAO
	reqBadOpt := httptest.NewRequest(nethttp.MethodOptions, "/api/v1/projects", nil)
	reqBadOpt.Header.Set("Origin", "http://evil.example")
	recBadOpt := httptest.NewRecorder()
	engine.ServeHTTP(recBadOpt, reqBadOpt)
	require.Equal(t, nethttp.StatusForbidden, recBadOpt.Code)
	assert.Empty(t, recBadOpt.Header().Get("Access-Control-Allow-Origin"))
}
