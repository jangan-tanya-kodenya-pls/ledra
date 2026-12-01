package smartcontract

import (
	"slices"
	"strings"

	"golang-blockchain/internal/blockchain"
)

func applyTx(state *WorldState, tx blockchain.Transaction, blockTimeMs int64, blockHeight uint64) blockchain.Receipt {
	switch tx.Type {
	case blockchain.TxProjectCreated:
		return applyProjectCreated(state, tx, blockTimeMs)
	case blockchain.TxMilestoneProgressUpdated:
		return applyMilestoneProgressUpdated(state, tx)
	case blockchain.TxDocumentRegistered:
		return applyDocumentRegistered(state, tx, blockTimeMs, blockHeight)
	case blockchain.TxDisbursementRequested:
		return applyDisbursementRequested(state, tx, blockTimeMs, blockHeight)
	case blockchain.TxPaymentStatusRecorded:
		return applyPaymentStatusRecorded(state, tx, blockTimeMs)
	case blockchain.TxProjectFrozen:
		return applyProjectFreeze(state, tx, true)
	case blockchain.TxProjectUnfrozen:
		return applyProjectFreeze(state, tx, false)
	case blockchain.TxCitizenReportFiled:
		return applyCitizenReportFiled(state, tx, blockTimeMs, blockHeight)
	default:
		return rejectReceipt(tx.Hash, ErrInvalidPayload)
	}
}

func applyProjectCreated(state *WorldState, tx blockchain.Transaction, blockTimeMs int64) blockchain.Receipt {
	p, err := decodeStrict[ProjectCreatedPayload](tx.Payload)
	if err != nil {
		return rejectReceipt(tx.Hash, ErrInvalidPayload)
	}

	if isBlank(p.ProjectID) || isBlank(p.Code) || isBlank(p.Name) ||
		isBlank(p.Agency) || isBlank(p.Location) || p.FiscalYear <= 0 {
		return rejectReceipt(tx.Hash, ErrInvalidPayload)
	}

	codes := []string{}
	if _, exists := state.Projects[p.ProjectID]; exists {
		codes = append(codes, ErrProjectExists)
	}
	if p.BudgetCeiling <= 0 {
		codes = append(codes, ErrInvalidBudget)
	}
	if isBlank(p.Contractor.Name) || isBlank(p.Contractor.BankCode) ||
		isBlank(p.Contractor.AccountNumber) || isBlank(p.Contractor.AccountName) {
		codes = append(codes, ErrInvalidContractor)
	}

	milestones, milestoneValid, sumAmount, sumOverflow := validateMilestones(p.Milestones)
	if !milestoneValid {
		codes = append(codes, ErrInvalidMilestone)
	} else if p.BudgetCeiling > 0 && (sumOverflow || sumAmount > p.BudgetCeiling) {
		codes = append(codes, ErrMilestonesExceedBudget)
	}

	if len(codes) > 0 {
		return rejectReceipt(tx.Hash, codes...)
	}

	state.Projects[p.ProjectID] = &Project{
		ID:            p.ProjectID,
		Code:          strings.TrimSpace(p.Code),
		Name:          strings.TrimSpace(p.Name),
		Agency:        strings.TrimSpace(p.Agency),
		Location:      strings.TrimSpace(p.Location),
		FiscalYear:    p.FiscalYear,
		BudgetCeiling: p.BudgetCeiling,
		Committed:     0,
		Paid:          0,
		Contractor: Contractor{
			Name:          strings.TrimSpace(p.Contractor.Name),
			BankCode:      strings.TrimSpace(p.Contractor.BankCode),
			AccountNumber: strings.TrimSpace(p.Contractor.AccountNumber),
			AccountName:   strings.TrimSpace(p.Contractor.AccountName),
		},
		Milestones:   milestones,
		Frozen:       false,
		FreezeReason: "",
		ReportCount:  map[string]int{},
		CreatedAtMs:  blockTimeMs,
	}

	return acceptReceipt(tx.Hash, "")
}

func validateMilestones(inputs []MilestoneInput) ([]Milestone, bool, int64, bool) {
	if len(inputs) == 0 {
		return nil, false, 0, false
	}

	sorted := make([]MilestoneInput, len(inputs))
	copy(sorted, inputs)
	slices.SortFunc(sorted, func(a, b MilestoneInput) int {
		if a.Seq < b.Seq {
			return -1
		}
		if a.Seq > b.Seq {
			return 1
		}
		return strings.Compare(a.MilestoneID, b.MilestoneID)
	})

	seenIDs := make(map[string]struct{}, len(sorted))
	milestones := make([]Milestone, 0, len(sorted))
	prevProgress := -1
	var total int64
	var overflow bool

	for i, m := range sorted {
		expectedSeq := i + 1
		if isBlank(m.MilestoneID) || isBlank(m.Name) {
			return nil, false, 0, false
		}
		if _, dup := seenIDs[m.MilestoneID]; dup {
			return nil, false, 0, false
		}
		seenIDs[m.MilestoneID] = struct{}{}

		if m.Seq != expectedSeq {
			return nil, false, 0, false
		}
		if m.Amount <= 0 {
			return nil, false, 0, false
		}
		if m.RequiredProgress < 0 || m.RequiredProgress > 100 || m.RequiredProgress < prevProgress {
			return nil, false, 0, false
		}
		prevProgress = m.RequiredProgress

		docTypes := make([]string, 0, len(m.RequiredDocTypes))
		for _, dt := range m.RequiredDocTypes {
			if !IsValidDocType(dt) {
				return nil, false, 0, false
			}
			docTypes = append(docTypes, dt)
		}

		if total > (1<<63-1)-m.Amount {
			overflow = true
		} else {
			total += m.Amount
		}

		milestones = append(milestones, Milestone{
			ID:               m.MilestoneID,
			Seq:              m.Seq,
			Name:             strings.TrimSpace(m.Name),
			Amount:           m.Amount,
			RequiredProgress: m.RequiredProgress,
			RequiredDocTypes: docTypes,
			Progress:         0,
			ActivePaymentID:  "",
		})
	}

	return milestones, true, total, overflow
}

func applyMilestoneProgressUpdated(state *WorldState, tx blockchain.Transaction) blockchain.Receipt {
	p, err := decodeStrict[MilestoneProgressUpdatedPayload](tx.Payload)
	if err != nil {
		return rejectReceipt(tx.Hash, ErrInvalidPayload)
	}
	if isBlank(p.ProjectID) || isBlank(p.MilestoneID) {
		return rejectReceipt(tx.Hash, ErrInvalidPayload)
	}

	proj, ok := state.Projects[p.ProjectID]
	if !ok {
		return rejectReceipt(tx.Hash, ErrProjectNotFound)
	}

	codes := []string{}
	if proj.Frozen {
		codes = append(codes, ErrProjectFrozen)
	}

	mIdx := findMilestoneIndex(proj.Milestones, p.MilestoneID)
	if mIdx < 0 {
		codes = append(codes, ErrMilestoneNotFound)
	}

	if p.Progress < 0 || p.Progress > 100 {
		codes = append(codes, ErrInvalidProgress)
	} else if mIdx >= 0 && p.Progress < proj.Milestones[mIdx].Progress {
		codes = append(codes, ErrProgressRegression)
	}

	if len(codes) > 0 {
		return rejectReceipt(tx.Hash, codes...)
	}

	proj.Milestones[mIdx].Progress = p.Progress
	return acceptReceipt(tx.Hash, "")
}

func applyDocumentRegistered(state *WorldState, tx blockchain.Transaction, blockTimeMs int64, blockHeight uint64) blockchain.Receipt {
	p, err := decodeStrict[DocumentRegisteredPayload](tx.Payload)
	if err != nil {
		return rejectReceipt(tx.Hash, ErrInvalidPayload)
	}
	if isBlank(p.ProjectID) || isBlank(p.MilestoneID) || isBlank(p.DocType) ||
		isBlank(p.SHA256) || isBlank(p.FileName) || isBlank(p.Mime) || p.SizeBytes <= 0 {
		return rejectReceipt(tx.Hash, ErrInvalidPayload)
	}

	proj, ok := state.Projects[p.ProjectID]
	if !ok {
		return rejectReceipt(tx.Hash, ErrProjectNotFound)
	}

	codes := []string{}
	if findMilestoneIndex(proj.Milestones, p.MilestoneID) < 0 {
		codes = append(codes, ErrMilestoneNotFound)
	}
	if !IsValidDocType(p.DocType) {
		codes = append(codes, ErrInvalidDocType)
	}
	if !blockchain.IsValidHash(p.SHA256) {
		codes = append(codes, ErrInvalidHash)
	} else if state.GetProjectDocument(p.ProjectID, p.SHA256) != nil {
		codes = append(codes, ErrDuplicateDocument)
	}

	if len(codes) > 0 {
		return rejectReceipt(tx.Hash, codes...)
	}

	doc := &Document{
		SHA256:         p.SHA256,
		ProjectID:      p.ProjectID,
		MilestoneID:    p.MilestoneID,
		DocType:        p.DocType,
		FileName:       p.FileName,
		Mime:           p.Mime,
		SizeBytes:      p.SizeBytes,
		TxHash:         tx.Hash,
		BlockHeight:    blockHeight,
		RegisteredAtMs: blockTimeMs,
	}
	if state.ProjectDocuments[p.ProjectID] == nil {
		state.ProjectDocuments[p.ProjectID] = map[string]*Document{}
	}
	state.ProjectDocuments[p.ProjectID][p.SHA256] = doc
	docCopy := *doc
	state.Documents[p.SHA256] = &docCopy

	return acceptReceipt(tx.Hash, "")
}

func applyDisbursementRequested(state *WorldState, tx blockchain.Transaction, blockTimeMs int64, blockHeight uint64) blockchain.Receipt {
	// R00: payload decoding and required fields (stops immediately on failure).
	p, err := decodeStrict[DisbursementRequestedPayload](tx.Payload)
	if err != nil {
		return rejectReceipt(tx.Hash, ErrInvalidPayload)
	}
	if isBlank(p.ProjectID) || isBlank(p.MilestoneID) || isBlank(p.InvoiceNumber) ||
		isBlank(p.Beneficiary.BankCode) || isBlank(p.Beneficiary.AccountNumber) || isBlank(p.Beneficiary.AccountName) {
		return rejectReceipt(tx.Hash, ErrInvalidPayload)
	}

	// R01: project must exist (stops immediately on failure).
	proj, ok := state.Projects[p.ProjectID]
	if !ok {
		return rejectReceipt(tx.Hash, ErrProjectNotFound)
	}

	codes := []string{}

	// R02: project not frozen.
	if proj.Frozen {
		codes = append(codes, ErrProjectFrozen)
	}

	// R03: amount > 0.
	if p.Amount <= 0 {
		codes = append(codes, ErrInvalidAmount)
	}

	// R04: Committed + amount <= BudgetCeiling (overflow safe).
	if p.Amount > 0 && p.Amount > proj.BudgetCeiling-proj.Committed {
		codes = append(codes, ErrBudgetExceeded)
	}

	// R05: beneficiary bank_code and account_number must match registered contractor.
	if strings.TrimSpace(p.Beneficiary.BankCode) != proj.Contractor.BankCode ||
		strings.TrimSpace(p.Beneficiary.AccountNumber) != proj.Contractor.AccountNumber {
		codes = append(codes, ErrBeneficiaryMismatch)
	}

	// R06: invoice_number (trim + uppercase) not used by non-FAILED payment in same project.
	normInvoice := normalizeInvoice(p.InvoiceNumber)
	if hasActiveInvoice(state, p.ProjectID, normInvoice) {
		codes = append(codes, ErrDuplicateInvoice)
	}

	// R07: milestone must exist; if missing, skip R08-R13.
	mIdx := findMilestoneIndex(proj.Milestones, p.MilestoneID)
	if mIdx < 0 {
		codes = append(codes, ErrMilestoneNotFound)
		return rejectReceipt(tx.Hash, codes...)
	}
	ms := &proj.Milestones[mIdx]

	// R08: all earlier milestones (smaller Seq) must have a PAID payment.
	if !priorMilestonesPaid(state, proj, ms.Seq) {
		codes = append(codes, ErrMilestoneOrder)
	}

	// R09: amount <= milestone.Amount.
	if p.Amount > ms.Amount {
		codes = append(codes, ErrMilestoneAmountExceeded)
	}

	// R10: milestone.Progress >= milestone.RequiredProgress.
	if ms.Progress < ms.RequiredProgress {
		codes = append(codes, ErrProgressNotReached)
	}

	// R11 & R12: document_hashes validation and required document types coverage.
	validDocTypes := map[string]bool{}
	unknownFound := false
	for _, h := range p.DocumentHashes {
		doc := state.GetProjectDocument(p.ProjectID, h)
		if doc == nil || doc.MilestoneID != ms.ID {
			unknownFound = true
			continue
		}
		validDocTypes[doc.DocType] = true
	}
	if unknownFound {
		codes = append(codes, ErrDocumentUnknown)
	}

	missingDoc := false
	for _, reqType := range ms.RequiredDocTypes {
		if !validDocTypes[reqType] {
			missingDoc = true
			break
		}
	}
	if missingDoc {
		codes = append(codes, ErrDocumentMissing)
	}

	// R13: milestone has no active non-FAILED payment.
	if ms.ActivePaymentID != "" {
		codes = append(codes, ErrMilestoneAlreadyDisbursed)
	}

	if len(codes) > 0 {
		return rejectReceipt(tx.Hash, codes...)
	}

	payment := &Payment{
		ID:            tx.Hash,
		ProjectID:     p.ProjectID,
		MilestoneID:   ms.ID,
		InvoiceNumber: strings.TrimSpace(p.InvoiceNumber),
		Amount:        p.Amount,
		Beneficiary: Beneficiary{
			BankCode:      strings.TrimSpace(p.Beneficiary.BankCode),
			AccountNumber: strings.TrimSpace(p.Beneficiary.AccountNumber),
			AccountName:   strings.TrimSpace(p.Beneficiary.AccountName),
		},
		Status:           PaymentStatusAuthorized,
		AuthorizedHeight: blockHeight,
		History: []StatusChange{
			{
				Status: PaymentStatusAuthorized,
				TxHash: tx.Hash,
				AtMs:   blockTimeMs,
			},
		},
		CreatedAtMs: blockTimeMs,
		UpdatedAtMs: blockTimeMs,
	}
	state.Payments[payment.ID] = payment
	proj.Committed += p.Amount
	ms.ActivePaymentID = payment.ID

	return acceptReceipt(tx.Hash, blockchain.EventPaymentAuthorized)
}

func applyPaymentStatusRecorded(state *WorldState, tx blockchain.Transaction, blockTimeMs int64) blockchain.Receipt {
	p, err := decodeStrict[PaymentStatusRecordedPayload](tx.Payload)
	if err != nil {
		return rejectReceipt(tx.Hash, ErrInvalidPayload)
	}
	if isBlank(p.PaymentID) || isBlank(p.Status) {
		return rejectReceipt(tx.Hash, ErrInvalidPayload)
	}

	payment, ok := state.Payments[p.PaymentID]
	if !ok {
		return rejectReceipt(tx.Hash, ErrPaymentNotFound)
	}

	if !IsValidPaymentStatus(p.Status) {
		return rejectReceipt(tx.Hash, ErrInvalidStatus)
	}
	if !CanTransitionPaymentStatus(payment.Status, p.Status) {
		return rejectReceipt(tx.Hash, ErrInvalidTransition)
	}

	payment.Status = p.Status
	if p.BankReference != "" {
		payment.BankReference = p.BankReference
	}
	payment.BankMessage = p.BankMessage
	payment.UpdatedAtMs = blockTimeMs
	payment.History = append(payment.History, StatusChange{
		Status:        p.Status,
		TxHash:        tx.Hash,
		BankReference: p.BankReference,
		BankMessage:   p.BankMessage,
		Attempt:       p.Attempt,
		AtMs:          blockTimeMs,
	})

	proj, ok := state.Projects[payment.ProjectID]
	if ok {
		switch p.Status {
		case PaymentStatusPaid:
			proj.Paid += payment.Amount
		case PaymentStatusFailed:
			proj.Committed -= payment.Amount
			mIdx := findMilestoneIndex(proj.Milestones, payment.MilestoneID)
			if mIdx >= 0 && proj.Milestones[mIdx].ActivePaymentID == payment.ID {
				proj.Milestones[mIdx].ActivePaymentID = ""
			}
		}
	}

	return acceptReceipt(tx.Hash, "")
}

func applyProjectFreeze(state *WorldState, tx blockchain.Transaction, freeze bool) blockchain.Receipt {
	p, err := decodeStrict[ProjectFreezePayload](tx.Payload)
	if err != nil {
		return rejectReceipt(tx.Hash, ErrInvalidPayload)
	}
	if isBlank(p.ProjectID) || isBlank(p.Reason) {
		return rejectReceipt(tx.Hash, ErrInvalidPayload)
	}

	codes := []string{}
	if tx.ActorRole != blockchain.RoleAuditor {
		codes = append(codes, ErrForbiddenRole)
	}

	proj, ok := state.Projects[p.ProjectID]
	if !ok {
		codes = append(codes, ErrProjectNotFound)
		return rejectReceipt(tx.Hash, codes...)
	}

	if freeze && proj.Frozen {
		codes = append(codes, ErrAlreadyFrozen)
	}
	if !freeze && !proj.Frozen {
		codes = append(codes, ErrNotFrozen)
	}

	if len(codes) > 0 {
		return rejectReceipt(tx.Hash, codes...)
	}

	proj.Frozen = freeze
	if freeze {
		proj.FreezeReason = strings.TrimSpace(p.Reason)
	} else {
		proj.FreezeReason = ""
	}
	return acceptReceipt(tx.Hash, "")
}

func applyCitizenReportFiled(state *WorldState, tx blockchain.Transaction, blockTimeMs int64, blockHeight uint64) blockchain.Receipt {
	p, err := decodeStrict[CitizenReportFiledPayload](tx.Payload)
	if err != nil {
		return rejectReceipt(tx.Hash, ErrInvalidPayload)
	}
	if isBlank(p.ReportID) || isBlank(p.ProjectID) || isBlank(p.Category) || isBlank(p.ContentHash) {
		return rejectReceipt(tx.Hash, ErrInvalidPayload)
	}

	proj, ok := state.Projects[p.ProjectID]
	if !ok {
		return rejectReceipt(tx.Hash, ErrProjectNotFound)
	}

	codes := []string{}
	if !IsValidReportCategory(p.Category) {
		codes = append(codes, ErrInvalidCategory)
	}
	if !blockchain.IsValidHash(p.ContentHash) || (p.PhotoHash != "" && !blockchain.IsValidHash(p.PhotoHash)) {
		codes = append(codes, ErrInvalidHash)
	}
	if _, exists := state.Reports[p.ReportID]; exists {
		codes = append(codes, ErrDuplicateReport)
	}

	if len(codes) > 0 {
		return rejectReceipt(tx.Hash, codes...)
	}

	state.Reports[p.ReportID] = &Report{
		ID:          p.ReportID,
		ProjectID:   p.ProjectID,
		Category:    p.Category,
		ContentHash: p.ContentHash,
		PhotoHash:   p.PhotoHash,
		TxHash:      tx.Hash,
		BlockHeight: blockHeight,
		FiledAtMs:   blockTimeMs,
	}
	proj.ReportCount[p.Category]++
	return acceptReceipt(tx.Hash, "")
}

func acceptReceipt(txHash, event string) blockchain.Receipt {
	return blockchain.Receipt{
		TxHash: txHash,
		Status: blockchain.ReceiptAccepted,
		Codes:  []string{},
		Event:  event,
	}
}

func rejectReceipt(txHash string, codes ...string) blockchain.Receipt {
	out := make([]string, len(codes))
	copy(out, codes)
	return blockchain.Receipt{
		TxHash: txHash,
		Status: blockchain.ReceiptRejected,
		Codes:  out,
	}
}

func findMilestoneIndex(milestones []Milestone, milestoneID string) int {
	for i := range milestones {
		if milestones[i].ID == milestoneID {
			return i
		}
	}
	return -1
}

func normalizeInvoice(inv string) string {
	return strings.ToUpper(strings.TrimSpace(inv))
}

func hasActiveInvoice(state *WorldState, projectID, normInvoice string) bool {
	for _, pay := range state.Payments {
		if pay.ProjectID == projectID && pay.Status != PaymentStatusFailed && normalizeInvoice(pay.InvoiceNumber) == normInvoice {
			return true
		}
	}
	return false
}

func priorMilestonesPaid(state *WorldState, proj *Project, targetSeq int) bool {
	for _, m := range proj.Milestones {
		if m.Seq >= targetSeq {
			continue
		}
		if m.ActivePaymentID == "" {
			return false
		}
		pay, ok := state.Payments[m.ActivePaymentID]
		if !ok || pay.Status != PaymentStatusPaid {
			return false
		}
	}
	return true
}

func isBlank(s string) bool {
	return strings.TrimSpace(s) == ""
}
