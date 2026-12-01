package project

import (
	"context"
	"errors"
	nethttp "net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	qrcode "github.com/skip2/go-qrcode"

	"golang-blockchain/internal/auth"
	"golang-blockchain/internal/blockchain"
	internalhttp "golang-blockchain/internal/http"
	"golang-blockchain/internal/nodeclient"
	"golang-blockchain/internal/smartcontract"
	"golang-blockchain/internal/storage/postgres"
)

// NodeReader abstracts blockchain node queries required by project handlers.
type NodeReader interface {
	ListProjects(ctx context.Context) ([]*smartcontract.Project, error)
	GetProject(ctx context.Context, id string) (*smartcontract.Project, error)
}

// TxSubmitter signs, submits, and optionally waits for transactions.
type TxSubmitter interface {
	SubmitAndMaybeWait(ctx context.Context, txType, actor, actorRole string, payload any, wait bool) (SubmitOutcome, error)
}

// SubmitOutcome describes the result of submitting (and optionally waiting for) a transaction.
type SubmitOutcome struct {
	TxHash      string
	Committed   bool
	BlockHeight uint64
	Receipt     *blockchain.Receipt
}

// ReportLister fetches public citizen reports for the QR public project summary.
type ReportLister interface {
	ListCitizenReportsByProject(ctx context.Context, projectID string, limit, offset int) ([]postgres.CitizenReportRecord, error)
}

// Handler implements project CRUD, milestone progress, freeze/unfreeze, QR, and public summary endpoints.
type Handler struct {
	nodes         NodeReader
	txs           TxSubmitter
	reports       ReportLister
	publicBaseURL string
}

// NewHandler creates a project Handler.
func NewHandler(nodes NodeReader, txs TxSubmitter, reports ReportLister, publicBaseURL string) *Handler {
	return &Handler{
		nodes:         nodes,
		txs:           txs,
		reports:       reports,
		publicBaseURL: strings.TrimRight(publicBaseURL, "/"),
	}
}

type createProjectRequest struct {
	Code          string                         `json:"code"`
	Name          string                         `json:"name"`
	Agency        string                         `json:"agency"`
	Location      string                         `json:"location"`
	FiscalYear    int                            `json:"fiscal_year"`
	BudgetCeiling int64                          `json:"budget_ceiling"`
	Contractor    smartcontract.Contractor       `json:"contractor"`
	Milestones    []smartcontract.MilestoneInput `json:"milestones"`
}

// HandleCreate handles POST /api/v1/projects (ADMIN).
func (h *Handler) HandleCreate(c *gin.Context) {
	var req createProjectRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		internalhttp.WriteError(c, nethttp.StatusBadRequest, internalhttp.ErrValidation, "invalid project JSON", nil)
		return
	}

	if strings.TrimSpace(req.Code) == "" || strings.TrimSpace(req.Name) == "" ||
		strings.TrimSpace(req.Agency) == "" || strings.TrimSpace(req.Location) == "" ||
		req.FiscalYear <= 0 || req.BudgetCeiling <= 0 || len(req.Milestones) == 0 {
		internalhttp.WriteError(c, nethttp.StatusBadRequest, internalhttp.ErrValidation, "missing or invalid required project fields", nil)
		return
	}

	// Fill default required_doc_types when omitted (Section 9.6).
	milestones := make([]smartcontract.MilestoneInput, len(req.Milestones))
	for i, m := range req.Milestones {
		ms := m
		if len(ms.RequiredDocTypes) == 0 {
			ms.RequiredDocTypes = smartcontract.DefaultRequiredDocTypes(i == len(req.Milestones)-1)
		}
		milestones[i] = ms
	}

	projID, err := uuid.NewV7()
	if err != nil {
		projID = uuid.New()
	}

	payload := smartcontract.ProjectCreatedPayload{
		ProjectID:     projID.String(),
		Code:          strings.TrimSpace(req.Code),
		Name:          strings.TrimSpace(req.Name),
		Agency:        strings.TrimSpace(req.Agency),
		Location:      strings.TrimSpace(req.Location),
		FiscalYear:    req.FiscalYear,
		BudgetCeiling: req.BudgetCeiling,
		Contractor:    req.Contractor,
		Milestones:    milestones,
	}

	claims := auth.ClaimsFromGin(c)
	wait := parseWaitParam(c)
	outcome, err := h.txs.SubmitAndMaybeWait(c.Request.Context(), blockchain.TxProjectCreated, claims.Username, claims.Role, payload, wait)
	if err != nil {
		internalhttp.WriteDomainError(c, err)
		return
	}

	writeTxResponse(c, gin.H{"project_id": payload.ProjectID}, outcome)
}

// HandleList handles GET /api/v1/projects (public, masks account_number when unauthenticated).
func (h *Handler) HandleList(c *gin.Context) {
	projects, err := h.nodes.ListProjects(c.Request.Context())
	if err != nil {
		internalhttp.WriteDomainError(c, err)
		return
	}

	limit, offset := parsePagination(c)
	masked := !auth.IsAuthenticated(c)
	paged := paginateSlice(projects, limit, offset)
	out := make([]projectResponse, 0, len(paged))
	for _, p := range paged {
		out = append(out, toProjectResponse(p, masked))
	}

	internalhttp.WriteData(c, nethttp.StatusOK, gin.H{
		"items":  out,
		"total":  len(projects),
		"limit":  limit,
		"offset": offset,
	})
}

// HandleGet handles GET /api/v1/projects/:id (public, masks account_number when unauthenticated).
func (h *Handler) HandleGet(c *gin.Context) {
	proj, err := h.nodes.GetProject(c.Request.Context(), c.Param("id"))
	if err != nil {
		if errors.Is(err, nodeclient.ErrNotFound) {
			internalhttp.WriteError(c, nethttp.StatusNotFound, internalhttp.ErrNotFound, "project not found", nil)
			return
		}
		internalhttp.WriteDomainError(c, err)
		return
	}

	internalhttp.WriteData(c, nethttp.StatusOK, toProjectResponse(proj, !auth.IsAuthenticated(c)))
}

// HandleUpdateProgress handles POST /api/v1/projects/:id/milestones/:mid/progress (ADMIN).
func (h *Handler) HandleUpdateProgress(c *gin.Context) {
	var req struct {
		Progress       int      `json:"progress"`
		Note           string   `json:"note"`
		EvidenceHashes []string `json:"evidence_hashes"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		internalhttp.WriteError(c, nethttp.StatusBadRequest, internalhttp.ErrValidation, "invalid progress JSON", nil)
		return
	}
	if req.EvidenceHashes == nil {
		req.EvidenceHashes = []string{}
	}

	payload := smartcontract.MilestoneProgressUpdatedPayload{
		ProjectID:      c.Param("id"),
		MilestoneID:    c.Param("mid"),
		Progress:       req.Progress,
		Note:           req.Note,
		EvidenceHashes: req.EvidenceHashes,
	}

	claims := auth.ClaimsFromGin(c)
	outcome, err := h.txs.SubmitAndMaybeWait(
		c.Request.Context(),
		blockchain.TxMilestoneProgressUpdated,
		claims.Username,
		claims.Role,
		payload,
		parseWaitParam(c),
	)
	if err != nil {
		internalhttp.WriteDomainError(c, err)
		return
	}

	writeTxResponse(c, gin.H{
		"project_id":   payload.ProjectID,
		"milestone_id": payload.MilestoneID,
	}, outcome)
}

// HandleFreeze handles POST /api/v1/projects/:id/freeze (AUDITOR).
func (h *Handler) HandleFreeze(c *gin.Context) {
	h.handleFreezeAction(c, blockchain.TxProjectFrozen)
}

// HandleUnfreeze handles POST /api/v1/projects/:id/unfreeze (AUDITOR).
func (h *Handler) HandleUnfreeze(c *gin.Context) {
	h.handleFreezeAction(c, blockchain.TxProjectUnfrozen)
}

func (h *Handler) handleFreezeAction(c *gin.Context, txType string) {
	var req struct {
		Reason string `json:"reason"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Reason) == "" {
		internalhttp.WriteError(c, nethttp.StatusBadRequest, internalhttp.ErrValidation, "reason is required", nil)
		return
	}

	payload := smartcontract.ProjectFreezePayload{
		ProjectID: c.Param("id"),
		Reason:    strings.TrimSpace(req.Reason),
	}

	claims := auth.ClaimsFromGin(c)
	outcome, err := h.txs.SubmitAndMaybeWait(
		c.Request.Context(),
		txType,
		claims.Username,
		claims.Role,
		payload,
		parseWaitParam(c),
	)
	if err != nil {
		internalhttp.WriteDomainError(c, err)
		return
	}

	writeTxResponse(c, gin.H{"project_id": payload.ProjectID}, outcome)
}

// HandleQR handles GET /api/v1/projects/:id/qr.png (public).
func (h *Handler) HandleQR(c *gin.Context) {
	projectID := c.Param("id")
	if _, err := h.nodes.GetProject(c.Request.Context(), projectID); err != nil {
		if errors.Is(err, nodeclient.ErrNotFound) {
			internalhttp.WriteError(c, nethttp.StatusNotFound, internalhttp.ErrNotFound, "project not found", nil)
			return
		}
		internalhttp.WriteDomainError(c, err)
		return
	}

	targetURL := h.publicBaseURL + "/api/v1/public/projects/" + projectID
	pngBytes, err := qrcode.Encode(targetURL, qrcode.Medium, 256)
	if err != nil {
		internalhttp.WriteError(c, nethttp.StatusInternalServerError, internalhttp.ErrInternal, "failed to generate QR code", nil)
		return
	}

	c.Data(nethttp.StatusOK, "image/png", pngBytes)
}

// HandlePublicSummary handles GET /api/v1/public/projects/:id (public QR landing summary).
func (h *Handler) HandlePublicSummary(c *gin.Context) {
	projectID := c.Param("id")
	proj, err := h.nodes.GetProject(c.Request.Context(), projectID)
	if err != nil {
		if errors.Is(err, nodeclient.ErrNotFound) {
			internalhttp.WriteError(c, nethttp.StatusNotFound, internalhttp.ErrNotFound, "project not found", nil)
			return
		}
		internalhttp.WriteDomainError(c, err)
		return
	}

	totalReports := 0
	for _, cnt := range proj.ReportCount {
		totalReports += cnt
	}

	recentReports := []gin.H{}
	if h.reports != nil {
		rows, err := h.reports.ListCitizenReportsByProject(c.Request.Context(), projectID, 10, 0)
		if err == nil {
			for _, r := range rows {
				recentReports = append(recentReports, gin.H{
					"id":           r.ID,
					"project_id":   r.ProjectID,
					"category":     r.Category,
					"description":  r.Description,
					"photo_sha256": r.PhotoSHA256,
					"content_hash": r.ContentHash,
					"tx_hash":      r.TxHash,
					"created_at":   r.CreatedAt,
				})
			}
		}
	}

	resp := toProjectResponse(proj, true)
	internalhttp.WriteData(c, nethttp.StatusOK, gin.H{
		"project":        resp,
		"total_reports":  totalReports,
		"recent_reports": recentReports,
	})
}

type projectResponse struct {
	ID            string                    `json:"project_id"`
	Code          string                    `json:"code"`
	Name          string                    `json:"name"`
	Agency        string                    `json:"agency"`
	Location      string                    `json:"location"`
	FiscalYear    int                       `json:"fiscal_year"`
	BudgetCeiling int64                     `json:"budget_ceiling"`
	Committed     int64                     `json:"committed"`
	Paid          int64                     `json:"paid"`
	Remaining     int64                     `json:"remaining"`
	Contractor    smartcontract.Contractor  `json:"contractor"`
	Milestones    []smartcontract.Milestone `json:"milestones"`
	Frozen        bool                      `json:"frozen"`
	FreezeReason  string                    `json:"freeze_reason"`
	ReportCount   map[string]int            `json:"report_count"`
	CreatedAtMs   int64                     `json:"created_at_ms"`
}

func toProjectResponse(p *smartcontract.Project, maskAccount bool) projectResponse {
	contractor := p.Contractor
	if maskAccount {
		contractor.AccountNumber = internalhttp.MaskAccountNumber(contractor.AccountNumber)
	}
	reportCount := p.ReportCount
	if reportCount == nil {
		reportCount = map[string]int{}
	}
	milestones := p.Milestones
	if milestones == nil {
		milestones = []smartcontract.Milestone{}
	}
	return projectResponse{
		ID:            p.ID,
		Code:          p.Code,
		Name:          p.Name,
		Agency:        p.Agency,
		Location:      p.Location,
		FiscalYear:    p.FiscalYear,
		BudgetCeiling: p.BudgetCeiling,
		Committed:     p.Committed,
		Paid:          p.Paid,
		Remaining:     p.BudgetCeiling - p.Committed,
		Contractor:    contractor,
		Milestones:    milestones,
		Frozen:        p.Frozen,
		FreezeReason:  p.FreezeReason,
		ReportCount:   reportCount,
		CreatedAtMs:   p.CreatedAtMs,
	}
}

func writeTxResponse(c *gin.Context, base gin.H, outcome SubmitOutcome) {
	base["tx_hash"] = outcome.TxHash
	if !outcome.Committed || outcome.Receipt == nil {
		base["status"] = "SUBMITTED"
		internalhttp.WriteData(c, nethttp.StatusAccepted, base)
		return
	}

	base["status"] = outcome.Receipt.Status
	base["block_height"] = outcome.BlockHeight
	base["reasons"] = outcome.Receipt.Codes
	if outcome.Receipt.Event != "" {
		base["event"] = outcome.Receipt.Event
	}
	internalhttp.WriteData(c, nethttp.StatusOK, base)
}

func parseWaitParam(c *gin.Context) bool {
	return strings.EqualFold(strings.TrimSpace(c.Query("wait")), "true")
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

func paginateSlice[T any](items []T, limit, offset int) []T {
	if offset >= len(items) {
		return []T{}
	}
	end := offset + limit
	if end > len(items) {
		end = len(items)
	}
	return items[offset:end]
}
