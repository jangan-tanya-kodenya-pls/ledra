package report

import (
	"context"
	"errors"
	"io"
	nethttp "net/http"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"golang.org/x/time/rate"

	"golang-blockchain/internal/blockchain"
	"golang-blockchain/internal/document"
	internalhttp "golang-blockchain/internal/http"
	"golang-blockchain/internal/nodeclient"
	"golang-blockchain/internal/project"
	"golang-blockchain/internal/smartcontract"
	"golang-blockchain/internal/storage/postgres"
)

// Store abstracts off-chain citizen report and file storage.
type Store interface {
	CreateCitizenReport(ctx context.Context, rep postgres.CitizenReportRecord) error
	UpdateCitizenReportTxHash(ctx context.Context, id, txHash string) error
	ListCitizenReportsByProject(ctx context.Context, projectID string, limit, offset int) ([]postgres.CitizenReportRecord, error)
	UpsertFile(ctx context.Context, f postgres.FileRecord) error
}

// NodeReader verifies project existence on-chain.
type NodeReader interface {
	GetProject(ctx context.Context, id string) (*smartcontract.Project, error)
}

// IPRateLimiter provides per-IP token-bucket rate limiting for citizen report submissions.
type IPRateLimiter struct {
	mu       sync.Mutex
	limiters map[string]*rate.Limiter
	perMin   int
}

// NewIPRateLimiter constructs an IPRateLimiter allowing perMin requests per minute per IP.
func NewIPRateLimiter(perMin int) *IPRateLimiter {
	if perMin <= 0 {
		perMin = 5
	}
	return &IPRateLimiter{
		limiters: map[string]*rate.Limiter{},
		perMin:   perMin,
	}
}

// Allow reports whether ip is permitted to perform another request.
func (l *IPRateLimiter) Allow(ip string) bool {
	l.mu.Lock()
	limiter, ok := l.limiters[ip]
	if !ok {
		r := rate.Every(time.Minute / time.Duration(l.perMin))
		limiter = rate.NewLimiter(r, l.perMin)
		l.limiters[ip] = limiter
	}
	l.mu.Unlock()
	return limiter.Allow()
}

// Middleware returns a Gin middleware returning 429 ERR_RATE_LIMITED when the client IP exceeds the limit.
func (l *IPRateLimiter) Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		ip := c.ClientIP()
		if !l.Allow(ip) {
			internalhttp.WriteError(c, nethttp.StatusTooManyRequests, internalhttp.ErrRateLimited, "citizen report rate limit exceeded", nil)
			return
		}
		c.Next()
	}
}

// Handler serves citizen report filing and public listing.
type Handler struct {
	store     Store
	nodes     NodeReader
	txs       project.TxSubmitter
	uploadDir string
	maxBytes  int64
}

// NewHandler creates a citizen report Handler.
func NewHandler(store Store, nodes NodeReader, txs project.TxSubmitter, uploadDir string, maxUploadMB int64) *Handler {
	return &Handler{
		store:     store,
		nodes:     nodes,
		txs:       txs,
		uploadDir: uploadDir,
		maxBytes:  maxUploadMB * 1024 * 1024,
	}
}

// PublicReport is the public citizen report representation (never contains PII contact).
type PublicReport struct {
	ID          string    `json:"report_id"`
	ProjectID   string    `json:"project_id"`
	Category    string    `json:"category"`
	Description string    `json:"description"`
	PhotoSHA256 *string   `json:"photo_sha256,omitempty"`
	ContentHash string    `json:"content_hash"`
	TxHash      *string   `json:"tx_hash,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
}

// HandleCreate handles POST /api/v1/reports (public, rate-limited).
func (h *Handler) HandleCreate(c *gin.Context) {
	projectID := strings.TrimSpace(c.PostForm("project_id"))
	category := strings.ToUpper(strings.TrimSpace(c.PostForm("category")))
	description := strings.TrimSpace(c.PostForm("description"))
	contactRaw := strings.TrimSpace(c.PostForm("contact"))

	if projectID == "" || category == "" || description == "" {
		internalhttp.WriteError(c, nethttp.StatusBadRequest, internalhttp.ErrValidation, "project_id, category, and description are required", nil)
		return
	}
	if !smartcontract.IsValidReportCategory(category) {
		internalhttp.WriteError(c, nethttp.StatusBadRequest, internalhttp.ErrValidation, "invalid report category", nil)
		return
	}

	if _, err := h.nodes.GetProject(c.Request.Context(), projectID); err != nil {
		if errors.Is(err, nodeclient.ErrNotFound) {
			internalhttp.WriteError(c, nethttp.StatusNotFound, internalhttp.ErrNotFound, "project not found", nil)
			return
		}
		internalhttp.WriteDomainError(c, err)
		return
	}

	var photoSHA string
	var photoSHAPtr *string
	if fh, err := c.FormFile("photo"); err == nil && fh != nil {
		if fh.Size > h.maxBytes {
			internalhttp.WriteError(c, nethttp.StatusRequestEntityTooLarge, internalhttp.ErrFileTooLarge, "photo exceeds maximum upload size", nil)
			return
		}
		src, openErr := fh.Open()
		if openErr != nil {
			internalhttp.WriteError(c, nethttp.StatusBadRequest, internalhttp.ErrValidation, "cannot open uploaded photo", nil)
			return
		}
		data, readErr := io.ReadAll(io.LimitReader(src, h.maxBytes+1))
		_ = src.Close()
		if readErr != nil {
			internalhttp.WriteError(c, nethttp.StatusBadRequest, internalhttp.ErrValidation, "failed to read photo", nil)
			return
		}
		if int64(len(data)) > h.maxBytes {
			internalhttp.WriteError(c, nethttp.StatusRequestEntityTooLarge, internalhttp.ErrFileTooLarge, "photo exceeds maximum upload size", nil)
			return
		}
		mime := nethttp.DetectContentType(data)
		if mime != "image/jpeg" && mime != "image/png" {
			internalhttp.WriteError(c, nethttp.StatusUnsupportedMediaType, internalhttp.ErrUnsupportedMedia, "photo must be JPEG or PNG", nil)
			return
		}
		photoSHA = blockchain.HashBytes(data)
		photoSHAPtr = &photoSHA
		if err := document.SaveContentAddressed(h.uploadDir, photoSHA, data); err != nil {
			internalhttp.WriteError(c, nethttp.StatusInternalServerError, internalhttp.ErrInternal, "failed to save report photo", nil)
			return
		}
		if err := h.store.UpsertFile(c.Request.Context(), postgres.FileRecord{
			SHA256:     photoSHA,
			FileName:   filepath.Base(fh.Filename),
			Mime:       mime,
			SizeBytes:  int64(len(data)),
			UploadedBy: "public",
		}); err != nil {
			internalhttp.WriteError(c, nethttp.StatusInternalServerError, internalhttp.ErrInternal, "failed to record photo metadata", nil)
			return
		}
	}

	// content_hash = sha256(project_id "|" category "|" description "|" photo_sha256) (Section 11.2).
	contentHash := blockchain.HashBytes([]byte(projectID + "|" + category + "|" + description + "|" + photoSHA))

	reportID, err := uuid.NewV7()
	if err != nil {
		reportID = uuid.New()
	}

	var contactPtr *string
	if contactRaw != "" {
		contactPtr = &contactRaw
	}

	if err := h.store.CreateCitizenReport(c.Request.Context(), postgres.CitizenReportRecord{
		ID:          reportID.String(),
		ProjectID:   projectID,
		Category:    category,
		Description: description,
		Contact:     contactPtr,
		PhotoSHA256: photoSHAPtr,
		ContentHash: contentHash,
	}); err != nil {
		internalhttp.WriteError(c, nethttp.StatusInternalServerError, internalhttp.ErrInternal, "failed to store citizen report", nil)
		return
	}

	payload := smartcontract.CitizenReportFiledPayload{
		ReportID:    reportID.String(),
		ProjectID:   projectID,
		Category:    category,
		ContentHash: contentHash,
		PhotoHash:   photoSHA,
	}

	wait := strings.EqualFold(strings.TrimSpace(c.Query("wait")), "true")
	outcome, err := h.txs.SubmitAndMaybeWait(
		c.Request.Context(),
		blockchain.TxCitizenReportFiled,
		"public",
		blockchain.RolePublic,
		payload,
		wait,
	)
	if err != nil {
		internalhttp.WriteDomainError(c, err)
		return
	}

	_ = h.store.UpdateCitizenReportTxHash(c.Request.Context(), reportID.String(), outcome.TxHash)

	resp := gin.H{
		"report_id":    reportID.String(),
		"project_id":   projectID,
		"category":     category,
		"description":  description,
		"content_hash": contentHash,
		"tx_hash":      outcome.TxHash,
	}
	if photoSHAPtr != nil {
		resp["photo_sha256"] = photoSHA
	}
	if outcome.Committed && outcome.Receipt != nil {
		resp["status"] = outcome.Receipt.Status
		resp["block_height"] = outcome.BlockHeight
		resp["reasons"] = outcome.Receipt.Codes
	} else {
		resp["status"] = "SUBMITTED"
	}

	internalhttp.WriteData(c, nethttp.StatusCreated, resp)
}

// HandleListByProject handles GET /api/v1/projects/:id/reports (public, never includes contact).
func (h *Handler) HandleListByProject(c *gin.Context) {
	limit := 20
	if raw := c.Query("limit"); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil && v > 0 {
			limit = v
		}
	}
	if limit > 100 {
		limit = 100
	}

	offset := 0
	if raw := c.Query("offset"); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil && v >= 0 {
			offset = v
		}
	}

	rows, err := h.store.ListCitizenReportsByProject(c.Request.Context(), c.Param("id"), limit, offset)
	if err != nil {
		internalhttp.WriteError(c, nethttp.StatusInternalServerError, internalhttp.ErrInternal, "failed to load citizen reports", nil)
		return
	}

	out := make([]PublicReport, 0, len(rows))
	for _, r := range rows {
		out = append(out, PublicReport{
			ID:          r.ID,
			ProjectID:   r.ProjectID,
			Category:    r.Category,
			Description: r.Description,
			PhotoSHA256: r.PhotoSHA256,
			ContentHash: r.ContentHash,
			TxHash:      r.TxHash,
			CreatedAt:   r.CreatedAt,
		})
	}
	internalhttp.WriteData(c, nethttp.StatusOK, gin.H{
		"items":  out,
		"limit":  limit,
		"offset": offset,
	})
}
