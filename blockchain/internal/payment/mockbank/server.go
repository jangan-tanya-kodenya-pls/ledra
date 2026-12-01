package mockbank

import (
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"log/slog"
	nethttp "net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"golang-blockchain/internal/blockchain"
	internalhttp "golang-blockchain/internal/http"
)

// Server implements the stateful in-memory mock bank sandbox HTTP server (Section 10.4).
type Server struct {
	apiKey       string
	pendingDelay time.Duration
	timeoutDelay time.Duration
	nowFn        func() time.Time
	logger       *slog.Logger

	mu            sync.Mutex
	counter       int
	transfers     map[string]*transferEntry // key: reference_id
	byIdempotency map[string]*transferEntry // key: Idempotency-Key
	attemptsByKey map[string]int            // key: Idempotency-Key
	attemptsByRef map[string]int            // key: reference_id
}

type transferEntry struct {
	ReferenceID   string    `json:"reference_id"`
	BankReference string    `json:"bank_reference"`
	Status        string    `json:"status"`
	Message       string    `json:"message"`
	Amount        int64     `json:"amount"`
	Currency      string    `json:"currency"`
	AccountNumber string    `json:"account_number"`
	BodyHash      string    `json:"-"`
	CreatedAt     time.Time `json:"created_at"`
	PendingAutoOK bool      `json:"-"`
}

type transferRequestBody struct {
	ReferenceID string `json:"reference_id"`
	Amount      int64  `json:"amount"`
	Currency    string `json:"currency"`
	Beneficiary struct {
		BankCode      string `json:"bank_code"`
		AccountNumber string `json:"account_number"`
		AccountName   string `json:"account_name"`
	} `json:"beneficiary"`
	Description string `json:"description"`
}

// DebugTransfer is the diagnostic shape returned by GET /v1/_debug/transfers.
type DebugTransfer struct {
	ReferenceID   string `json:"reference_id"`
	BankReference string `json:"bank_reference"`
	Status        string `json:"status"`
	Message       string `json:"message"`
	Amount        int64  `json:"amount"`
	Attempts      int    `json:"attempts"`
}

// NewServer creates a mock bank Server.
func NewServer(apiKey string, pendingDelay, timeoutDelay time.Duration, logger *slog.Logger) *Server {
	if logger == nil {
		logger = slog.Default()
	}
	return &Server{
		apiKey:        apiKey,
		pendingDelay:  pendingDelay,
		timeoutDelay:  timeoutDelay,
		nowFn:         time.Now,
		logger:        logger,
		transfers:     map[string]*transferEntry{},
		byIdempotency: map[string]*transferEntry{},
		attemptsByKey: map[string]int{},
		attemptsByRef: map[string]int{},
	}
}

// Router builds the Gin HTTP router exposing /healthz and /v1/* endpoints (Section 10.4).
func (s *Server) Router() *gin.Engine {
	r := internalhttp.NewEngine(s.logger)

	v1 := r.Group("/v1")
	{
		// Debug endpoints for E2E & demo verification.
		v1.GET("/_debug/transfers", s.handleDebugTransfers)
		v1.POST("/_debug/reset", s.handleDebugReset)

		authed := v1.Group("", s.bearerAuthMiddleware())
		authed.POST("/transfers", s.handleCreateTransfer)
		authed.GET("/transfers/:reference_id", s.handleGetTransfer)
	}

	return r
}

func (s *Server) bearerAuthMiddleware() gin.HandlerFunc {
	expected := []byte("Bearer " + s.apiKey)
	return func(c *gin.Context) {
		provided := []byte(c.GetHeader("Authorization"))
		if len(s.apiKey) == 0 || subtle.ConstantTimeCompare(provided, expected) != 1 {
			c.AbortWithStatusJSON(nethttp.StatusUnauthorized, gin.H{"error": "UNAUTHORIZED", "message": "invalid bank api key"})
			return
		}
		c.Next()
	}
}

func (s *Server) handleCreateTransfer(c *gin.Context) {
	idemKey := strings.TrimSpace(c.GetHeader("Idempotency-Key"))
	if idemKey == "" {
		c.JSON(nethttp.StatusBadRequest, gin.H{"error": "BAD_REQUEST", "message": "Idempotency-Key header is required"})
		return
	}

	var req transferRequestBody
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(nethttp.StatusBadRequest, gin.H{"error": "BAD_REQUEST", "message": "invalid transfer request JSON"})
		return
	}
	if strings.TrimSpace(req.ReferenceID) == "" || req.Amount <= 0 ||
		strings.TrimSpace(req.Beneficiary.BankCode) == "" ||
		strings.TrimSpace(req.Beneficiary.AccountNumber) == "" {
		c.JSON(nethttp.StatusBadRequest, gin.H{"error": "BAD_REQUEST", "message": "missing required transfer fields"})
		return
	}

	canonical, err := json.Marshal(req)
	if err != nil {
		c.JSON(nethttp.StatusBadRequest, gin.H{"error": "BAD_REQUEST", "message": "failed to encode request"})
		return
	}
	bodyHash := blockchain.HashBytes(canonical)
	acct := strings.TrimSpace(req.Beneficiary.AccountNumber)
	isTimeoutAccount := strings.HasSuffix(acct, "333")

	s.mu.Lock()
	s.attemptsByKey[idemKey]++
	s.attemptsByRef[req.ReferenceID]++
	attempt := s.attemptsByKey[idemKey]

	// Idempotency check if transfer already exists for this Idempotency-Key.
	if existing, ok := s.byIdempotency[idemKey]; ok {
		if existing.BodyHash != bodyHash {
			s.mu.Unlock()
			c.JSON(nethttp.StatusConflict, gin.H{"error": "IDEMPOTENCY_CONFLICT", "message": "idempotency key reused with different payload"})
			return
		}
		s.maybeUpgradePendingLocked(existing)
		resp := transferResponse(existing)
		delay := s.timeoutDelay
		s.mu.Unlock()

		if isTimeoutAccount {
			if !sleepForDelay(c, delay) {
				return
			}
		}
		c.JSON(nethttp.StatusOK, resp)
		return
	}

	// Suffix 444: first 2 POSTs return 503, 3rd POST records PAID.
	if strings.HasSuffix(acct, "444") && attempt <= 2 {
		s.mu.Unlock()
		c.JSON(nethttp.StatusServiceUnavailable, gin.H{"error": "BANK_UNAVAILABLE", "message": "temporary bank outage"})
		return
	}

	s.counter++
	bankRef := fmt.Sprintf("MB-%d", s.counter)
	entry := &transferEntry{
		ReferenceID:   req.ReferenceID,
		BankReference: bankRef,
		Amount:        req.Amount,
		Currency:      req.Currency,
		AccountNumber: acct,
		BodyHash:      bodyHash,
		CreatedAt:     s.nowFn(),
	}

	switch {
	case strings.HasSuffix(acct, "111"):
		entry.Status = "FAILED"
		entry.Message = "REKENING_TIDAK_VALID"
	case strings.HasSuffix(acct, "222"):
		entry.Status = "PENDING"
		entry.Message = "TRANSFER_IN_PROGRESS"
		entry.PendingAutoOK = true
	case isTimeoutAccount:
		// Recorded as PAID immediately, but POST response is delayed > BANK_TIMEOUT_MS.
		entry.Status = "PAID"
		entry.Message = "TRANSFER_SETTLED"
	default:
		entry.Status = "PAID"
		entry.Message = "TRANSFER_SETTLED"
	}

	s.byIdempotency[idemKey] = entry
	s.transfers[req.ReferenceID] = entry
	resp := transferResponse(entry)
	delay := s.timeoutDelay
	s.mu.Unlock()

	if isTimeoutAccount {
		if !sleepForDelay(c, delay) {
			return
		}
	}

	c.JSON(nethttp.StatusCreated, resp)
}

func (s *Server) handleGetTransfer(c *gin.Context) {
	refID := c.Param("reference_id")

	s.mu.Lock()
	entry, ok := s.transfers[refID]
	if !ok {
		s.mu.Unlock()
		c.JSON(nethttp.StatusNotFound, gin.H{"error": "NOT_FOUND", "message": "transfer not found"})
		return
	}
	s.maybeUpgradePendingLocked(entry)
	resp := transferResponse(entry)
	s.mu.Unlock()

	c.JSON(nethttp.StatusOK, resp)
}

func (s *Server) handleDebugTransfers(c *gin.Context) {
	s.mu.Lock()
	out := make([]DebugTransfer, 0, len(s.transfers))
	for _, entry := range s.transfers {
		s.maybeUpgradePendingLocked(entry)
		out = append(out, DebugTransfer{
			ReferenceID:   entry.ReferenceID,
			BankReference: entry.BankReference,
			Status:        entry.Status,
			Message:       entry.Message,
			Amount:        entry.Amount,
			Attempts:      s.attemptsByRef[entry.ReferenceID],
		})
	}
	s.mu.Unlock()

	slices.SortFunc(out, func(a, b DebugTransfer) int {
		return strings.Compare(a.BankReference, b.BankReference)
	})
	c.JSON(nethttp.StatusOK, gin.H{"transfers": out, "count": len(out)})
}

func (s *Server) handleDebugReset(c *gin.Context) {
	s.mu.Lock()
	s.counter = 0
	s.transfers = map[string]*transferEntry{}
	s.byIdempotency = map[string]*transferEntry{}
	s.attemptsByKey = map[string]int{}
	s.attemptsByRef = map[string]int{}
	s.mu.Unlock()

	c.JSON(nethttp.StatusOK, gin.H{"status": "reset"})
}

func (s *Server) maybeUpgradePendingLocked(entry *transferEntry) {
	if entry.PendingAutoOK && entry.Status == "PENDING" && s.nowFn().Sub(entry.CreatedAt) >= s.pendingDelay {
		entry.Status = "PAID"
		entry.Message = "TRANSFER_SETTLED"
	}
}

func transferResponse(entry *transferEntry) gin.H {
	return gin.H{
		"reference_id":   entry.ReferenceID,
		"bank_reference": entry.BankReference,
		"status":         entry.Status,
		"message":        entry.Message,
	}
}

func sleepForDelay(c *gin.Context, delay time.Duration) bool {
	if delay <= 0 {
		return true
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-c.Request.Context().Done():
		return false
	case <-timer.C:
		return true
	}
}
