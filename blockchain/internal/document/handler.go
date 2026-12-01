package document

import (
	"context"
	"errors"
	"fmt"
	"io"
	nethttp "net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/gin-gonic/gin"

	"golang-blockchain/internal/auth"
	"golang-blockchain/internal/blockchain"
	internalhttp "golang-blockchain/internal/http"
	"golang-blockchain/internal/nodeclient"
	"golang-blockchain/internal/project"
	"golang-blockchain/internal/smartcontract"
	"golang-blockchain/internal/storage/postgres"
)

// FileStore abstracts off-chain file metadata storage.
type FileStore interface {
	UpsertFile(ctx context.Context, f postgres.FileRecord) error
	GetFileBySHA256(ctx context.Context, sha256Hex string) (postgres.FileRecord, error)
}

// NodeReader abstracts blockchain document queries.
type NodeReader interface {
	GetProject(ctx context.Context, id string) (*smartcontract.Project, error)
	GetProjectDocuments(ctx context.Context, id string) ([]*smartcontract.Document, error)
	GetDocument(ctx context.Context, sha256Hex string) (*smartcontract.Document, error)
}

// Handler handles document upload, listing, download, and hash verification.
type Handler struct {
	files     FileStore
	nodes     NodeReader
	txs       project.TxSubmitter
	uploadDir string
	maxBytes  int64
}

// NewHandler creates a document Handler.
func NewHandler(files FileStore, nodes NodeReader, txs project.TxSubmitter, uploadDir string, maxUploadMB int64) *Handler {
	return &Handler{
		files:     files,
		nodes:     nodes,
		txs:       txs,
		uploadDir: uploadDir,
		maxBytes:  maxUploadMB * 1024 * 1024,
	}
}

// HandleUpload handles POST /api/v1/projects/:id/documents (ADMIN).
func (h *Handler) HandleUpload(c *gin.Context) {
	projectID := c.Param("id")
	milestoneID := strings.TrimSpace(c.PostForm("milestone_id"))
	docType := strings.TrimSpace(c.PostForm("doc_type"))
	if milestoneID == "" || docType == "" {
		internalhttp.WriteError(c, nethttp.StatusBadRequest, internalhttp.ErrValidation, "milestone_id and doc_type are required", nil)
		return
	}
	if !smartcontract.IsValidDocType(docType) {
		internalhttp.WriteError(c, nethttp.StatusBadRequest, internalhttp.ErrValidation, "unsupported doc_type", nil)
		return
	}

	fh, err := c.FormFile("file")
	if err != nil {
		internalhttp.WriteError(c, nethttp.StatusBadRequest, internalhttp.ErrValidation, "multipart file is required", nil)
		return
	}
	if fh.Size > h.maxBytes {
		internalhttp.WriteError(c, nethttp.StatusRequestEntityTooLarge, internalhttp.ErrFileTooLarge, "file exceeds maximum upload size", nil)
		return
	}

	src, err := fh.Open()
	if err != nil {
		internalhttp.WriteError(c, nethttp.StatusBadRequest, internalhttp.ErrValidation, "cannot open uploaded file", nil)
		return
	}
	defer func() {
		_ = src.Close()
	}()

	data, err := readBounded(src, h.maxBytes)
	if err != nil {
		if errors.Is(err, errTooLarge) {
			internalhttp.WriteError(c, nethttp.StatusRequestEntityTooLarge, internalhttp.ErrFileTooLarge, "file exceeds maximum upload size", nil)
			return
		}
		internalhttp.WriteError(c, nethttp.StatusBadRequest, internalhttp.ErrValidation, "failed to read uploaded file", nil)
		return
	}
	if len(data) == 0 {
		internalhttp.WriteError(c, nethttp.StatusBadRequest, internalhttp.ErrValidation, "uploaded file is empty", nil)
		return
	}

	mimeType := detectAllowedMIME(data)
	if mimeType == "" {
		internalhttp.WriteError(c, nethttp.StatusUnsupportedMediaType, internalhttp.ErrUnsupportedMedia, "only PDF, JPEG, and PNG files are supported", nil)
		return
	}

	sha256Hex := blockchain.HashBytes(data)
	if err := SaveContentAddressed(h.uploadDir, sha256Hex, data); err != nil {
		internalhttp.WriteError(c, nethttp.StatusInternalServerError, internalhttp.ErrInternal, "failed to persist file", nil)
		return
	}

	claims := auth.ClaimsFromGin(c)
	fileName := filepath.Base(fh.Filename)
	if err := h.files.UpsertFile(c.Request.Context(), postgres.FileRecord{
		SHA256:     sha256Hex,
		FileName:   fileName,
		Mime:       mimeType,
		SizeBytes:  int64(len(data)),
		UploadedBy: claims.Username,
	}); err != nil {
		internalhttp.WriteError(c, nethttp.StatusInternalServerError, internalhttp.ErrInternal, "failed to record file metadata", nil)
		return
	}

	payload := smartcontract.DocumentRegisteredPayload{
		ProjectID:   projectID,
		MilestoneID: milestoneID,
		DocType:     docType,
		SHA256:      sha256Hex,
		FileName:    fileName,
		Mime:        mimeType,
		SizeBytes:   int64(len(data)),
	}

	wait := strings.EqualFold(strings.TrimSpace(c.Query("wait")), "true")
	outcome, err := h.txs.SubmitAndMaybeWait(
		c.Request.Context(),
		blockchain.TxDocumentRegistered,
		claims.Username,
		claims.Role,
		payload,
		wait,
	)
	if err != nil {
		internalhttp.WriteDomainError(c, err)
		return
	}

	resp := gin.H{
		"sha256":       sha256Hex,
		"file_name":    fileName,
		"mime":         mimeType,
		"size_bytes":   int64(len(data)),
		"project_id":   projectID,
		"milestone_id": milestoneID,
		"doc_type":     docType,
		"tx_hash":      outcome.TxHash,
	}
	if !outcome.Committed || outcome.Receipt == nil {
		resp["status"] = "SUBMITTED"
		internalhttp.WriteData(c, nethttp.StatusAccepted, resp)
		return
	}

	resp["status"] = outcome.Receipt.Status
	resp["block_height"] = outcome.BlockHeight
	resp["reasons"] = outcome.Receipt.Codes
	internalhttp.WriteData(c, nethttp.StatusOK, resp)
}

// HandleListProjectDocuments handles GET /api/v1/projects/:id/documents (public).
func (h *Handler) HandleListProjectDocuments(c *gin.Context) {
	projectID := c.Param("id")
	if _, err := h.nodes.GetProject(c.Request.Context(), projectID); err != nil {
		if errors.Is(err, nodeclient.ErrNotFound) {
			internalhttp.WriteError(c, nethttp.StatusNotFound, internalhttp.ErrNotFound, "project not found", nil)
			return
		}
		internalhttp.WriteDomainError(c, err)
		return
	}

	docs, err := h.nodes.GetProjectDocuments(c.Request.Context(), projectID)
	if err != nil {
		internalhttp.WriteDomainError(c, err)
		return
	}
	internalhttp.WriteData(c, nethttp.StatusOK, docs)
}

// HandleDownload handles GET /api/v1/documents/:sha256 (ADMIN, AUDITOR).
func (h *Handler) HandleDownload(c *gin.Context) {
	sha256Hex := c.Param("sha256")
	if !blockchain.IsValidHash(sha256Hex) {
		internalhttp.WriteError(c, nethttp.StatusBadRequest, internalhttp.ErrValidation, "invalid sha256 hash", nil)
		return
	}

	rec, err := h.files.GetFileBySHA256(c.Request.Context(), sha256Hex)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			internalhttp.WriteError(c, nethttp.StatusNotFound, internalhttp.ErrNotFound, "document file not found", nil)
			return
		}
		internalhttp.WriteError(c, nethttp.StatusInternalServerError, internalhttp.ErrInternal, "failed to load file metadata", nil)
		return
	}

	data, err := ReadContentAddressed(h.uploadDir, sha256Hex)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			internalhttp.WriteError(c, nethttp.StatusNotFound, internalhttp.ErrNotFound, "file content not found on storage", nil)
			return
		}
		internalhttp.WriteError(c, nethttp.StatusInternalServerError, internalhttp.ErrInternal, "failed to read stored file", nil)
		return
	}

	safeName := strings.NewReplacer(`"`, "", "\r", "", "\n", "").Replace(filepath.Base(rec.FileName))
	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, safeName))
	c.Data(nethttp.StatusOK, rec.Mime, data)
}

// HandleVerify handles POST /api/v1/documents/verify (public).
func (h *Handler) HandleVerify(c *gin.Context) {
	fh, err := c.FormFile("file")
	if err != nil {
		internalhttp.WriteError(c, nethttp.StatusBadRequest, internalhttp.ErrValidation, "multipart file is required", nil)
		return
	}
	if fh.Size > h.maxBytes {
		internalhttp.WriteError(c, nethttp.StatusRequestEntityTooLarge, internalhttp.ErrFileTooLarge, "file exceeds maximum upload size", nil)
		return
	}

	src, err := fh.Open()
	if err != nil {
		internalhttp.WriteError(c, nethttp.StatusBadRequest, internalhttp.ErrValidation, "cannot open uploaded file", nil)
		return
	}
	defer func() {
		_ = src.Close()
	}()

	data, err := readBounded(src, h.maxBytes)
	if err != nil {
		if errors.Is(err, errTooLarge) {
			internalhttp.WriteError(c, nethttp.StatusRequestEntityTooLarge, internalhttp.ErrFileTooLarge, "file exceeds maximum upload size", nil)
			return
		}
		internalhttp.WriteError(c, nethttp.StatusBadRequest, internalhttp.ErrValidation, "failed to read uploaded file", nil)
		return
	}

	sha256Hex := blockchain.HashBytes(data)
	doc, err := h.nodes.GetDocument(c.Request.Context(), sha256Hex)
	if err != nil {
		if errors.Is(err, nodeclient.ErrNotFound) {
			internalhttp.WriteData(c, nethttp.StatusOK, gin.H{
				"sha256":     sha256Hex,
				"registered": false,
			})
			return
		}
		internalhttp.WriteDomainError(c, err)
		return
	}

	internalhttp.WriteData(c, nethttp.StatusOK, gin.H{
		"sha256":       sha256Hex,
		"registered":   true,
		"project_id":   doc.ProjectID,
		"milestone_id": doc.MilestoneID,
		"doc_type":     doc.DocType,
		"tx_hash":      doc.TxHash,
		"block_height": doc.BlockHeight,
	})
}

var errTooLarge = errors.New("file too large")

func readBounded(r io.Reader, maxBytes int64) ([]byte, error) {
	limited := io.LimitReader(r, maxBytes+1)
	data, err := io.ReadAll(limited)
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxBytes {
		return nil, errTooLarge
	}
	return data, nil
}

func detectAllowedMIME(data []byte) string {
	detected := nethttp.DetectContentType(data)
	switch detected {
	case "application/pdf", "image/jpeg", "image/png":
		return detected
	default:
		return ""
	}
}

// SaveContentAddressed writes bytes to uploadDir/<sha256> safely using os.Root.
func SaveContentAddressed(uploadDir, sha256Hex string, data []byte) error {
	if !blockchain.IsValidHash(sha256Hex) {
		return errors.New("invalid sha256 filename")
	}
	if err := os.MkdirAll(uploadDir, 0o755); err != nil {
		return fmt.Errorf("mkdir upload dir: %w", err)
	}
	root, err := os.OpenRoot(uploadDir)
	if err != nil {
		return fmt.Errorf("open upload root: %w", err)
	}
	defer func() {
		_ = root.Close()
	}()

	f, err := root.OpenFile(sha256Hex, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return fmt.Errorf("create content file: %w", err)
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return fmt.Errorf("write content file: %w", err)
	}
	return f.Close()
}

// ReadContentAddressed reads bytes from uploadDir/<sha256> safely using os.Root.
func ReadContentAddressed(uploadDir, sha256Hex string) ([]byte, error) {
	if !blockchain.IsValidHash(sha256Hex) {
		return nil, errors.New("invalid sha256 filename")
	}
	root, err := os.OpenRoot(uploadDir)
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = root.Close()
	}()
	return root.ReadFile(sha256Hex)
}
