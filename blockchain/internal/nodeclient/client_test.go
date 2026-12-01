package nodeclient_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"golang-blockchain/internal/blockchain"
	internalhttp "golang-blockchain/internal/http"
	"golang-blockchain/internal/nodeclient"
)

type fnTransport func(*http.Request) (*http.Response, error)

func (f fnTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestClientFallbackAndAuth(t *testing.T) {
	t.Parallel()

	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/healthz", func(c *gin.Context) {
		internalhttp.WriteData(c, http.StatusOK, gin.H{"status": "ok"})
	})
	internal := r.Group("/internal", internalhttp.NodeKeyMiddleware("good-key"))
	internal.GET("/chain/head", func(c *gin.Context) {
		internalhttp.WriteData(c, http.StatusOK, blockchain.HeadInfo{
			NodeID:   "node2",
			LeaderID: "node1",
			Height:   5,
			Hash:     blockchain.HashBytes([]byte("head5")),
		})
	})

	transport := fnTransport(func(req *http.Request) (*http.Response, error) {
		if req.URL.Host == "node1" {
			return nil, assert.AnError
		}
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec.Result(), nil
	})

	client := nodeclient.NewWithHTTPClient(
		[]string{"http://node1", "http://node2"},
		"good-key",
		&http.Client{Transport: transport},
	)

	ctx := context.Background()
	require.NoError(t, client.PingAny(ctx))

	head, err := client.GetAnyHead(ctx)
	require.NoError(t, err)
	assert.Equal(t, "node2", head.NodeID)
	assert.Equal(t, uint64(5), head.Height)

	// Wrong API key returns ERR_UNAUTHORIZED.
	badClient := nodeclient.NewWithHTTPClient(
		[]string{"http://node2"},
		"wrong-key",
		&http.Client{Transport: transport},
	)
	_, err = badClient.GetAnyHead(ctx)
	require.Error(t, err)
	var coded *blockchain.CodedError
	require.ErrorAs(t, err, &coded)
	assert.Equal(t, internalhttp.ErrUnauthorized, coded.ErrorCode())
}
