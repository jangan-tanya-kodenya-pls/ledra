package nodeclient_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"golang-blockchain/internal/blockchain"
	internalhttp "golang-blockchain/internal/http"
	"golang-blockchain/internal/nodeclient"
	"golang-blockchain/internal/smartcontract"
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

func TestClientGetTxAndGetProjectFallbackPastLaggingNode(t *testing.T) {
	t.Parallel()

	gin.SetMode(gin.TestMode)
	txHash := blockchain.HashBytes([]byte("tx-1"))

	lagging := gin.New()
	lagging.GET("/internal/tx/:hash", func(c *gin.Context) {
		if c.Param("hash") == txHash {
			internalhttp.WriteData(c, http.StatusOK, nodeclient.TxStatusResponse{
				Status: "PENDING",
				Tx:     blockchain.Transaction{Hash: txHash},
			})
			return
		}
		internalhttp.WriteError(c, http.StatusNotFound, internalhttp.ErrNotFound, "not found", nil)
	})
	lagging.GET("/internal/state/projects/:id", func(c *gin.Context) {
		internalhttp.WriteError(c, http.StatusNotFound, internalhttp.ErrNotFound, "project not found", nil)
	})

	fresher := gin.New()
	fresher.GET("/internal/tx/:hash", func(c *gin.Context) {
		if c.Param("hash") == txHash {
			internalhttp.WriteData(c, http.StatusOK, nodeclient.TxStatusResponse{
				Status:      "COMMITTED",
				BlockHeight: 4,
				Tx:          blockchain.Transaction{Hash: txHash},
				Receipt:     &blockchain.Receipt{TxHash: txHash, Status: blockchain.ReceiptAccepted, Codes: []string{}},
			})
			return
		}
		internalhttp.WriteError(c, http.StatusNotFound, internalhttp.ErrNotFound, "not found", nil)
	})
	fresher.GET("/internal/state/projects/:id", func(c *gin.Context) {
		if c.Param("id") == "prj-fresh" {
			internalhttp.WriteData(c, http.StatusOK, smartcontract.Project{ID: "prj-fresh", Code: "PRJ-FRESH"})
			return
		}
		internalhttp.WriteError(c, http.StatusNotFound, internalhttp.ErrNotFound, "project not found", nil)
	})

	transport := fnTransport(func(req *http.Request) (*http.Response, error) {
		rec := httptest.NewRecorder()
		switch req.URL.Host {
		case "lagging":
			lagging.ServeHTTP(rec, req)
		case "fresher":
			fresher.ServeHTTP(rec, req)
		default:
			return nil, assert.AnError
		}
		return rec.Result(), nil
	})

	ctx := context.Background()

	// 1. GetTx sees PENDING on lagging, checks fresher, and returns COMMITTED.
	client := nodeclient.NewWithHTTPClient([]string{"http://lagging", "http://fresher"}, "k", &http.Client{Transport: transport})
	txRes, err := client.GetTx(ctx, txHash)
	require.NoError(t, err)
	assert.Equal(t, "COMMITTED", txRes.Status)
	assert.Equal(t, uint64(4), txRes.BlockHeight)

	// 2. GetProject falls back past 404 on lagging and returns project from fresher.
	client2 := nodeclient.NewWithHTTPClient([]string{"http://lagging", "http://fresher"}, "k", &http.Client{Transport: transport})
	proj, err := client2.GetProject(ctx, "prj-fresh")
	require.NoError(t, err)
	assert.Equal(t, "PRJ-FRESH", proj.Code)

	// 3. All nodes returning 404 yields ErrNotFound.
	_, err = client2.GetProject(ctx, "missing")
	require.ErrorIs(t, err, nodeclient.ErrNotFound)

	// 4. If one node has PENDING and another has 404, GetTx returns PENDING rather than 404.
	notFoundNode := gin.New()
	notFoundNode.GET("/internal/tx/:hash", func(c *gin.Context) {
		internalhttp.WriteError(c, http.StatusNotFound, internalhttp.ErrNotFound, "not found", nil)
	})
	onlyPendingClient := nodeclient.NewWithHTTPClient([]string{"http://lagging", "http://missing"}, "k", &http.Client{
		Transport: fnTransport(func(req *http.Request) (*http.Response, error) {
			rec := httptest.NewRecorder()
			if req.URL.Host == "lagging" {
				lagging.ServeHTTP(rec, req)
			} else {
				notFoundNode.ServeHTTP(rec, req)
			}
			return rec.Result(), nil
		}),
	})
	pendingRes, err := onlyPendingClient.GetTx(ctx, txHash)
	require.NoError(t, err)
	assert.Equal(t, "PENDING", pendingRes.Status)
}

func TestClientGetAnyHeadSelectsHighestHeightAndPrefersIt(t *testing.T) {
	t.Parallel()

	gin.SetMode(gin.TestMode)
	var (
		mu          sync.Mutex
		rangeCalled []string
	)

	makeNode := func(nodeID string, height uint64, blocks []blockchain.Block) http.Handler {
		r := gin.New()
		r.GET("/internal/chain/head", func(c *gin.Context) {
			internalhttp.WriteData(c, http.StatusOK, blockchain.HeadInfo{
				NodeID: nodeID,
				Height: height,
				Hash:   blockchain.HashBytes([]byte(nodeID)),
			})
		})
		r.GET("/p2p/blocks", func(c *gin.Context) {
			mu.Lock()
			rangeCalled = append(rangeCalled, nodeID)
			mu.Unlock()
			internalhttp.WriteData(c, http.StatusOK, blocks)
		})
		return r
	}

	n1 := makeNode("node1", 0, []blockchain.Block{{Height: 0}})
	n2 := makeNode("node2", 3, []blockchain.Block{{Height: 1}, {Height: 2}, {Height: 3}})

	transport := fnTransport(func(req *http.Request) (*http.Response, error) {
		rec := httptest.NewRecorder()
		switch req.URL.Host {
		case "node1":
			n1.ServeHTTP(rec, req)
		case "node2":
			n2.ServeHTTP(rec, req)
		}
		return rec.Result(), nil
	})

	client := nodeclient.NewWithHTTPClient([]string{"http://node1", "http://node2"}, "k", &http.Client{Transport: transport})
	ctx := context.Background()

	head, err := client.GetAnyHead(ctx)
	require.NoError(t, err)
	assert.Equal(t, "node2", head.NodeID)
	assert.Equal(t, uint64(3), head.Height)

	blocks, err := client.GetRangeBlocks(ctx, 1, 10)
	require.NoError(t, err)
	assert.Len(t, blocks, 3)
	mu.Lock()
	assert.Equal(t, []string{"node2"}, rangeCalled)
	mu.Unlock()
}
