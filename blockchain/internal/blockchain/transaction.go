package blockchain

import (
	"encoding/json"
	"errors"
	"fmt"
)

// Transaction types defined in Section 8.4 (plus GENESIS for the hardcoded block 0 coinbase message).
const (
	TxGenesis                  = "GENESIS"
	TxProjectCreated           = "PROJECT_CREATED"
	TxMilestoneProgressUpdated = "MILESTONE_PROGRESS_UPDATED"
	TxDocumentRegistered       = "DOCUMENT_REGISTERED"
	TxDisbursementRequested    = "DISBURSEMENT_REQUESTED"
	TxPaymentStatusRecorded    = "PAYMENT_STATUS_RECORDED"
	TxProjectFrozen            = "PROJECT_FROZEN"
	TxProjectUnfrozen          = "PROJECT_UNFROZEN"
	TxCitizenReportFiled       = "CITIZEN_REPORT_FILED"
)

// Actor roles defined in Section 8.2.
const (
	RoleAdmin   = "ADMIN"
	RoleAuditor = "AUDITOR"
	RolePublic  = "PUBLIC"
	RoleSystem  = "SYSTEM"
)

// Receipt statuses and events defined in Section 8.2.
const (
	ReceiptAccepted        = "ACCEPTED"
	ReceiptRejected        = "REJECTED"
	EventPaymentAuthorized = "PAYMENT_AUTHORIZED"
)

// Stateless validation error codes defined in Section 8.5.
const (
	ErrCodeChainIDMismatch     = "ERR_CHAIN_ID_MISMATCH"
	ErrCodeUnknownSigner       = "ERR_UNKNOWN_SIGNER"
	ErrCodeSignerNotAllowed    = "ERR_SIGNER_NOT_ALLOWED"
	ErrCodeHashMismatch        = "ERR_HASH_MISMATCH"
	ErrCodeBadSignature        = "ERR_BAD_SIGNATURE"
	ErrCodeNonCanonicalPayload = "ERR_NON_CANONICAL_PAYLOAD"
	ErrCodeTxExpired           = "ERR_TX_EXPIRED"
	ErrCodeTxFuture            = "ERR_TX_FUTURE"
	ErrCodeDuplicateTx         = "ERR_DUPLICATE_TX"
	ErrCodeDuplicateNonce      = "ERR_DUPLICATE_NONCE"
	ErrCodeMempoolFull         = "ERR_MEMPOOL_FULL"
	ErrCodeLeaderUnavailable   = "ERR_LEADER_UNAVAILABLE"
	ErrCodeInvalidPayload      = "ERR_INVALID_PAYLOAD"
)

// Sentinel errors for storage and chain integrity.
var (
	ErrBlockNotFound   = errors.New("block not found")
	ErrBlockTampered   = errors.New("stored block differs from validated block")
	ErrInvalidHeight   = errors.New("invalid block height")
	ErrGenesisMismatch = errors.New("genesis mismatch")
	ErrEmptyChain      = errors.New("chain is empty")
)

// CodedError carries a domain error code without importing internal/http.
type CodedError struct {
	Code    string
	Message string
	Err     error
}

// Error implements error.
func (e *CodedError) Error() string {
	if e == nil {
		return ""
	}
	if e.Message != "" {
		return fmt.Sprintf("%s: %s", e.Code, e.Message)
	}
	if e.Err != nil {
		return fmt.Sprintf("%s: %v", e.Code, e.Err)
	}
	return e.Code
}

// ErrorCode returns the domain error code.
func (e *CodedError) ErrorCode() string {
	if e == nil {
		return ""
	}
	return e.Code
}

// Unwrap returns the wrapped error.
func (e *CodedError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

// NewCodedError creates a CodedError with code and message.
func NewCodedError(code, message string) *CodedError {
	return &CodedError{
		Code:    code,
		Message: message,
	}
}

// Transaction is the immutable unit recorded on the blockchain (Section 8.2).
type Transaction struct {
	Hash        string          `json:"hash"`
	ChainID     string          `json:"chain_id"`
	Type        string          `json:"type"`
	Signer      string          `json:"signer"`
	Actor       string          `json:"actor"`
	ActorRole   string          `json:"actor_role"`
	Nonce       string          `json:"nonce"`
	TimestampMs int64           `json:"timestamp_ms"`
	Payload     json.RawMessage `json:"payload"`
	Signature   string          `json:"signature"`
}

// Receipt records the deterministic smart contract outcome for a Transaction (Section 8.2).
type Receipt struct {
	TxHash string   `json:"tx_hash"`
	Status string   `json:"status"`
	Codes  []string `json:"codes"`
	Event  string   `json:"event,omitempty"`
}

// Equal reports whether r and other have identical fields and codes.
func (r Receipt) Equal(other Receipt) bool {
	if r.TxHash != other.TxHash || r.Status != other.Status || r.Event != other.Event {
		return false
	}
	if len(r.Codes) != len(other.Codes) {
		return false
	}
	for i := range r.Codes {
		if r.Codes[i] != other.Codes[i] {
			return false
		}
	}
	return true
}
