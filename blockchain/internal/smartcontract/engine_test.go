package smartcontract_test

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"golang-blockchain/internal/blockchain"
	"golang-blockchain/internal/smartcontract"
)

func mustMarshal(t *testing.T, v any) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(v)
	require.NoError(t, err)
	return b
}

func makeTx(t *testing.T, txType, role, nonce string, payload any) blockchain.Transaction {
	t.Helper()
	raw := mustMarshal(t, payload)
	tx := blockchain.Transaction{
		ChainID:     "golang-blockchain-dev",
		Type:        txType,
		Signer:      "api-gateway",
		Actor:       "tester",
		ActorRole:   role,
		Nonce:       nonce,
		TimestampMs: 1767225601000,
		Payload:     raw,
	}
	tx.Hash = blockchain.HashTransaction(tx)
	return tx
}

func execCommit(t *testing.T, eng *smartcontract.Engine, blockTime int64, txs ...blockchain.Transaction) []blockchain.Receipt {
	t.Helper()
	receipts, commit, err := eng.Execute(txs, blockTime)
	require.NoError(t, err)
	commit()
	return receipts
}

func baseProjectPayload(projectID string) smartcontract.ProjectCreatedPayload {
	return smartcontract.ProjectCreatedPayload{
		ProjectID:     projectID,
		Code:          "PRJ-001",
		Name:          "Pembangunan Jembatan Desa Sukamaju",
		Agency:        "Dinas PUPR",
		Location:      "Desa Sukamaju",
		FiscalYear:    2026,
		BudgetCeiling: 1500000000,
		Contractor: smartcontract.Contractor{
			Name:          "CV Maju Jaya",
			BankCode:      "002",
			AccountNumber: "1234567000",
			AccountName:   "CV MAJU JAYA",
		},
		Milestones: []smartcontract.MilestoneInput{
			{
				MilestoneID:      "M1",
				Seq:              1,
				Name:             "Pondasi",
				Amount:           450000000,
				RequiredProgress: 30,
				RequiredDocTypes: smartcontract.DefaultRequiredDocTypes(false),
			},
			{
				MilestoneID:      "M2",
				Seq:              2,
				Name:             "Struktur",
				Amount:           600000000,
				RequiredProgress: 70,
				RequiredDocTypes: smartcontract.DefaultRequiredDocTypes(false),
			},
			{
				MilestoneID:      "M3",
				Seq:              3,
				Name:             "Finishing & BAST",
				Amount:           450000000,
				RequiredProgress: 100,
				RequiredDocTypes: smartcontract.DefaultRequiredDocTypes(true),
			},
		},
	}
}

func setupReadyProjectForM1(t *testing.T) (*smartcontract.Engine, []string) {
	t.Helper()
	eng := smartcontract.NewEngine()
	invHash := blockchain.HashBytes([]byte("m1-invoice"))
	repHash := blockchain.HashBytes([]byte("m1-report"))
	phoHash := blockchain.HashBytes([]byte("m1-photo"))

	receipts := execCommit(t, eng, 1000,
		makeTx(t, blockchain.TxProjectCreated, blockchain.RoleAdmin, "n1", baseProjectPayload("p1")),
		makeTx(t, blockchain.TxMilestoneProgressUpdated, blockchain.RoleAdmin, "n2", smartcontract.MilestoneProgressUpdatedPayload{
			ProjectID:   "p1",
			MilestoneID: "M1",
			Progress:    30,
			Note:        "Pondasi 30%",
		}),
		makeTx(t, blockchain.TxDocumentRegistered, blockchain.RoleAdmin, "n3", smartcontract.DocumentRegisteredPayload{
			ProjectID:   "p1",
			MilestoneID: "M1",
			DocType:     smartcontract.DocTypeInvoice,
			SHA256:      invHash,
			FileName:    "inv.pdf",
			Mime:        "application/pdf",
			SizeBytes:   1234,
		}),
		makeTx(t, blockchain.TxDocumentRegistered, blockchain.RoleAdmin, "n4", smartcontract.DocumentRegisteredPayload{
			ProjectID:   "p1",
			MilestoneID: "M1",
			DocType:     smartcontract.DocTypeProgressReport,
			SHA256:      repHash,
			FileName:    "rep.pdf",
			Mime:        "application/pdf",
			SizeBytes:   2345,
		}),
		makeTx(t, blockchain.TxDocumentRegistered, blockchain.RoleAdmin, "n5", smartcontract.DocumentRegisteredPayload{
			ProjectID:   "p1",
			MilestoneID: "M1",
			DocType:     smartcontract.DocTypeProgressPhoto,
			SHA256:      phoHash,
			FileName:    "photo.png",
			Mime:        "image/png",
			SizeBytes:   3456,
		}),
	)
	for i, r := range receipts {
		require.Equal(t, blockchain.ReceiptAccepted, r.Status, "setup tx %d failed: %v", i, r.Codes)
	}
	return eng, []string{invHash, repHash, phoHash}
}

func TestDisbursementRulesR00ToR13(t *testing.T) {
	t.Parallel()

	t.Run("happy path accepted with PAYMENT_AUTHORIZED event", func(t *testing.T) {
		t.Parallel()
		eng, docs := setupReadyProjectForM1(t)
		tx := makeTx(t, blockchain.TxDisbursementRequested, blockchain.RoleAdmin, "d1", smartcontract.DisbursementRequestedPayload{
			ProjectID:      "p1",
			MilestoneID:    "M1",
			Amount:         450000000,
			InvoiceNumber:  "INV/2026/001",
			Beneficiary:    smartcontract.Beneficiary{BankCode: "002", AccountNumber: "1234567000", AccountName: "CV MAJU JAYA"},
			DocumentHashes: docs,
		})
		rec := execCommit(t, eng, 2000, tx)[0]
		assert.Equal(t, blockchain.ReceiptAccepted, rec.Status)
		assert.Empty(t, rec.Codes)
		assert.Equal(t, blockchain.EventPaymentAuthorized, rec.Event)

		snap := eng.Snapshot()
		proj := snap.Projects["p1"]
		assert.Equal(t, int64(450000000), proj.Committed)
		assert.Equal(t, int64(0), proj.Paid)
		assert.Equal(t, tx.Hash, proj.Milestones[0].ActivePaymentID)
		require.Contains(t, snap.Payments, tx.Hash)
		assert.Equal(t, smartcontract.PaymentStatusAuthorized, snap.Payments[tx.Hash].Status)
		assert.Equal(t, uint64(2), snap.Payments[tx.Hash].AuthorizedHeight)
	})

	t.Run("R00 invalid payload and unknown field stops immediately", func(t *testing.T) {
		t.Parallel()
		eng, _ := setupReadyProjectForM1(t)

		badRaw := blockchain.Transaction{
			Type:    blockchain.TxDisbursementRequested,
			Payload: json.RawMessage(`{"project_id":"p1","unknown_field":1}`),
		}
		badRaw.Hash = blockchain.HashTransaction(badRaw)
		rec := eng.Simulate(badRaw, 2000)
		assert.Equal(t, blockchain.ReceiptRejected, rec.Status)
		assert.Equal(t, []string{smartcontract.ErrInvalidPayload}, rec.Codes)

		missingField := makeTx(t, blockchain.TxDisbursementRequested, blockchain.RoleAdmin, "d-r00", smartcontract.DisbursementRequestedPayload{
			ProjectID:   "p1",
			MilestoneID: "M1",
			Amount:      100,
		})
		rec2 := eng.Simulate(missingField, 2000)
		assert.Equal(t, []string{smartcontract.ErrInvalidPayload}, rec2.Codes)
	})

	t.Run("R01 project not found stops immediately", func(t *testing.T) {
		t.Parallel()
		eng, _ := setupReadyProjectForM1(t)
		tx := makeTx(t, blockchain.TxDisbursementRequested, blockchain.RoleAdmin, "d-r01", smartcontract.DisbursementRequestedPayload{
			ProjectID:     "missing",
			MilestoneID:   "M1",
			Amount:        -10,
			InvoiceNumber: "INV-1",
			Beneficiary:   smartcontract.Beneficiary{BankCode: "999", AccountNumber: "000", AccountName: "X"},
		})
		rec := eng.Simulate(tx, 2000)
		assert.Equal(t, []string{smartcontract.ErrProjectNotFound}, rec.Codes)
	})

	t.Run("R02 project frozen", func(t *testing.T) {
		t.Parallel()
		eng, docs := setupReadyProjectForM1(t)
		execCommit(t, eng, 1500, makeTx(t, blockchain.TxProjectFrozen, blockchain.RoleAuditor, "f1", smartcontract.ProjectFreezePayload{
			ProjectID: "p1",
			Reason:    "Audit in progress",
		}))
		tx := makeTx(t, blockchain.TxDisbursementRequested, blockchain.RoleAdmin, "d-r02", smartcontract.DisbursementRequestedPayload{
			ProjectID:      "p1",
			MilestoneID:    "M1",
			Amount:         450000000,
			InvoiceNumber:  "INV-2",
			Beneficiary:    smartcontract.Beneficiary{BankCode: "002", AccountNumber: "1234567000", AccountName: "CV MAJU JAYA"},
			DocumentHashes: docs,
		})
		rec := eng.Simulate(tx, 2000)
		assert.Equal(t, []string{smartcontract.ErrProjectFrozen}, rec.Codes)
	})

	t.Run("R03 invalid amount", func(t *testing.T) {
		t.Parallel()
		eng, docs := setupReadyProjectForM1(t)
		tx := makeTx(t, blockchain.TxDisbursementRequested, blockchain.RoleAdmin, "d-r03", smartcontract.DisbursementRequestedPayload{
			ProjectID:      "p1",
			MilestoneID:    "M1",
			Amount:         0,
			InvoiceNumber:  "INV-3",
			Beneficiary:    smartcontract.Beneficiary{BankCode: "002", AccountNumber: "1234567000", AccountName: "CV MAJU JAYA"},
			DocumentHashes: docs,
		})
		rec := eng.Simulate(tx, 2000)
		assert.Equal(t, []string{smartcontract.ErrInvalidAmount}, rec.Codes)
	})

	t.Run("R04 budget exceeded and R09 milestone amount exceeded", func(t *testing.T) {
		t.Parallel()
		eng, docs := setupReadyProjectForM1(t)
		tx := makeTx(t, blockchain.TxDisbursementRequested, blockchain.RoleAdmin, "d-r04", smartcontract.DisbursementRequestedPayload{
			ProjectID:      "p1",
			MilestoneID:    "M1",
			Amount:         2000000000,
			InvoiceNumber:  "INV-4",
			Beneficiary:    smartcontract.Beneficiary{BankCode: "002", AccountNumber: "1234567000", AccountName: "CV MAJU JAYA"},
			DocumentHashes: docs,
		})
		rec := eng.Simulate(tx, 2000)
		assert.Equal(t, []string{smartcontract.ErrBudgetExceeded, smartcontract.ErrMilestoneAmountExceeded}, rec.Codes)
	})

	t.Run("R05 beneficiary mismatch", func(t *testing.T) {
		t.Parallel()
		eng, docs := setupReadyProjectForM1(t)
		tx := makeTx(t, blockchain.TxDisbursementRequested, blockchain.RoleAdmin, "d-r05", smartcontract.DisbursementRequestedPayload{
			ProjectID:      "p1",
			MilestoneID:    "M1",
			Amount:         450000000,
			InvoiceNumber:  "INV-5",
			Beneficiary:    smartcontract.Beneficiary{BankCode: "002", AccountNumber: "9999999999", AccountName: "OTHER"},
			DocumentHashes: docs,
		})
		rec := eng.Simulate(tx, 2000)
		assert.Equal(t, []string{smartcontract.ErrBeneficiaryMismatch}, rec.Codes)
	})

	t.Run("R06 duplicate invoice and R13 already disbursed, then allowed after FAILED", func(t *testing.T) {
		t.Parallel()
		eng, docs := setupReadyProjectForM1(t)
		first := makeTx(t, blockchain.TxDisbursementRequested, blockchain.RoleAdmin, "d-first", smartcontract.DisbursementRequestedPayload{
			ProjectID:      "p1",
			MilestoneID:    "M1",
			Amount:         450000000,
			InvoiceNumber:  "INV/2026/001",
			Beneficiary:    smartcontract.Beneficiary{BankCode: "002", AccountNumber: "1234567000", AccountName: "CV MAJU JAYA"},
			DocumentHashes: docs,
		})
		require.Equal(t, blockchain.ReceiptAccepted, execCommit(t, eng, 2000, first)[0].Status)

		dup := makeTx(t, blockchain.TxDisbursementRequested, blockchain.RoleAdmin, "d-dup", smartcontract.DisbursementRequestedPayload{
			ProjectID:      "p1",
			MilestoneID:    "M1",
			Amount:         450000000,
			InvoiceNumber:  " inv/2026/001 ",
			Beneficiary:    smartcontract.Beneficiary{BankCode: "002", AccountNumber: "1234567000", AccountName: "CV MAJU JAYA"},
			DocumentHashes: docs,
		})
		rec := eng.Simulate(dup, 2100)
		assert.Equal(t, []string{smartcontract.ErrDuplicateInvoice, smartcontract.ErrMilestoneAlreadyDisbursed}, rec.Codes)

		// Mark payment FAILED -> Committed returns to 0 and retry with same invoice succeeds.
		failTx := makeTx(t, blockchain.TxPaymentStatusRecorded, blockchain.RoleSystem, "p-fail", smartcontract.PaymentStatusRecordedPayload{
			PaymentID:   first.Hash,
			Status:      smartcontract.PaymentStatusFailed,
			BankMessage: "REKENING_TIDAK_VALID",
		})
		require.Equal(t, blockchain.ReceiptAccepted, execCommit(t, eng, 2200, failTx)[0].Status)
		assert.Equal(t, int64(0), eng.Snapshot().Projects["p1"].Committed)
		assert.Empty(t, eng.Snapshot().Projects["p1"].Milestones[0].ActivePaymentID)

		retryRec := execCommit(t, eng, 2300, dup)[0]
		assert.Equal(t, blockchain.ReceiptAccepted, retryRec.Status)
		assert.Equal(t, blockchain.EventPaymentAuthorized, retryRec.Event)
	})

	t.Run("R07 milestone not found skips R08-R13", func(t *testing.T) {
		t.Parallel()
		eng, _ := setupReadyProjectForM1(t)
		tx := makeTx(t, blockchain.TxDisbursementRequested, blockchain.RoleAdmin, "d-r07", smartcontract.DisbursementRequestedPayload{
			ProjectID:      "p1",
			MilestoneID:    "M99",
			Amount:         450000000,
			InvoiceNumber:  "INV-7",
			Beneficiary:    smartcontract.Beneficiary{BankCode: "999", AccountNumber: "000", AccountName: "WRONG"},
			DocumentHashes: []string{"unknown-doc"},
		})
		rec := eng.Simulate(tx, 2000)
		assert.Equal(t, []string{smartcontract.ErrBeneficiaryMismatch, smartcontract.ErrMilestoneNotFound}, rec.Codes)
	})

	t.Run("R08 milestone order, R10 progress not reached, R11 unknown doc, R12 missing doc in exact order", func(t *testing.T) {
		t.Parallel()
		eng, docs := setupReadyProjectForM1(t)
		// Attempt M2 before M1 is PAID, with progress 0 < 70, passing M1's doc hash (wrong milestone -> unknown + missing).
		tx := makeTx(t, blockchain.TxDisbursementRequested, blockchain.RoleAdmin, "d-multi", smartcontract.DisbursementRequestedPayload{
			ProjectID:      "p1",
			MilestoneID:    "M2",
			Amount:         700000000,
			InvoiceNumber:  "INV-M2",
			Beneficiary:    smartcontract.Beneficiary{BankCode: "002", AccountNumber: "1234567000", AccountName: "CV MAJU JAYA"},
			DocumentHashes: []string{docs[0]},
		})
		rec := eng.Simulate(tx, 2000)
		assert.Equal(t, []string{
			smartcontract.ErrMilestoneOrder,
			smartcontract.ErrMilestoneAmountExceeded,
			smartcontract.ErrProgressNotReached,
			smartcontract.ErrDocumentUnknown,
			smartcontract.ErrDocumentMissing,
		}, rec.Codes)
	})
}

func TestOtherTransactionRules(t *testing.T) {
	t.Parallel()

	t.Run("PROJECT_CREATED validation rules", func(t *testing.T) {
		t.Parallel()
		eng := smartcontract.NewEngine()

		valid := baseProjectPayload("p1")
		require.Equal(t, blockchain.ReceiptAccepted, execCommit(t, eng, 1000,
			makeTx(t, blockchain.TxProjectCreated, blockchain.RoleAdmin, "n1", valid),
		)[0].Status)

		// Duplicate project.
		recDup := eng.Simulate(makeTx(t, blockchain.TxProjectCreated, blockchain.RoleAdmin, "n2", valid), 1100)
		assert.Contains(t, recDup.Codes, smartcontract.ErrProjectExists)

		// Bad budget & bad contractor & bad milestone.
		bad := baseProjectPayload("p2")
		bad.BudgetCeiling = 0
		bad.Contractor.AccountNumber = ""
		bad.Milestones = []smartcontract.MilestoneInput{}
		recBad := eng.Simulate(makeTx(t, blockchain.TxProjectCreated, blockchain.RoleAdmin, "n3", bad), 1100)
		assert.Equal(t, []string{
			smartcontract.ErrInvalidBudget,
			smartcontract.ErrInvalidContractor,
			smartcontract.ErrInvalidMilestone,
		}, recBad.Codes)

		// Milestones exceed budget.
		exceed := baseProjectPayload("p3")
		exceed.BudgetCeiling = 100000000
		recExceed := eng.Simulate(makeTx(t, blockchain.TxProjectCreated, blockchain.RoleAdmin, "n4", exceed), 1100)
		assert.Equal(t, []string{smartcontract.ErrMilestonesExceedBudget}, recExceed.Codes)

		// Regressing required progress & invalid doc type & bad seq.
		badMs := baseProjectPayload("p4")
		badMs.Milestones[1].RequiredProgress = 10
		assert.Equal(t, []string{smartcontract.ErrInvalidMilestone},
			eng.Simulate(makeTx(t, blockchain.TxProjectCreated, blockchain.RoleAdmin, "n5", badMs), 1100).Codes)

		badDocType := baseProjectPayload("p5")
		badDocType.Milestones[0].RequiredDocTypes = []string{"BOGUS"}
		assert.Equal(t, []string{smartcontract.ErrInvalidMilestone},
			eng.Simulate(makeTx(t, blockchain.TxProjectCreated, blockchain.RoleAdmin, "n6", badDocType), 1100).Codes)

		badSeq := baseProjectPayload("p6")
		badSeq.Milestones[0].Seq = 2
		assert.Equal(t, []string{smartcontract.ErrInvalidMilestone},
			eng.Simulate(makeTx(t, blockchain.TxProjectCreated, blockchain.RoleAdmin, "n7", badSeq), 1100).Codes)
	})

	t.Run("MILESTONE_PROGRESS_UPDATED rules", func(t *testing.T) {
		t.Parallel()
		eng, _ := setupReadyProjectForM1(t)

		// Regression 20 < 30 rejected.
		recReg := eng.Simulate(makeTx(t, blockchain.TxMilestoneProgressUpdated, blockchain.RoleAdmin, "p-reg", smartcontract.MilestoneProgressUpdatedPayload{
			ProjectID:   "p1",
			MilestoneID: "M1",
			Progress:    20,
		}), 2000)
		assert.Equal(t, []string{smartcontract.ErrProgressRegression}, recReg.Codes)

		// Invalid progress > 100 rejected.
		recInv := eng.Simulate(makeTx(t, blockchain.TxMilestoneProgressUpdated, blockchain.RoleAdmin, "p-inv", smartcontract.MilestoneProgressUpdatedPayload{
			ProjectID:   "p1",
			MilestoneID: "M1",
			Progress:    105,
		}), 2000)
		assert.Equal(t, []string{smartcontract.ErrInvalidProgress}, recInv.Codes)

		// Unknown milestone rejected.
		recMs := eng.Simulate(makeTx(t, blockchain.TxMilestoneProgressUpdated, blockchain.RoleAdmin, "p-ms", smartcontract.MilestoneProgressUpdatedPayload{
			ProjectID:   "p1",
			MilestoneID: "NOPE",
			Progress:    50,
		}), 2000)
		assert.Equal(t, []string{smartcontract.ErrMilestoneNotFound}, recMs.Codes)
	})

	t.Run("DOCUMENT_REGISTERED rules", func(t *testing.T) {
		t.Parallel()
		eng, docs := setupReadyProjectForM1(t)

		// Duplicate hash in same project rejected.
		recDup := eng.Simulate(makeTx(t, blockchain.TxDocumentRegistered, blockchain.RoleAdmin, "doc-dup", smartcontract.DocumentRegisteredPayload{
			ProjectID:   "p1",
			MilestoneID: "M1",
			DocType:     smartcontract.DocTypeInvoice,
			SHA256:      docs[0],
			FileName:    "dup.pdf",
			Mime:        "application/pdf",
			SizeBytes:   100,
		}), 2000)
		assert.Equal(t, []string{smartcontract.ErrDuplicateDocument}, recDup.Codes)

		// Invalid doc type + invalid hash + missing milestone.
		recBad := eng.Simulate(makeTx(t, blockchain.TxDocumentRegistered, blockchain.RoleAdmin, "doc-bad", smartcontract.DocumentRegisteredPayload{
			ProjectID:   "p1",
			MilestoneID: "M99",
			DocType:     "INVALID",
			SHA256:      "not-a-hash",
			FileName:    "bad.pdf",
			Mime:        "application/pdf",
			SizeBytes:   100,
		}), 2000)
		assert.Equal(t, []string{
			smartcontract.ErrMilestoneNotFound,
			smartcontract.ErrInvalidDocType,
			smartcontract.ErrInvalidHash,
		}, recBad.Codes)
	})

	t.Run("PROJECT_FROZEN, PROJECT_UNFROZEN, and CITIZEN_REPORT_FILED on frozen project", func(t *testing.T) {
		t.Parallel()
		eng, _ := setupReadyProjectForM1(t)

		// Admin cannot freeze.
		recRole := eng.Simulate(makeTx(t, blockchain.TxProjectFrozen, blockchain.RoleAdmin, "f-admin", smartcontract.ProjectFreezePayload{
			ProjectID: "p1",
			Reason:    "nope",
		}), 2000)
		assert.Equal(t, []string{smartcontract.ErrForbiddenRole}, recRole.Codes)

		// Unfreeze when not frozen rejected.
		recNotFrozen := eng.Simulate(makeTx(t, blockchain.TxProjectUnfrozen, blockchain.RoleAuditor, "uf-0", smartcontract.ProjectFreezePayload{
			ProjectID: "p1",
			Reason:    "not frozen",
		}), 2000)
		assert.Equal(t, []string{smartcontract.ErrNotFrozen}, recNotFrozen.Codes)

		// Auditor freezes.
		require.Equal(t, blockchain.ReceiptAccepted, execCommit(t, eng, 2000,
			makeTx(t, blockchain.TxProjectFrozen, blockchain.RoleAuditor, "f-aud", smartcontract.ProjectFreezePayload{
				ProjectID: "p1",
				Reason:    "Audit",
			}),
		)[0].Status)

		// Double freeze rejected.
		assert.Equal(t, []string{smartcontract.ErrAlreadyFrozen}, execCommit(t, eng, 2100,
			makeTx(t, blockchain.TxProjectFrozen, blockchain.RoleAuditor, "f-aud2", smartcontract.ProjectFreezePayload{
				ProjectID: "p1",
				Reason:    "Again",
			}),
		)[0].Codes)

		// Citizen report STILL accepted on frozen project.
		repHash := blockchain.HashBytes([]byte("citizen-report-content"))
		repTx := makeTx(t, blockchain.TxCitizenReportFiled, blockchain.RolePublic, "rep-1", smartcontract.CitizenReportFiledPayload{
			ReportID:    "r-1",
			ProjectID:   "p1",
			Category:    smartcontract.ReportCategoryQuality,
			ContentHash: repHash,
		})
		require.Equal(t, blockchain.ReceiptAccepted, execCommit(t, eng, 2200, repTx)[0].Status)
		assert.Equal(t, 1, eng.Snapshot().Projects["p1"].ReportCount[smartcontract.ReportCategoryQuality])

		// Duplicate report rejected.
		assert.Equal(t, []string{smartcontract.ErrDuplicateReport}, execCommit(t, eng, 2300,
			makeTx(t, blockchain.TxCitizenReportFiled, blockchain.RolePublic, "rep-2", smartcontract.CitizenReportFiledPayload{
				ReportID:    "r-1",
				ProjectID:   "p1",
				Category:    smartcontract.ReportCategoryQuality,
				ContentHash: repHash,
			}),
		)[0].Codes)

		// Invalid category & hash rejected.
		assert.Equal(t, []string{smartcontract.ErrInvalidCategory, smartcontract.ErrInvalidHash},
			eng.Simulate(makeTx(t, blockchain.TxCitizenReportFiled, blockchain.RolePublic, "rep-3", smartcontract.CitizenReportFiledPayload{
				ReportID:    "r-2",
				ProjectID:   "p1",
				Category:    "BOGUS",
				ContentHash: "short",
			}), 2400).Codes)

		// Auditor unfreezes.
		require.Equal(t, blockchain.ReceiptAccepted, execCommit(t, eng, 2500,
			makeTx(t, blockchain.TxProjectUnfrozen, blockchain.RoleAuditor, "uf-1", smartcontract.ProjectFreezePayload{
				ProjectID: "p1",
				Reason:    "Cleared",
			}),
		)[0].Status)
		assert.False(t, eng.Snapshot().Projects["p1"].Frozen)
	})
}

func TestPaymentStateMachineAllTransitions(t *testing.T) {
	t.Parallel()

	statuses := []string{
		smartcontract.PaymentStatusAuthorized,
		smartcontract.PaymentStatusPending,
		smartcontract.PaymentStatusUnknown,
		smartcontract.PaymentStatusPaid,
		smartcontract.PaymentStatusFailed,
	}
	allowed := map[string]map[string]bool{
		smartcontract.PaymentStatusAuthorized: {
			smartcontract.PaymentStatusPending: true,
			smartcontract.PaymentStatusUnknown: true,
			smartcontract.PaymentStatusPaid:    true,
			smartcontract.PaymentStatusFailed:  true,
		},
		smartcontract.PaymentStatusPending: {
			smartcontract.PaymentStatusUnknown: true,
			smartcontract.PaymentStatusPaid:    true,
			smartcontract.PaymentStatusFailed:  true,
		},
		smartcontract.PaymentStatusUnknown: {
			smartcontract.PaymentStatusPending: true,
			smartcontract.PaymentStatusPaid:    true,
			smartcontract.PaymentStatusFailed:  true,
		},
		smartcontract.PaymentStatusPaid:   {},
		smartcontract.PaymentStatusFailed: {},
	}

	for _, from := range statuses {
		for _, to := range statuses {
			t.Run(from+"_to_"+to, func(t *testing.T) {
				t.Parallel()
				want := allowed[from][to]
				assert.Equal(t, want, smartcontract.CanTransitionPaymentStatus(from, to))

				// Verify via Engine execution.
				eng, docs := setupReadyProjectForM1(t)
				disb := makeTx(t, blockchain.TxDisbursementRequested, blockchain.RoleAdmin, "d-sm", smartcontract.DisbursementRequestedPayload{
					ProjectID:      "p1",
					MilestoneID:    "M1",
					Amount:         450000000,
					InvoiceNumber:  "INV-SM",
					Beneficiary:    smartcontract.Beneficiary{BankCode: "002", AccountNumber: "1234567000", AccountName: "CV MAJU JAYA"},
					DocumentHashes: docs,
				})
				require.Equal(t, blockchain.ReceiptAccepted, execCommit(t, eng, 2000, disb)[0].Status)

				if from != smartcontract.PaymentStatusAuthorized {
					prep := makeTx(t, blockchain.TxPaymentStatusRecorded, blockchain.RoleSystem, "p-prep", smartcontract.PaymentStatusRecordedPayload{
						PaymentID: disb.Hash,
						Status:    from,
					})
					require.Equal(t, blockchain.ReceiptAccepted, execCommit(t, eng, 2100, prep)[0].Status)
				}

				transTx := makeTx(t, blockchain.TxPaymentStatusRecorded, blockchain.RoleSystem, "p-tr", smartcontract.PaymentStatusRecordedPayload{
					PaymentID:     disb.Hash,
					Status:        to,
					BankReference: "MB-1",
				})
				rec := execCommit(t, eng, 2200, transTx)[0]
				if want {
					assert.Equal(t, blockchain.ReceiptAccepted, rec.Status)
					assert.Equal(t, to, eng.Snapshot().Payments[disb.Hash].Status)
				} else {
					assert.Equal(t, blockchain.ReceiptRejected, rec.Status)
					assert.Equal(t, []string{smartcontract.ErrInvalidTransition}, rec.Codes)
				}
			})
		}
	}

	// Unknown payment & invalid status checks.
	eng := smartcontract.NewEngine()
	assert.Equal(t, []string{smartcontract.ErrPaymentNotFound}, eng.Simulate(
		makeTx(t, blockchain.TxPaymentStatusRecorded, blockchain.RoleSystem, "p-404", smartcontract.PaymentStatusRecordedPayload{
			PaymentID: "missing",
			Status:    smartcontract.PaymentStatusPaid,
		}), 1000).Codes)

	eng2, docs2 := setupReadyProjectForM1(t)
	disb2 := makeTx(t, blockchain.TxDisbursementRequested, blockchain.RoleAdmin, "d-invst", smartcontract.DisbursementRequestedPayload{
		ProjectID:      "p1",
		MilestoneID:    "M1",
		Amount:         450000000,
		InvoiceNumber:  "INV-ST",
		Beneficiary:    smartcontract.Beneficiary{BankCode: "002", AccountNumber: "1234567000", AccountName: "CV MAJU JAYA"},
		DocumentHashes: docs2,
	})
	execCommit(t, eng2, 2000, disb2)
	assert.Equal(t, []string{smartcontract.ErrInvalidStatus}, eng2.Simulate(
		makeTx(t, blockchain.TxPaymentStatusRecorded, blockchain.RoleSystem, "p-badst", smartcontract.PaymentStatusRecordedPayload{
			PaymentID: disb2.Hash,
			Status:    "SETTLED_BOGUS",
		}), 2100).Codes)
}

func TestDeterminismReplayAndCloneIsolation(t *testing.T) {
	t.Parallel()

	invHash := blockchain.HashBytes([]byte("det-inv"))
	repHash := blockchain.HashBytes([]byte("det-rep"))
	phoHash := blockchain.HashBytes([]byte("det-pho"))

	blocks := [][]blockchain.Transaction{
		{
			makeTx(t, blockchain.TxProjectCreated, blockchain.RoleAdmin, "b1-1", baseProjectPayload("p1")),
			makeTx(t, blockchain.TxMilestoneProgressUpdated, blockchain.RoleAdmin, "b1-2", smartcontract.MilestoneProgressUpdatedPayload{
				ProjectID: "p1", MilestoneID: "M1", Progress: 30,
			}),
		},
		{
			makeTx(t, blockchain.TxDocumentRegistered, blockchain.RoleAdmin, "b2-1", smartcontract.DocumentRegisteredPayload{
				ProjectID: "p1", MilestoneID: "M1", DocType: smartcontract.DocTypeInvoice, SHA256: invHash, FileName: "i.pdf", Mime: "application/pdf", SizeBytes: 10,
			}),
			makeTx(t, blockchain.TxDocumentRegistered, blockchain.RoleAdmin, "b2-2", smartcontract.DocumentRegisteredPayload{
				ProjectID: "p1", MilestoneID: "M1", DocType: smartcontract.DocTypeProgressReport, SHA256: repHash, FileName: "r.pdf", Mime: "application/pdf", SizeBytes: 10,
			}),
			makeTx(t, blockchain.TxDocumentRegistered, blockchain.RoleAdmin, "b2-3", smartcontract.DocumentRegisteredPayload{
				ProjectID: "p1", MilestoneID: "M1", DocType: smartcontract.DocTypeProgressPhoto, SHA256: phoHash, FileName: "p.png", Mime: "image/png", SizeBytes: 10,
			}),
		},
	}

	disb := makeTx(t, blockchain.TxDisbursementRequested, blockchain.RoleAdmin, "b3-1", smartcontract.DisbursementRequestedPayload{
		ProjectID:      "p1",
		MilestoneID:    "M1",
		Amount:         450000000,
		InvoiceNumber:  "INV-DET",
		Beneficiary:    smartcontract.Beneficiary{BankCode: "002", AccountNumber: "1234567000", AccountName: "CV MAJU JAYA"},
		DocumentHashes: []string{invHash, repHash, phoHash},
	})
	payPaid := makeTx(t, blockchain.TxPaymentStatusRecorded, blockchain.RoleSystem, "b4-1", smartcontract.PaymentStatusRecordedPayload{
		PaymentID: disb.Hash, Status: smartcontract.PaymentStatusPaid, BankReference: "MB-99",
	})
	blocks = append(blocks, []blockchain.Transaction{disb}, []blockchain.Transaction{payPaid})

	eng1 := smartcontract.NewEngine()
	eng2 := smartcontract.NewEngine()

	for i, txs := range blocks {
		ts := int64(1000 + i*1000)
		r1 := execCommit(t, eng1, ts, txs...)
		r2 := execCommit(t, eng2, ts, txs...)

		root1, err := blockchain.ComputeReceiptRoot(r1)
		require.NoError(t, err)
		root2, err := blockchain.ComputeReceiptRoot(r2)
		require.NoError(t, err)
		assert.Equal(t, root1, root2)
	}

	assert.Equal(t, eng1.Snapshot(), eng2.Snapshot())

	// Clone deep-copy isolation check.
	orig := eng1.Snapshot()
	cloned := orig.Clone()
	cloned.Projects["p1"].Committed = 999
	cloned.Projects["p1"].Milestones[0].Progress = 99
	cloned.Projects["p1"].Milestones[0].RequiredDocTypes[0] = "MUTATED"
	cloned.Projects["p1"].ReportCount["QUALITY"] = 42
	cloned.Payments[disb.Hash].Status = smartcontract.PaymentStatusFailed
	cloned.Payments[disb.Hash].History[0].Status = "MUTATED"
	cloned.Documents[invHash].FileName = "mutated.pdf"
	cloned.ProjectDocuments["p1"][invHash].FileName = "mutated.pdf"

	assert.Equal(t, int64(450000000), orig.Projects["p1"].Committed)
	assert.Equal(t, 30, orig.Projects["p1"].Milestones[0].Progress)
	assert.Equal(t, smartcontract.DocTypeInvoice, orig.Projects["p1"].Milestones[0].RequiredDocTypes[0])
	assert.Equal(t, 0, orig.Projects["p1"].ReportCount["QUALITY"])
	assert.Equal(t, smartcontract.PaymentStatusPaid, orig.Payments[disb.Hash].Status)
	assert.Equal(t, smartcontract.PaymentStatusAuthorized, orig.Payments[disb.Hash].History[0].Status)
	assert.Equal(t, "i.pdf", orig.Documents[invHash].FileName)
	assert.Equal(t, "i.pdf", orig.ProjectDocuments["p1"][invHash].FileName)
}

func TestPropertyInvariants1000RandomTransactions(t *testing.T) {
	t.Parallel()

	rng := rand.New(rand.NewPCG(42, 1337))
	eng := smartcontract.NewEngine()

	projectIDs := []string{"p1", "p2", "p3"}
	milestoneIDs := []string{"M1", "M2", "M3"}
	docTypes := []string{
		smartcontract.DocTypeInvoice,
		smartcontract.DocTypeProgressReport,
		smartcontract.DocTypeProgressPhoto,
		smartcontract.DocTypeBAST,
	}
	paymentStatuses := []string{
		smartcontract.PaymentStatusPending,
		smartcontract.PaymentStatusUnknown,
		smartcontract.PaymentStatusPaid,
		smartcontract.PaymentStatusFailed,
	}

	// Seed 3 projects.
	for i, pid := range projectIDs {
		execCommit(t, eng, int64(1000+i),
			makeTx(t, blockchain.TxProjectCreated, blockchain.RoleAdmin, fmt.Sprintf("init-%d", i), baseProjectPayload(pid)),
		)
	}

	knownDocs := map[string][]string{}
	knownPayments := []string{}

	for step := range 1000 {
		pid := projectIDs[rng.IntN(len(projectIDs))]
		mid := milestoneIDs[rng.IntN(len(milestoneIDs))]
		nonce := fmt.Sprintf("rand-%d", step)
		blockTime := int64(2000 + step*10)

		var tx blockchain.Transaction
		switch rng.IntN(6) {
		case 0: // progress update
			tx = makeTx(t, blockchain.TxMilestoneProgressUpdated, blockchain.RoleAdmin, nonce, smartcontract.MilestoneProgressUpdatedPayload{
				ProjectID:   pid,
				MilestoneID: mid,
				Progress:    rng.IntN(111) - 5,
			})
		case 1: // document register
			dt := docTypes[rng.IntN(len(docTypes))]
			h := blockchain.HashBytes([]byte(fmt.Sprintf("%s-%s-%s-%d", pid, mid, dt, step)))
			tx = makeTx(t, blockchain.TxDocumentRegistered, blockchain.RoleAdmin, nonce, smartcontract.DocumentRegisteredPayload{
				ProjectID:   pid,
				MilestoneID: mid,
				DocType:     dt,
				SHA256:      h,
				FileName:    "doc.pdf",
				Mime:        "application/pdf",
				SizeBytes:   512,
			})
			rec := execCommit(t, eng, blockTime, tx)[0]
			if rec.Status == blockchain.ReceiptAccepted {
				key := pid + ":" + mid
				knownDocs[key] = append(knownDocs[key], h)
			}
			assertWorldInvariants(t, eng.Snapshot())
			continue
		case 2: // disbursement request
			key := pid + ":" + mid
			docs := knownDocs[key]
			amount := int64((rng.IntN(7) + 1) * 100_000_000)
			if rng.IntN(5) == 0 {
				amount = 450_000_000
			}
			tx = makeTx(t, blockchain.TxDisbursementRequested, blockchain.RoleAdmin, nonce, smartcontract.DisbursementRequestedPayload{
				ProjectID:      pid,
				MilestoneID:    mid,
				Amount:         amount,
				InvoiceNumber:  fmt.Sprintf("INV-%s-%d", pid, rng.IntN(30)),
				Beneficiary:    smartcontract.Beneficiary{BankCode: "002", AccountNumber: "1234567000", AccountName: "CV MAJU JAYA"},
				DocumentHashes: docs,
			})
			rec := execCommit(t, eng, blockTime, tx)[0]
			if rec.Status == blockchain.ReceiptAccepted {
				knownPayments = append(knownPayments, tx.Hash)
			}
			assertWorldInvariants(t, eng.Snapshot())
			continue
		case 3: // payment status transition
			if len(knownPayments) == 0 {
				continue
			}
			payID := knownPayments[rng.IntN(len(knownPayments))]
			tx = makeTx(t, blockchain.TxPaymentStatusRecorded, blockchain.RoleSystem, nonce, smartcontract.PaymentStatusRecordedPayload{
				PaymentID: payID,
				Status:    paymentStatuses[rng.IntN(len(paymentStatuses))],
			})
		case 4: // freeze or unfreeze
			txType := blockchain.TxProjectFrozen
			if rng.IntN(2) == 0 {
				txType = blockchain.TxProjectUnfrozen
			}
			tx = makeTx(t, txType, blockchain.RoleAuditor, nonce, smartcontract.ProjectFreezePayload{
				ProjectID: pid,
				Reason:    "random audit",
			})
		case 5: // citizen report
			tx = makeTx(t, blockchain.TxCitizenReportFiled, blockchain.RolePublic, nonce, smartcontract.CitizenReportFiledPayload{
				ReportID:    fmt.Sprintf("rep-%d", step),
				ProjectID:   pid,
				Category:    smartcontract.ReportCategoryQuality,
				ContentHash: blockchain.HashBytes([]byte(nonce)),
			})
		}

		execCommit(t, eng, blockTime, tx)
		assertWorldInvariants(t, eng.Snapshot())
	}
}

func assertWorldInvariants(t *testing.T, state *smartcontract.WorldState) {
	t.Helper()

	activePerMilestone := map[string]int{}
	committedPerProject := map[string]int64{}
	paidPerProject := map[string]int64{}

	for _, pay := range state.Payments {
		if pay.Status != smartcontract.PaymentStatusFailed {
			activePerMilestone[pay.ProjectID+":"+pay.MilestoneID]++
			committedPerProject[pay.ProjectID] += pay.Amount
		}
		if pay.Status == smartcontract.PaymentStatusPaid {
			paidPerProject[pay.ProjectID] += pay.Amount
		}
	}

	for pid, proj := range state.Projects {
		// Invariant #7: 0 <= Paid <= Committed <= BudgetCeiling
		require.GreaterOrEqual(t, proj.Paid, int64(0), "project %s Paid < 0", pid)
		require.LessOrEqual(t, proj.Paid, proj.Committed, "project %s Paid > Committed", pid)
		require.LessOrEqual(t, proj.Committed, proj.BudgetCeiling, "project %s Committed > BudgetCeiling", pid)
		require.Equal(t, committedPerProject[pid], proj.Committed, "project %s Committed drift", pid)
		require.Equal(t, paidPerProject[pid], proj.Paid, "project %s Paid drift", pid)

		// Invariant #8: at most one active non-FAILED payment per milestone
		for _, m := range proj.Milestones {
			count := activePerMilestone[pid+":"+m.ID]
			require.LessOrEqual(t, count, 1, "project %s milestone %s has %d active payments", pid, m.ID, count)
			if count == 0 {
				require.Empty(t, m.ActivePaymentID)
			} else {
				require.NotEmpty(t, m.ActivePaymentID)
				activePay := state.Payments[m.ActivePaymentID]
				require.NotNil(t, activePay)
				require.NotEqual(t, smartcontract.PaymentStatusFailed, activePay.Status)
			}
		}
	}
}
