package smartcontract

// Contractor describes the registered contractor bank account for a project.
type Contractor struct {
	Name          string `json:"name"`
	BankCode      string `json:"bank_code"`
	AccountNumber string `json:"account_number"`
	AccountName   string `json:"account_name"`
}

// Beneficiary describes the target bank account on a disbursement request.
type Beneficiary struct {
	BankCode      string `json:"bank_code"`
	AccountNumber string `json:"account_number"`
	AccountName   string `json:"account_name"`
}

// Milestone represents one payment stage (termin) of a project.
type Milestone struct {
	ID               string   `json:"milestone_id"`
	Seq              int      `json:"seq"`
	Name             string   `json:"name"`
	Amount           int64    `json:"amount"`
	RequiredProgress int      `json:"required_progress"`
	RequiredDocTypes []string `json:"required_doc_types"`
	Progress         int      `json:"progress"`
	ActivePaymentID  string   `json:"active_payment_id"`
}

// Project represents the committed on-chain state of a government budget project.
type Project struct {
	ID            string         `json:"project_id"`
	Code          string         `json:"code"`
	Name          string         `json:"name"`
	Agency        string         `json:"agency"`
	Location      string         `json:"location"`
	FiscalYear    int            `json:"fiscal_year"`
	BudgetCeiling int64          `json:"budget_ceiling"`
	Committed     int64          `json:"committed"`
	Paid          int64          `json:"paid"`
	Contractor    Contractor     `json:"contractor"`
	Milestones    []Milestone    `json:"milestones"`
	Frozen        bool           `json:"frozen"`
	FreezeReason  string         `json:"freeze_reason"`
	ReportCount   map[string]int `json:"report_count"`
	CreatedAtMs   int64          `json:"created_at_ms"`
}

// StatusChange records a payment status transition on chain.
type StatusChange struct {
	Status        string `json:"status"`
	TxHash        string `json:"tx_hash"`
	BankReference string `json:"bank_reference,omitempty"`
	BankMessage   string `json:"bank_message,omitempty"`
	Attempt       int    `json:"attempt,omitempty"`
	AtMs          int64  `json:"at_ms"`
}

// Payment represents an authorized disbursement and its lifecycle history.
type Payment struct {
	ID               string         `json:"payment_id"`
	ProjectID        string         `json:"project_id"`
	MilestoneID      string         `json:"milestone_id"`
	InvoiceNumber    string         `json:"invoice_number"`
	Amount           int64          `json:"amount"`
	Beneficiary      Beneficiary    `json:"beneficiary"`
	Status           string         `json:"status"`
	BankReference    string         `json:"bank_reference"`
	BankMessage      string         `json:"bank_message,omitempty"`
	AuthorizedHeight uint64         `json:"authorized_height"`
	History          []StatusChange `json:"history"`
	CreatedAtMs      int64          `json:"created_at_ms"`
	UpdatedAtMs      int64          `json:"updated_at_ms"`
}

// Document represents an on-chain document metadata registration.
type Document struct {
	SHA256         string `json:"sha256"`
	ProjectID      string `json:"project_id"`
	MilestoneID    string `json:"milestone_id"`
	DocType        string `json:"doc_type"`
	FileName       string `json:"file_name"`
	Mime           string `json:"mime"`
	SizeBytes      int64  `json:"size_bytes"`
	TxHash         string `json:"tx_hash"`
	BlockHeight    uint64 `json:"block_height"`
	RegisteredAtMs int64  `json:"registered_at_ms"`
}

// Report represents an on-chain citizen report proof (never contains PII).
type Report struct {
	ID          string `json:"report_id"`
	ProjectID   string `json:"project_id"`
	Category    string `json:"category"`
	ContentHash string `json:"content_hash"`
	PhotoHash   string `json:"photo_hash,omitempty"`
	TxHash      string `json:"tx_hash"`
	BlockHeight uint64 `json:"block_height"`
	FiledAtMs   int64  `json:"filed_at_ms"`
}

// WorldState holds all deterministic on-chain domain state (Section 9.2).
type WorldState struct {
	BlockHeight      uint64                          `json:"block_height"`
	Projects         map[string]*Project             `json:"projects"`
	Payments         map[string]*Payment             `json:"payments"`
	Documents        map[string]*Document            `json:"documents"`
	ProjectDocuments map[string]map[string]*Document `json:"project_documents"`
	Reports          map[string]*Report              `json:"reports"`
}

// NewWorldState creates an empty initialized WorldState.
func NewWorldState() *WorldState {
	return &WorldState{
		BlockHeight:      0,
		Projects:         map[string]*Project{},
		Payments:         map[string]*Payment{},
		Documents:        map[string]*Document{},
		ProjectDocuments: map[string]map[string]*Document{},
		Reports:          map[string]*Report{},
	}
}

// GetProjectDocument looks up a document registered for projectID by sha256.
func (s *WorldState) GetProjectDocument(projectID, sha256Hex string) *Document {
	docs, ok := s.ProjectDocuments[projectID]
	if !ok {
		return nil
	}
	return docs[sha256Hex]
}

// Clone returns a complete deep copy of WorldState.
func (s *WorldState) Clone() *WorldState {
	out := &WorldState{
		BlockHeight:      s.BlockHeight,
		Projects:         make(map[string]*Project, len(s.Projects)),
		Payments:         make(map[string]*Payment, len(s.Payments)),
		Documents:        make(map[string]*Document, len(s.Documents)),
		ProjectDocuments: make(map[string]map[string]*Document, len(s.ProjectDocuments)),
		Reports:          make(map[string]*Report, len(s.Reports)),
	}

	for id, p := range s.Projects {
		cp := *p
		cp.Milestones = make([]Milestone, len(p.Milestones))
		for i, m := range p.Milestones {
			cm := m
			cm.RequiredDocTypes = make([]string, len(m.RequiredDocTypes))
			copy(cm.RequiredDocTypes, m.RequiredDocTypes)
			cp.Milestones[i] = cm
		}
		cp.ReportCount = make(map[string]int, len(p.ReportCount))
		for k, v := range p.ReportCount {
			cp.ReportCount[k] = v
		}
		out.Projects[id] = &cp
	}

	for id, pay := range s.Payments {
		cp := *pay
		cp.History = make([]StatusChange, len(pay.History))
		copy(cp.History, pay.History)
		out.Payments[id] = &cp
	}

	for hash, doc := range s.Documents {
		cd := *doc
		out.Documents[hash] = &cd
	}

	for projID, docs := range s.ProjectDocuments {
		projMap := make(map[string]*Document, len(docs))
		for hash, doc := range docs {
			cd := *doc
			projMap[hash] = &cd
		}
		out.ProjectDocuments[projID] = projMap
	}

	for id, rep := range s.Reports {
		cr := *rep
		out.Reports[id] = &cr
	}

	return out
}
