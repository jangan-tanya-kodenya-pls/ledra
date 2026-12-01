package disbursement

import (
	"context"
	"encoding/json"
	"errors"
	nethttp "net/http"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"

	"golang-blockchain/internal/auth"
	"golang-blockchain/internal/blockchain"
	internalhttp "golang-blockchain/internal/http"
	"golang-blockchain/internal/nodeclient"
	"golang-blockchain/internal/project"
	"golang-blockchain/internal/smartcontract"
	"golang-blockchain/internal/storage/postgres"
)

// IdempotencyStore abstracts off-chain idempotency_keys persistence.
type IdempotencyStore interface {
	GetIdempotencyKey(ctx context.Context, actor, key string) (postgres.IdempotencyRecord, bool, error)
	InsertIdempotencyKey(ctx context.Context, rec postgres.IdempotencyRecord) (postgres.IdempotencyRecord, bool, error)
}

// NodeClient abstracts node operations required by disbursement and payment handlers.
type NodeClient interface {
	SimulateTx(ctx context.Context, tx blockchain.Transaction) (blockchain.Receipt, error)
	ListPayments(ctx context.Context, statusFilter, projectID string) ([]*smartcontract.Payment, error)
	GetPayment(ctx context.Context, id string) (*smartcontract.Payment, error)
	GetProject(ctx context.Context, id string) (*smartcontract.Project, error)
	GetTx(ctx context.Context, hash string) (nodeclient.TxStatusResponse, error)
}

// TxService extends project.TxSubmitter with WaitForTx for idempotent replays.
type TxService interface {
	project.TxSubmitter
	WaitForTx(ctx context.Context, txHash string) (project.SubmitOutcome, error)
	BuildUnsignedTx(txType, actor, actorRole string, payload any) (blockchain.Transaction, error)
}

// Handler serves disbursement submission, dry-run simulation, and payment queries.
type Handler struct {
	idem  IdempotencyStore
	nodes NodeClient
	txs   TxService

	keyMu    sync.Mutex
	keyLocks map[string]*sync.Mutex
}

// NewHandler constructs a disbursement Handler.
func NewHandler(idem IdempotencyStore, nodes NodeClient, txs TxService) *Handler {
	return &Handler{
		idem:     idem,
		nodes:    nodes,
		txs:      txs,
		keyLocks: map[string]*sync.Mutex{},
	}
}

type disbursementRequest struct {
	MilestoneID    string                    `json:"milestone_id"`
	Amount         int64                     `json:"amount"`
	InvoiceNumber  string                    `json:"invoice_number"`
	Beneficiary    smartcontract.Beneficiary `json:"beneficiary"`
	DocumentHashes []string                  `json:"document_hashes"`
}

// HandleSubmit handles POST /api/v1/projects/:id/disbursements (ADMIN, requires Idempotency-Key).
func (h *Handler) HandleSubmit(c *gin.Context) {
	idemKey := strings.TrimSpace(c.GetHeader("Idempotency-Key"))
	if idemKey == "" {
		internalhttp.WriteError(c, nethttp.StatusBadRequest, internalhttp.ErrValidation, "Idempotency-Key header is required", nil)
		return
	}

	var req disbursementRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		internalhttp.WriteError(c, nethttp.StatusBadRequest, internalhttp.ErrValidation, "invalid disbursement JSON", nil)
		return
	}
	if req.DocumentHashes == nil {
		req.DocumentHashes = []string{}
	}

	projectID := c.Param("id")
	payload := smartcontract.DisbursementRequestedPayload{
		ProjectID:      projectID,
		MilestoneID:    req.MilestoneID,
		Amount:         req.Amount,
		InvoiceNumber:  req.InvoiceNumber,
		Beneficiary:    req.Beneficiary,
		DocumentHashes: req.DocumentHashes,
	}
	canonicalPayload, err := json.Marshal(payload)
	if err != nil {
		internalhttp.WriteError(c, nethttp.StatusBadRequest, internalhttp.ErrValidation, "failed to encode payload", nil)
		return
	}
	requestHash := blockchain.HashBytes(canonicalPayload)

	claims := auth.ClaimsFromGin(c)
	wait := strings.EqualFold(strings.TrimSpace(c.Query("wait")), "true")

	lock := h.lockForKey(claims.Username, idemKey)
	lock.Lock()
	defer lock.Unlock()

	existing, found, err := h.idem.GetIdempotencyKey(c.Request.Context(), claims.Username, idemKey)
	if err != nil {
		internalhttp.WriteError(c, nethttp.StatusInternalServerError, internalhttp.ErrInternal, "failed to check idempotency key", nil)
		return
	}

	if found {
		if existing.RequestHash != requestHash {
			internalhttp.WriteError(c, nethttp.StatusConflict, internalhttp.ErrIdempotencyConflict, "Idempotency-Key already used with a different request payload", nil)
			return
		}
		h.writeDisbursementReplay(c, existing.TxHash, wait)
		return
	}

	outcome, err := h.txs.SubmitAndMaybeWait(
		c.Request.Context(),
		blockchain.TxDisbursementRequested,
		claims.Username,
		claims.Role,
		payload,
		wait,
	)
	if err != nil {
		internalhttp.WriteDomainError(c, err)
		return
	}

	stored, created, err := h.idem.InsertIdempotencyKey(c.Request.Context(), postgres.IdempotencyRecord{
		Actor:       claims.Username,
		Key:         idemKey,
		RequestHash: requestHash,
		TxHash:      outcome.TxHash,
	})
	if err != nil {
		internalhttp.WriteError(c, nethttp.StatusInternalServerError, internalhttp.ErrInternal, "failed to persist idempotency key", nil)
		return
	}
	if !created {
		if stored.RequestHash != requestHash {
			internalhttp.WriteError(c, nethttp.StatusConflict, internalhttp.ErrIdempotencyConflict, "Idempotency-Key already used with a different request payload", nil)
			return
		}
		h.writeDisbursementReplay(c, stored.TxHash, wait)
		return
	}

	writeDisbursementOutcome(c, outcome)
}

// HandleSimulate handles POST /api/v1/projects/:id/disbursements/simulate (ADMIN).
func (h *Handler) HandleSimulate(c *gin.Context) {
	var req disbursementRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		internalhttp.WriteError(c, nethttp.StatusBadRequest, internalhttp.ErrValidation, "invalid disbursement JSON", nil)
		return
	}
	if req.DocumentHashes == nil {
		req.DocumentHashes = []string{}
	}

	payload := smartcontract.DisbursementRequestedPayload{
		ProjectID:      c.Param("id"),
		MilestoneID:    req.MilestoneID,
		Amount:         req.Amount,
		InvoiceNumber:  req.InvoiceNumber,
		Beneficiary:    req.Beneficiary,
		DocumentHashes: req.DocumentHashes,
	}

	claims := auth.ClaimsFromGin(c)
	tx, err := h.txs.BuildUnsignedTx(blockchain.TxDisbursementRequested, claims.Username, claims.Role, payload)
	if err != nil {
		internalhttp.WriteDomainError(c, err)
		return
	}

	receipt, err := h.nodes.SimulateTx(c.Request.Context(), tx)
	if err != nil {
		internalhttp.WriteDomainError(c, err)
		return
	}
	if receipt.Codes == nil {
		receipt.Codes = []string{}
	}

	internalhttp.WriteData(c, nethttp.StatusOK, gin.H{
		"would_accept": receipt.Status == blockchain.ReceiptAccepted,
		"reasons":      receipt.Codes,
	})
}

// HandleListProjectPayments handles GET /api/v1/projects/:id/payments (public, masks unauthenticated).
func (h *Handler) HandleListProjectPayments(c *gin.Context) {
	projectID := c.Param("id")
	if _, err := h.nodes.GetProject(c.Request.Context(), projectID); err != nil {
		if errors.Is(err, nodeclient.ErrNotFound) {
			internalhttp.WriteError(c, nethttp.StatusNotFound, internalhttp.ErrNotFound, "project not found", nil)
			return
		}
		internalhttp.WriteDomainError(c, err)
		return
	}

	payments, err := h.nodes.ListPayments(c.Request.Context(), c.Query("status"), projectID)
	if err != nil {
		internalhttp.WriteDomainError(c, err)
		return
	}

	mask := !auth.IsAuthenticated(c)
	out := make([]*smartcontract.Payment, 0, len(payments))
	for _, p := range payments {
		out = append(out, maskPayment(p, mask))
	}
	internalhttp.WriteData(c, nethttp.StatusOK, out)
}

// HandleGetPayment handles GET /api/v1/payments/:payment_id (public, masks unauthenticated).
func (h *Handler) HandleGetPayment(c *gin.Context) {
	paymentID := c.Param("payment_id")
	pay, err := h.nodes.GetPayment(c.Request.Context(), paymentID)
	if err == nil {
		internalhttp.WriteData(c, nethttp.StatusOK, maskPayment(pay, !auth.IsAuthenticated(c)))
		return
	}
	if !errors.Is(err, nodeclient.ErrNotFound) {
		internalhttp.WriteDomainError(c, err)
		return
	}

	// If not in committed payments, check if the disbursement tx is PENDING or REJECTED.
	txInfo, txErr := h.nodes.GetTx(c.Request.Context(), paymentID)
	if txErr != nil {
		if errors.Is(txErr, nodeclient.ErrNotFound) {
			internalhttp.WriteError(c, nethttp.StatusNotFound, internalhttp.ErrNotFound, "payment not found", nil)
			return
		}
		internalhttp.WriteDomainError(c, txErr)
		return
	}

	if txInfo.Status == "PENDING" {
		internalhttp.WriteData(c, nethttp.StatusOK, gin.H{
			"payment_id": paymentID,
			"tx_hash":    paymentID,
			"status":     "SUBMITTED",
		})
		return
	}
	if txInfo.Receipt != nil && txInfo.Receipt.Status == blockchain.ReceiptRejected {
		internalhttp.WriteData(c, nethttp.StatusOK, gin.H{
			"payment_id":   paymentID,
			"tx_hash":      paymentID,
			"status":       "REJECTED",
			"block_height": txInfo.BlockHeight,
			"reasons":      txInfo.Receipt.Codes,
		})
		return
	}

	internalhttp.WriteError(c, nethttp.StatusNotFound, internalhttp.ErrNotFound, "payment not found", nil)
}

func (h *Handler) writeDisbursementReplay(c *gin.Context, txHash string, wait bool) {
	if !wait {
		internalhttp.WriteData(c, nethttp.StatusAccepted, gin.H{
			"payment_id": txHash,
			"tx_hash":    txHash,
			"status":     "SUBMITTED",
		})
		return
	}

	outcome, err := h.txs.WaitForTx(c.Request.Context(), txHash)
	if err != nil {
		internalhttp.WriteDomainError(c, err)
		return
	}
	writeDisbursementOutcome(c, outcome)
}

func writeDisbursementOutcome(c *gin.Context, outcome project.SubmitOutcome) {
	if !outcome.Committed || outcome.Receipt == nil {
		internalhttp.WriteData(c, nethttp.StatusAccepted, gin.H{
			"payment_id": outcome.TxHash,
			"tx_hash":    outcome.TxHash,
			"status":     "SUBMITTED",
		})
		return
	}

	if outcome.Receipt.Status == blockchain.ReceiptRejected {
		internalhttp.WriteData(c, nethttp.StatusOK, gin.H{
			"payment_id":   outcome.TxHash,
			"tx_hash":      outcome.TxHash,
			"status":       "REJECTED",
			"block_height": outcome.BlockHeight,
			"reasons":      outcome.Receipt.Codes,
		})
		return
	}

	internalhttp.WriteData(c, nethttp.StatusOK, gin.H{
		"payment_id":     outcome.TxHash,
		"tx_hash":        outcome.TxHash,
		"status":         smartcontract.PaymentStatusAuthorized,
		"receipt_status": outcome.Receipt.Status,
		"event":          outcome.Receipt.Event,
		"block_height":   outcome.BlockHeight,
		"reasons":        outcome.Receipt.Codes,
	})
}

func maskPayment(p *smartcontract.Payment, mask bool) *smartcontract.Payment {
	cp := *p
	if mask {
		cp.Beneficiary.AccountNumber = internalhttp.MaskAccountNumber(cp.Beneficiary.AccountNumber)
	}
	if cp.History == nil {
		cp.History = []smartcontract.StatusChange{}
	}
	return &cp
}

func (h *Handler) lockForKey(actor, key string) *sync.Mutex {
	composite := actor + "\x00" + key
	h.keyMu.Lock()
	defer h.keyMu.Unlock()
	m, ok := h.keyLocks[composite]
	if !ok {
		m = &sync.Mutex{}
		h.keyLocks[composite] = m
	}
	return m
}
