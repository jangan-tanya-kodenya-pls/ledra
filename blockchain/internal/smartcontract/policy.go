package smartcontract

// Document type enum (Section 9.6).
const (
	DocTypeContract       = "CONTRACT"
	DocTypeInvoice        = "INVOICE"
	DocTypeProgressReport = "PROGRESS_REPORT"
	DocTypeProgressPhoto  = "PROGRESS_PHOTO"
	DocTypeBAST           = "BAST"
	DocTypeOther          = "OTHER"
)

// Citizen report category enum (Section 9.6).
const (
	ReportCategoryQuality = "QUALITY"
	ReportCategoryDelay   = "DELAY"
	ReportCategoryFraud   = "FRAUD"
	ReportCategoryOther   = "OTHER"
)

// Payment lifecycle statuses (Section 10.1).
const (
	PaymentStatusAuthorized = "AUTHORIZED"
	PaymentStatusPending    = "PENDING"
	PaymentStatusUnknown    = "UNKNOWN"
	PaymentStatusPaid       = "PAID"
	PaymentStatusFailed     = "FAILED"
)

// Smart contract rejection codes (Sections 9.3 and 9.4).
const (
	ErrInvalidPayload            = "ERR_INVALID_PAYLOAD"
	ErrProjectNotFound           = "ERR_PROJECT_NOT_FOUND"
	ErrProjectExists             = "ERR_PROJECT_EXISTS"
	ErrProjectFrozen             = "ERR_PROJECT_FROZEN"
	ErrInvalidBudget             = "ERR_INVALID_BUDGET"
	ErrMilestonesExceedBudget    = "ERR_MILESTONES_EXCEED_BUDGET"
	ErrInvalidMilestone          = "ERR_INVALID_MILESTONE"
	ErrInvalidContractor         = "ERR_INVALID_CONTRACTOR"
	ErrInvalidAmount             = "ERR_INVALID_AMOUNT"
	ErrBudgetExceeded            = "ERR_BUDGET_EXCEEDED"
	ErrBeneficiaryMismatch       = "ERR_BENEFICIARY_MISMATCH"
	ErrDuplicateInvoice          = "ERR_DUPLICATE_INVOICE"
	ErrMilestoneNotFound         = "ERR_MILESTONE_NOT_FOUND"
	ErrMilestoneOrder            = "ERR_MILESTONE_ORDER"
	ErrMilestoneAmountExceeded   = "ERR_MILESTONE_AMOUNT_EXCEEDED"
	ErrProgressNotReached        = "ERR_PROGRESS_NOT_REACHED"
	ErrDocumentUnknown           = "ERR_DOCUMENT_UNKNOWN"
	ErrDocumentMissing           = "ERR_DOCUMENT_MISSING"
	ErrMilestoneAlreadyDisbursed = "ERR_MILESTONE_ALREADY_DISBURSED"
	ErrInvalidProgress           = "ERR_INVALID_PROGRESS"
	ErrProgressRegression        = "ERR_PROGRESS_REGRESSION"
	ErrInvalidDocType            = "ERR_INVALID_DOC_TYPE"
	ErrInvalidHash               = "ERR_INVALID_HASH"
	ErrDuplicateDocument         = "ERR_DUPLICATE_DOCUMENT"
	ErrForbiddenRole             = "ERR_FORBIDDEN_ROLE"
	ErrAlreadyFrozen             = "ERR_ALREADY_FROZEN"
	ErrNotFrozen                 = "ERR_NOT_FROZEN"
	ErrPaymentNotFound           = "ERR_PAYMENT_NOT_FOUND"
	ErrInvalidStatus             = "ERR_INVALID_STATUS"
	ErrInvalidTransition         = "ERR_INVALID_TRANSITION"
	ErrInvalidCategory           = "ERR_INVALID_CATEGORY"
	ErrDuplicateReport           = "ERR_DUPLICATE_REPORT"
)

// IsValidDocType reports whether docType is a recognized document type.
func IsValidDocType(docType string) bool {
	switch docType {
	case DocTypeContract,
		DocTypeInvoice,
		DocTypeProgressReport,
		DocTypeProgressPhoto,
		DocTypeBAST,
		DocTypeOther:
		return true
	default:
		return false
	}
}

// DefaultRequiredDocTypes returns default required document types for a milestone (Section 9.6).
func DefaultRequiredDocTypes(isLast bool) []string {
	docs := []string{DocTypeInvoice, DocTypeProgressReport, DocTypeProgressPhoto}
	if isLast {
		docs = append(docs, DocTypeBAST)
	}
	return docs
}

// IsValidReportCategory reports whether category is a recognized citizen report category.
func IsValidReportCategory(category string) bool {
	switch category {
	case ReportCategoryQuality,
		ReportCategoryDelay,
		ReportCategoryFraud,
		ReportCategoryOther:
		return true
	default:
		return false
	}
}

// IsValidPaymentStatus reports whether status is a valid on-chain payment status.
func IsValidPaymentStatus(status string) bool {
	switch status {
	case PaymentStatusAuthorized,
		PaymentStatusPending,
		PaymentStatusUnknown,
		PaymentStatusPaid,
		PaymentStatusFailed:
		return true
	default:
		return false
	}
}

// CanTransitionPaymentStatus checks the payment state machine transitions (Section 10.1).
// Same-status transitions and transitions out of PAID/FAILED are forbidden.
func CanTransitionPaymentStatus(from, to string) bool {
	if from == to {
		return false
	}
	switch from {
	case PaymentStatusAuthorized:
		return to == PaymentStatusPending ||
			to == PaymentStatusUnknown ||
			to == PaymentStatusPaid ||
			to == PaymentStatusFailed
	case PaymentStatusPending:
		return to == PaymentStatusUnknown ||
			to == PaymentStatusPaid ||
			to == PaymentStatusFailed
	case PaymentStatusUnknown:
		return to == PaymentStatusPending ||
			to == PaymentStatusPaid ||
			to == PaymentStatusFailed
	case PaymentStatusPaid, PaymentStatusFailed:
		return false
	default:
		return false
	}
}
