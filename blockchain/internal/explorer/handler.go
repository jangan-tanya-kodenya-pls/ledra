package explorer

import (
	"context"
	"errors"
	nethttp "net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"

	"golang-blockchain/internal/auth"
	"golang-blockchain/internal/blockchain"
	internalhttp "golang-blockchain/internal/http"
	"golang-blockchain/internal/nodeclient"
)

// NodeClient abstracts explorer and audit queries across blockchain nodes.
type NodeClient interface {
	NodeURLs() []string
	GetHead(ctx context.Context, peerURL string) (blockchain.HeadInfo, error)
	GetAnyHead(ctx context.Context) (blockchain.HeadInfo, error)
	GetValidators(ctx context.Context) (nodeclient.ValidatorsResponse, error)
	GetRangeBlocks(ctx context.Context, from uint64, limit int) ([]blockchain.Block, error)
	GetBlock(ctx context.Context, height uint64) (blockchain.Block, error)
	GetTx(ctx context.Context, hash string) (nodeclient.TxStatusResponse, error)
	VerifyChain(ctx context.Context, nodeURL string) (blockchain.VerifyResult, error)
	GetProjectTxs(ctx context.Context, id string) ([]blockchain.TxLocation, error)
	GetRejections(ctx context.Context, projectID string) ([]blockchain.TxLocation, error)
}

// NodeStatus represents a node's live status returned by GET /api/v1/explorer/nodes.
type NodeStatus struct {
	NodeID       string `json:"node_id"`
	Online       bool   `json:"online"`
	Height       uint64 `json:"height"`
	HeadHash     string `json:"head_hash"`
	Leader       bool   `json:"leader"`
	ForkDetected bool   `json:"fork_detected"`
}

// Handler serves explorer and auditor API endpoints (Section 12.2).
type Handler struct {
	nodes NodeClient
}

// NewHandler creates an explorer Handler.
func NewHandler(nodes NodeClient) *Handler {
	return &Handler{nodes: nodes}
}

// HandleListBlocks handles GET /api/v1/explorer/blocks (public, masks unauthenticated).
func (h *Handler) HandleListBlocks(c *gin.Context) {
	limit, offset := parsePagination(c)

	head, err := h.nodes.GetAnyHead(c.Request.Context())
	if err != nil {
		internalhttp.WriteDomainError(c, err)
		return
	}

	totalBlocks := head.Height + 1
	if uint64(offset) >= totalBlocks {
		internalhttp.WriteData(c, nethttp.StatusOK, gin.H{
			"items":  []blockchain.Block{},
			"total":  totalBlocks,
			"limit":  limit,
			"offset": offset,
		})
		return
	}

	highest := head.Height - uint64(offset)
	var from uint64
	count := uint64(limit)
	if highest+1 > count {
		from = highest + 1 - count
	}
	fetchLimit := int(highest - from + 1)

	blocks, err := h.nodes.GetRangeBlocks(c.Request.Context(), from, fetchLimit)
	if err != nil {
		internalhttp.WriteDomainError(c, err)
		return
	}

	// Return newest blocks first.
	slices.Reverse(blocks)
	mask := !auth.IsAuthenticated(c)
	if mask {
		for i := range blocks {
			blocks[i] = maskBlock(blocks[i])
		}
	}

	internalhttp.WriteData(c, nethttp.StatusOK, gin.H{
		"items":  blocks,
		"total":  totalBlocks,
		"limit":  limit,
		"offset": offset,
	})
}

// HandleGetBlock handles GET /api/v1/explorer/blocks/:height (public, masks unauthenticated).
func (h *Handler) HandleGetBlock(c *gin.Context) {
	height, err := strconv.ParseUint(c.Param("height"), 10, 64)
	if err != nil {
		internalhttp.WriteError(c, nethttp.StatusBadRequest, internalhttp.ErrValidation, "invalid block height", nil)
		return
	}

	blk, err := h.nodes.GetBlock(c.Request.Context(), height)
	if err != nil {
		if errors.Is(err, nodeclient.ErrNotFound) {
			internalhttp.WriteError(c, nethttp.StatusNotFound, internalhttp.ErrNotFound, "block not found", nil)
			return
		}
		internalhttp.WriteDomainError(c, err)
		return
	}

	if !auth.IsAuthenticated(c) {
		blk = maskBlock(blk)
	}
	internalhttp.WriteData(c, nethttp.StatusOK, blk)
}

// HandleGetTx handles GET /api/v1/explorer/tx/:hash (public, masks unauthenticated).
func (h *Handler) HandleGetTx(c *gin.Context) {
	res, err := h.nodes.GetTx(c.Request.Context(), c.Param("hash"))
	if err != nil {
		if errors.Is(err, nodeclient.ErrNotFound) {
			internalhttp.WriteError(c, nethttp.StatusNotFound, internalhttp.ErrNotFound, "transaction not found", nil)
			return
		}
		internalhttp.WriteDomainError(c, err)
		return
	}

	if !auth.IsAuthenticated(c) {
		res.Tx = maskTransaction(res.Tx)
	}
	internalhttp.WriteData(c, nethttp.StatusOK, res)
}

// HandleVerify handles GET /api/v1/explorer/verify?node=node1 (public).
func (h *Handler) HandleVerify(c *gin.Context) {
	targetNode := strings.TrimSpace(c.Query("node"))
	targetURL, resolvedID, ok := h.resolveNodeURL(c.Request.Context(), targetNode)
	if !ok {
		internalhttp.WriteError(c, nethttp.StatusNotFound, internalhttp.ErrNotFound, "node not found", nil)
		return
	}

	res, err := h.nodes.VerifyChain(c.Request.Context(), targetURL)
	if err != nil {
		internalhttp.WriteDomainError(c, err)
		return
	}

	internalhttp.WriteData(c, nethttp.StatusOK, gin.H{
		"node":                 resolvedID,
		"valid":                res.Valid,
		"height":               res.Height,
		"first_invalid_height": res.FirstInvalidHeight,
		"error":                res.Error,
	})
}

// HandleNodes handles GET /api/v1/explorer/nodes (public).
func (h *Handler) HandleNodes(c *gin.Context) {
	urls := h.nodes.NodeURLs()
	statuses := make([]NodeStatus, len(urls))

	var wg sync.WaitGroup
	for i, rawURL := range urls {
		wg.Add(1)
		go func(idx int, nodeURL string) {
			defer wg.Done()
			head, err := h.nodes.GetHead(c.Request.Context(), nodeURL)
			if err != nil {
				statuses[idx] = NodeStatus{
					NodeID: inferNodeID(nodeURL, idx),
					Online: false,
				}
				return
			}
			statuses[idx] = NodeStatus{
				NodeID:       head.NodeID,
				Online:       true,
				Height:       head.Height,
				HeadHash:     head.Hash,
				Leader:       head.NodeID == head.LeaderID,
				ForkDetected: head.ForkDetected,
			}
		}(i, rawURL)
	}
	wg.Wait()

	internalhttp.WriteData(c, nethttp.StatusOK, statuses)
}

// HandleValidators handles GET /api/v1/explorer/validators (public): validator set, quorum,
// pending applications and approval votes, read from the chain through any reachable node.
func (h *Handler) HandleValidators(c *gin.Context) {
	res, err := h.nodes.GetValidators(c.Request.Context())
	if err != nil {
		internalhttp.WriteDomainError(c, err)
		return
	}
	internalhttp.WriteData(c, nethttp.StatusOK, res)
}

// HandleAuditProjectTrail handles GET /api/v1/audit/projects/:id/trail (ADMIN, AUDITOR; unmasked).
func (h *Handler) HandleAuditProjectTrail(c *gin.Context) {
	txs, err := h.nodes.GetProjectTxs(c.Request.Context(), c.Param("id"))
	if err != nil {
		internalhttp.WriteDomainError(c, err)
		return
	}
	internalhttp.WriteData(c, nethttp.StatusOK, txs)
}

// HandleAuditRejections handles GET /api/v1/audit/rejections?project_id= (ADMIN, AUDITOR; unmasked).
func (h *Handler) HandleAuditRejections(c *gin.Context) {
	rejs, err := h.nodes.GetRejections(c.Request.Context(), strings.TrimSpace(c.Query("project_id")))
	if err != nil {
		internalhttp.WriteDomainError(c, err)
		return
	}
	internalhttp.WriteData(c, nethttp.StatusOK, rejs)
}

func (h *Handler) resolveNodeURL(ctx context.Context, nodeName string) (string, string, bool) {
	urls := h.nodes.NodeURLs()
	if len(urls) == 0 {
		return "", "", false
	}
	if nodeName == "" {
		return urls[0], inferNodeID(urls[0], 0), true
	}

	// Fast match by hostname (e.g., http://node2:9000 -> "node2").
	for idx, rawURL := range urls {
		if strings.EqualFold(inferNodeID(rawURL, idx), nodeName) {
			return rawURL, nodeName, true
		}
	}

	// Fallback: ask nodes for their reported NodeID.
	for _, rawURL := range urls {
		if head, err := h.nodes.GetHead(ctx, rawURL); err == nil && head.NodeID == nodeName {
			return rawURL, head.NodeID, true
		}
	}
	return "", "", false
}

func inferNodeID(rawURL string, idx int) string {
	parsed, err := url.Parse(rawURL)
	if err == nil && parsed.Hostname() != "" {
		return parsed.Hostname()
	}
	return "node" + strconv.Itoa(idx+1)
}

func maskBlock(b blockchain.Block) blockchain.Block {
	cp := b
	cp.Transactions = make([]blockchain.Transaction, len(b.Transactions))
	for i, tx := range b.Transactions {
		cp.Transactions[i] = maskTransaction(tx)
	}
	return cp
}

func maskTransaction(tx blockchain.Transaction) blockchain.Transaction {
	cp := tx
	cp.Payload = internalhttp.MaskJSONAccountNumbers(tx.Payload)
	return cp
}

func parsePagination(c *gin.Context) (limit, offset int) {
	limit = 20
	if raw := c.Query("limit"); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil && v > 0 {
			limit = v
		}
	}
	if limit > 100 {
		limit = 100
	}
	if raw := c.Query("offset"); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil && v >= 0 {
			offset = v
		}
	}
	return limit, offset
}
