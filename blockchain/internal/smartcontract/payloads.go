package smartcontract

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
)

// MilestoneInput is the milestone specification inside PROJECT_CREATED payload (Section 8.4).
type MilestoneInput struct {
	MilestoneID      string   `json:"milestone_id"`
	Seq              int      `json:"seq"`
	Name             string   `json:"name"`
	Amount           int64    `json:"amount"`
	RequiredProgress int      `json:"required_progress"`
	RequiredDocTypes []string `json:"required_doc_types"`
}

// ProjectCreatedPayload is the payload for PROJECT_CREATED (Section 8.4).
type ProjectCreatedPayload struct {
	ProjectID     string           `json:"project_id"`
	Code          string           `json:"code"`
	Name          string           `json:"name"`
	Agency        string           `json:"agency"`
	Location      string           `json:"location"`
	FiscalYear    int              `json:"fiscal_year"`
	BudgetCeiling int64            `json:"budget_ceiling"`
	Contractor    Contractor       `json:"contractor"`
	Milestones    []MilestoneInput `json:"milestones"`
}

// MilestoneProgressUpdatedPayload is the payload for MILESTONE_PROGRESS_UPDATED (Section 8.4).
type MilestoneProgressUpdatedPayload struct {
	ProjectID      string   `json:"project_id"`
	MilestoneID    string   `json:"milestone_id"`
	Progress       int      `json:"progress"`
	Note           string   `json:"note"`
	EvidenceHashes []string `json:"evidence_hashes"`
}

// DocumentRegisteredPayload is the payload for DOCUMENT_REGISTERED (Section 8.4).
type DocumentRegisteredPayload struct {
	ProjectID   string `json:"project_id"`
	MilestoneID string `json:"milestone_id"`
	DocType     string `json:"doc_type"`
	SHA256      string `json:"sha256"`
	FileName    string `json:"file_name"`
	Mime        string `json:"mime"`
	SizeBytes   int64  `json:"size_bytes"`
}

// DisbursementRequestedPayload is the payload for DISBURSEMENT_REQUESTED (Section 8.4).
type DisbursementRequestedPayload struct {
	ProjectID      string      `json:"project_id"`
	MilestoneID    string      `json:"milestone_id"`
	Amount         int64       `json:"amount"`
	InvoiceNumber  string      `json:"invoice_number"`
	Beneficiary    Beneficiary `json:"beneficiary"`
	DocumentHashes []string    `json:"document_hashes"`
}

// PaymentStatusRecordedPayload is the payload for PAYMENT_STATUS_RECORDED (Section 8.4).
type PaymentStatusRecordedPayload struct {
	PaymentID     string `json:"payment_id"`
	Status        string `json:"status"`
	BankReference string `json:"bank_reference"`
	BankMessage   string `json:"bank_message"`
	Attempt       int    `json:"attempt"`
}

// ProjectFreezePayload is the payload for PROJECT_FROZEN and PROJECT_UNFROZEN (Section 8.4).
type ProjectFreezePayload struct {
	ProjectID string `json:"project_id"`
	Reason    string `json:"reason"`
}

// CitizenReportFiledPayload is the payload for CITIZEN_REPORT_FILED (Section 8.4).
type CitizenReportFiledPayload struct {
	ReportID    string `json:"report_id"`
	ProjectID   string `json:"project_id"`
	Category    string `json:"category"`
	ContentHash string `json:"content_hash"`
	PhotoHash   string `json:"photo_hash"`
}

func decodeStrict[T any](raw json.RawMessage) (T, error) {
	var target T
	if len(raw) == 0 {
		return target, errors.New("empty payload")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&target); err != nil {
		return target, err
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return target, errors.New("trailing JSON data")
	}
	return target, nil
}
