package http

import (
	"errors"
	nethttp "net/http"

	"github.com/gin-gonic/gin"
)

// Standard API and node error codes (Sections 8.5 and 12.1).
const (
	ErrValidation          = "ERR_VALIDATION"
	ErrUnauthorized        = "ERR_UNAUTHORIZED"
	ErrForbidden           = "ERR_FORBIDDEN"
	ErrNotFound            = "ERR_NOT_FOUND"
	ErrIdempotencyConflict = "ERR_IDEMPOTENCY_CONFLICT"
	ErrDuplicateTx         = "ERR_DUPLICATE_TX"
	ErrDuplicateNonce      = "ERR_DUPLICATE_NONCE"
	ErrFileTooLarge        = "ERR_FILE_TOO_LARGE"
	ErrUnsupportedMedia    = "ERR_UNSUPPORTED_MEDIA"
	ErrRateLimited         = "ERR_RATE_LIMITED"
	ErrLeaderUnavailable   = "ERR_LEADER_UNAVAILABLE"
	ErrNodeUnavailable     = "ERR_NODE_UNAVAILABLE"
	ErrMempoolFull         = "ERR_MEMPOOL_FULL"
	ErrInternal            = "ERR_INTERNAL"

	ErrChainIDMismatch     = "ERR_CHAIN_ID_MISMATCH"
	ErrUnknownSigner       = "ERR_UNKNOWN_SIGNER"
	ErrSignerNotAllowed    = "ERR_SIGNER_NOT_ALLOWED"
	ErrHashMismatch        = "ERR_HASH_MISMATCH"
	ErrBadSignature        = "ERR_BAD_SIGNATURE"
	ErrNonCanonicalPayload = "ERR_NON_CANONICAL_PAYLOAD"
	ErrTxExpired           = "ERR_TX_EXPIRED"
	ErrTxFuture            = "ERR_TX_FUTURE"
	ErrInvalidPayload      = "ERR_INVALID_PAYLOAD"
	ErrConflict            = "ERR_CONFLICT"
)

// APIError is the structured error payload inside Envelope.
type APIError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Details any    `json:"details,omitempty"`
}

// Envelope is the standard JSON response wrapper for all REST API endpoints.
type Envelope struct {
	Data  any       `json:"data"`
	Error *APIError `json:"error"`
}

// DomainError carries a domain error code and optional details across layers.
type DomainError struct {
	Code    string
	Message string
	Details any
	Err     error
}

// Error implements the error interface.
func (e *DomainError) Error() string {
	if e == nil {
		return ""
	}
	if e.Message != "" {
		return e.Code + ": " + e.Message
	}
	if e.Err != nil {
		return e.Code + ": " + e.Err.Error()
	}
	return e.Code
}

// Unwrap returns the underlying wrapped error.
func (e *DomainError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

// NewDomainError constructs a typed DomainError.
func NewDomainError(code, message string, details any) *DomainError {
	return &DomainError{
		Code:    code,
		Message: message,
		Details: details,
	}
}

// CodedError is implemented by domain errors from other internal packages.
type CodedError interface {
	error
	ErrorCode() string
}

// StatusFromCode maps domain error codes to HTTP status codes in a single place.
func StatusFromCode(code string) int {
	switch code {
	case ErrValidation,
		ErrChainIDMismatch,
		ErrUnknownSigner,
		ErrSignerNotAllowed,
		ErrHashMismatch,
		ErrBadSignature,
		ErrNonCanonicalPayload,
		ErrTxExpired,
		ErrTxFuture,
		ErrInvalidPayload:
		return nethttp.StatusBadRequest
	case ErrUnauthorized:
		return nethttp.StatusUnauthorized
	case ErrForbidden:
		return nethttp.StatusForbidden
	case ErrNotFound:
		return nethttp.StatusNotFound
	case ErrIdempotencyConflict, ErrDuplicateTx, ErrDuplicateNonce, ErrConflict:
		return nethttp.StatusConflict
	case ErrFileTooLarge:
		return nethttp.StatusRequestEntityTooLarge
	case ErrUnsupportedMedia:
		return nethttp.StatusUnsupportedMediaType
	case ErrRateLimited:
		return nethttp.StatusTooManyRequests
	case ErrLeaderUnavailable, ErrNodeUnavailable, ErrMempoolFull:
		return nethttp.StatusServiceUnavailable
	default:
		return nethttp.StatusInternalServerError
	}
}

// WriteData writes a successful JSON envelope response.
func WriteData(c *gin.Context, status int, data any) {
	c.JSON(status, Envelope{
		Data:  data,
		Error: nil,
	})
}

// WriteError writes an error JSON envelope response.
func WriteError(c *gin.Context, status int, code, message string, details any) {
	c.AbortWithStatusJSON(status, Envelope{
		Data: nil,
		Error: &APIError{
			Code:    code,
			Message: message,
			Details: details,
		},
	})
}

// WriteDomainError maps err to an HTTP status and writes an error envelope.
func WriteDomainError(c *gin.Context, err error) {
	var domainErr *DomainError
	if errors.As(err, &domainErr) {
		msg := domainErr.Message
		if msg == "" && domainErr.Err != nil {
			msg = domainErr.Err.Error()
		}
		WriteError(c, StatusFromCode(domainErr.Code), domainErr.Code, msg, domainErr.Details)
		return
	}

	var coded CodedError
	if errors.As(err, &coded) {
		code := coded.ErrorCode()
		WriteError(c, StatusFromCode(code), code, err.Error(), nil)
		return
	}

	WriteError(c, nethttp.StatusInternalServerError, ErrInternal, "internal server error", nil)
}
