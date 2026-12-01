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
