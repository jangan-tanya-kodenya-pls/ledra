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

func TestGetValidatorsDecodesSetAndFallsBack(t *testing.T) {
	t.Parallel()

	gin.SetMode(gin.TestMode)
	r := gin.New()
	// Same shape as the node's handleGetValidators response.
	r.GET("/p2p/validators", internalhttp.NodeKeyMiddleware("k"), func(c *gin.Context) {
		internalhttp.WriteData(c, http.StatusOK, gin.H{
			"quorum":       2,
			"validators":   []gin.H{{"id": "node1"}, {"id": "lembaga-x", "url": "http://x:9000"}},
			"applications": []gin.H{{"id": "lembaga-y"}},
			"votes":        gin.H{"ADD:lembaga-y": []string{"node1"}},
			"slot_leader":  "lembaga-x",
		})
	})
	transport := fnTransport(func(req *http.Request) (*http.Response, error) {
		if req.URL.Host == "down" {
			return nil, assert.AnError
		}
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec.Result(), nil
	})
	client := nodeclient.NewWithHTTPClient([]string{"http://down", "http://up"}, "k", &http.Client{Transport: transport})

	got, err := client.GetValidators(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 2, got.Quorum)
	require.Len(t, got.Validators, 2)
	assert.Equal(t, "http://x:9000", got.Validators[1].URL)
	require.Len(t, got.Applications, 1)
	assert.Equal(t, []string{"node1"}, got.Votes["ADD:lembaga-y"])
	assert.Equal(t, "lembaga-x", got.SlotLeader)
}
