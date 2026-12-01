package payment_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"golang-blockchain/internal/blockchain"
	"golang-blockchain/internal/payment"
	"golang-blockchain/internal/payment/mockbank"
	"golang-blockchain/internal/smartcontract"
)

type fakePaymentNode struct {
	mu          sync.Mutex
	eng         *smartcontract.Engine
	submitted   []blockchain.Transaction
	dropSubmits bool
}

func newFakePaymentNode(t *testing.T, acctNumber string, frozen bool) (*fakePaymentNode, string) {
	t.Helper()
	eng := smartcontract.NewEngine()
	invHash := blockchain.HashBytes([]byte("inv"))
	repHash := blockchain.HashBytes([]byte("rep"))
	phoHash := blockchain.HashBytes([]byte("pho"))

	exec := func(txType, role, nonce string, payload any) string {
		raw, err := json.Marshal(payload)
		require.NoError(t, err)
		tx := blockchain.Transaction{
			ChainID:     "golang-blockchain-dev",
			Type:        txType,
			Signer:      "api-gateway",
			Actor:       "admin",
			ActorRole:   role,
			Nonce:       nonce,
			TimestampMs: 1000,
			Payload:     raw,
		}
		tx.Hash = blockchain.HashTransaction(tx)
		receipts, commit, err := eng.Execute([]blockchain.Transaction{tx}, 1000)
		require.NoError(t, err)
		require.Equal(t, blockchain.ReceiptAccepted, receipts[0].Status, "setup %s failed: %v", txType, receipts[0].Codes)
		commit()
		return tx.Hash
	}

	exec(blockchain.TxProjectCreated, blockchain.RoleAdmin, "n1", smartcontract.ProjectCreatedPayload{
		ProjectID:     "p1",
		Code:          "PRJ-1",
		Name:          "Jembatan Test",
		Agency:        "PUPR",
		Location:      "Desa",
		FiscalYear:    2026,
		BudgetCeiling: 1000000000,
		Contractor: smartcontract.Contractor{
			Name:          "CV Test",
			BankCode:      "002",
			AccountNumber: acctNumber,
			AccountName:   "CV TEST",
		},
		Milestones: []smartcontract.MilestoneInput{
			{
				MilestoneID:      "M1",
				Seq:              1,
				Name:             "Termin 1",
				Amount:           450000000,
				RequiredProgress: 30,
				RequiredDocTypes: smartcontract.DefaultRequiredDocTypes(false),
			},
		},
	})
	exec(blockchain.TxMilestoneProgressUpdated, blockchain.RoleAdmin, "n2", smartcontract.MilestoneProgressUpdatedPayload{
		ProjectID: "p1", MilestoneID: "M1", Progress: 30,
	})
	exec(blockchain.TxDocumentRegistered, blockchain.RoleAdmin, "n3", smartcontract.DocumentRegisteredPayload{
		ProjectID: "p1", MilestoneID: "M1", DocType: smartcontract.DocTypeInvoice, SHA256: invHash, FileName: "i.pdf", Mime: "application/pdf", SizeBytes: 10,
	})
	exec(blockchain.TxDocumentRegistered, blockchain.RoleAdmin, "n4", smartcontract.DocumentRegisteredPayload{
		ProjectID: "p1", MilestoneID: "M1", DocType: smartcontract.DocTypeProgressReport, SHA256: repHash, FileName: "r.pdf", Mime: "application/pdf", SizeBytes: 10,
	})
	exec(blockchain.TxDocumentRegistered, blockchain.RoleAdmin, "n5", smartcontract.DocumentRegisteredPayload{
		ProjectID: "p1", MilestoneID: "M1", DocType: smartcontract.DocTypeProgressPhoto, SHA256: phoHash, FileName: "p.png", Mime: "image/png", SizeBytes: 10,
	})
	payID := exec(blockchain.TxDisbursementRequested, blockchain.RoleAdmin, "n6", smartcontract.DisbursementRequestedPayload{
		ProjectID:      "p1",
		MilestoneID:    "M1",
		Amount:         450000000,
		InvoiceNumber:  "INV-1",
		Beneficiary:    smartcontract.Beneficiary{BankCode: "002", AccountNumber: acctNumber, AccountName: "CV TEST"},
		DocumentHashes: []string{invHash, repHash, phoHash},
	})
	if frozen {
		exec(blockchain.TxProjectFrozen, blockchain.RoleAuditor, "n7", smartcontract.ProjectFreezePayload{
			ProjectID: "p1", Reason: "Audit freeze",
		})
	}

	return &fakePaymentNode{eng: eng, submitted: []blockchain.Transaction{}}, payID
}

func (n *fakePaymentNode) ListPayments(_ context.Context, statusFilter, _ string) ([]*smartcontract.Payment, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	snap := n.eng.Snapshot()
	out := []*smartcontract.Payment{}
	for _, p := range snap.Payments {
		if statusFilter == "" ||
			statusFilter == p.Status ||
			(statusFilter == "PENDING,UNKNOWN" && (p.Status == "PENDING" || p.Status == "UNKNOWN")) {
			out = append(out, p)
		}
	}
	return out, nil
}

func (n *fakePaymentNode) GetProject(_ context.Context, id string) (*smartcontract.Project, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.eng.Snapshot().Projects[id], nil
}

func (n *fakePaymentNode) SubmitTx(_ context.Context, tx blockchain.Transaction) (string, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.dropSubmits {
		return "", assert.AnError
	}
	n.submitted = append(n.submitted, tx)
	_, commit, err := n.eng.Execute([]blockchain.Transaction{tx}, time.Now().UnixMilli())
	if err != nil {
		return "", err
	}
	commit()
	return tx.Hash, nil
}

func (n *fakePaymentNode) paymentStatus(payID string) string {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.eng.Snapshot().Payments[payID].Status
}

func newTestOrchestrator(nodes payment.NodeClient, bank payment.BankAdapter) *payment.Orchestrator {
	_, priv := blockchain.DeterministicKeyPair("golang-blockchain-dev", "payment-orchestrator")
	return payment.NewOrchestrator(payment.OrchestratorOptions{
		ChainID:           "golang-blockchain-dev",
		SignerID:          "payment-orchestrator",
		SignerPrivKey:     priv,
		Nodes:             nodes,
		Bank:              bank,
		Logger:            slog.New(slog.NewTextHandler(io.Discard, nil)),
		BankTimeout:       100 * time.Millisecond,
		MaxRetries:        3,
		RetryBaseDelay:    5 * time.Millisecond,
		PollInterval:      20 * time.Millisecond,
		ReconcileInterval: 20 * time.Millisecond,
	})
}

func TestOrchestratorOutcomes(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	t.Run("PAID happy path", func(t *testing.T) {
		t.Parallel()
		node, payID := newFakePaymentNode(t, "1234567000", false)
		bank := payment.NewFakeBank()
		orch := newTestOrchestrator(node, bank)

		orch.PollAuthorizedOnce(ctx)
		assert.Equal(t, smartcontract.PaymentStatusPaid, node.paymentStatus(payID))
		assert.Equal(t, 1, bank.TransferCount())
	})

	t.Run("FAILED bank rejection", func(t *testing.T) {
		t.Parallel()
		node, payID := newFakePaymentNode(t, "9876543111", false)
		bank := payment.NewFakeBank()
		bank.SetBehavior("9876543111", func(_ int, req payment.TransferRequest) (payment.TransferResult, error) {
			return payment.TransferResult{ReferenceID: req.ReferenceID, Status: "FAILED", Message: "REKENING_TIDAK_VALID"}, nil
		})
		orch := newTestOrchestrator(node, bank)

		orch.PollAuthorizedOnce(ctx)
		assert.Equal(t, smartcontract.PaymentStatusFailed, node.paymentStatus(payID))
		assert.Equal(t, int64(0), node.eng.Snapshot().Projects["p1"].Committed)
	})

	t.Run("HTTP 400 from bank -> FAILED without retry", func(t *testing.T) {
		t.Parallel()
		node, payID := newFakePaymentNode(t, "1234567400", false)
		bank := payment.NewFakeBank()
		bank.SetBehavior("1234567400", func(_ int, _ payment.TransferRequest) (payment.TransferResult, error) {
			return payment.TransferResult{}, &payment.BankHTTPError{StatusCode: http.StatusBadRequest, Message: "INVALID_ACCOUNT"}
		})
		orch := newTestOrchestrator(node, bank)

		orch.PollAuthorizedOnce(ctx)
		assert.Equal(t, smartcontract.PaymentStatusFailed, node.paymentStatus(payID))
		assert.Equal(t, 1, bank.Attempts(payID))
	})

	t.Run("HTTP 401 from bank -> not recorded on chain", func(t *testing.T) {
		t.Parallel()
		node, payID := newFakePaymentNode(t, "1234567401", false)
		bank := payment.NewFakeBank()
		bank.SetBehavior("1234567401", func(_ int, _ payment.TransferRequest) (payment.TransferResult, error) {
			return payment.TransferResult{}, &payment.BankHTTPError{StatusCode: http.StatusUnauthorized, Message: "BAD_KEY"}
		})
		orch := newTestOrchestrator(node, bank)

		orch.PollAuthorizedOnce(ctx)
		assert.Equal(t, smartcontract.PaymentStatusAuthorized, node.paymentStatus(payID))
		assert.Equal(t, 1, bank.Attempts(payID))
	})

	t.Run("HTTP 409 conflict -> UNKNOWN without retry", func(t *testing.T) {
		t.Parallel()
		node, payID := newFakePaymentNode(t, "1234567409", false)
		bank := payment.NewFakeBank()
		bank.SetBehavior("1234567409", func(_ int, _ payment.TransferRequest) (payment.TransferResult, error) {
			return payment.TransferResult{}, &payment.BankHTTPError{StatusCode: http.StatusConflict, Message: "CONFLICT"}
		})
		orch := newTestOrchestrator(node, bank)

		orch.PollAuthorizedOnce(ctx)
		assert.Equal(t, smartcontract.PaymentStatusUnknown, node.paymentStatus(payID))
		assert.Equal(t, 1, bank.Attempts(payID))
	})

	t.Run("PENDING -> PAID via reconciliation", func(t *testing.T) {
		t.Parallel()
		node, payID := newFakePaymentNode(t, "5556667222", false)
		bank := payment.NewFakeBank()
		bank.SetBehavior("5556667222", func(_ int, req payment.TransferRequest) (payment.TransferResult, error) {
			return payment.TransferResult{ReferenceID: req.ReferenceID, Status: "PENDING", Message: "IN_PROGRESS"}, nil
		})
		orch := newTestOrchestrator(node, bank)

		orch.PollAuthorizedOnce(ctx)
		assert.Equal(t, smartcontract.PaymentStatusPending, node.paymentStatus(payID))

		// Bank later settles transfer on inquiry.
		bank.SetInquiryHook(func(refID string, stored payment.TransferResult, _ bool) (payment.TransferResult, error) {
			stored.Status = "PAID"
			stored.Message = "SETTLED"
			return stored, nil
		})
		orch.ReconcileOnce(ctx)
		assert.Equal(t, smartcontract.PaymentStatusPaid, node.paymentStatus(payID))
	})

	t.Run("timeout -> UNKNOWN (never FAILED) -> PAID via inquiry", func(t *testing.T) {
		t.Parallel()
		node, payID := newFakePaymentNode(t, "1112223333", false)
		bank := payment.NewFakeBank()
		bank.SetBehavior("1112223333", func(attempt int, req payment.TransferRequest) (payment.TransferResult, error) {
			if attempt == 1 {
				// Simulate bank actually settled transfer before client timed out.
				bank.RecordTransfer(req, payment.TransferResult{
					ReferenceID: req.ReferenceID,
					Status:      "PAID",
					Message:     "SETTLED",
				})
			}
			return payment.TransferResult{}, payment.ErrSimulatedTimeout
		})
		orch := newTestOrchestrator(node, bank)

		orch.PollAuthorizedOnce(ctx)
		assert.Equal(t, smartcontract.PaymentStatusUnknown, node.paymentStatus(payID))
		assert.Equal(t, 1, bank.TransferCount())
		assert.Greater(t, bank.Attempts(payID), 1)

		orch.ReconcileOnce(ctx)
		assert.Equal(t, smartcontract.PaymentStatusPaid, node.paymentStatus(payID))
		assert.Equal(t, 1, bank.TransferCount())
	})

	t.Run("UNKNOWN with bank 404 re-sends transfer with same key -> PAID", func(t *testing.T) {
		t.Parallel()
		node, payID := newFakePaymentNode(t, "1234567000", false)
		bank := payment.NewFakeBank()
		failPost := true
		bank.SetBehavior("1234567000", func(_ int, req payment.TransferRequest) (payment.TransferResult, error) {
			if failPost {
				return payment.TransferResult{}, &payment.BankHTTPError{StatusCode: http.StatusServiceUnavailable, Message: "DOWN"}
			}
			return payment.TransferResult{ReferenceID: req.ReferenceID, Status: "PAID", Message: "OK"}, nil
		})
		orch := newTestOrchestrator(node, bank)

		orch.PollAuthorizedOnce(ctx)
		assert.Equal(t, smartcontract.PaymentStatusUnknown, node.paymentStatus(payID))
		assert.Equal(t, 0, bank.TransferCount())

		failPost = false
		orch.ReconcileOnce(ctx)
		assert.Equal(t, smartcontract.PaymentStatusPaid, node.paymentStatus(payID))
		assert.Equal(t, 1, bank.TransferCount())
	})

	t.Run("503 twice then PAID on 3rd attempt", func(t *testing.T) {
		t.Parallel()
		node, payID := newFakePaymentNode(t, "9998887444", false)
		bank := payment.NewFakeBank()
		bank.SetBehavior("9998887444", func(attempt int, req payment.TransferRequest) (payment.TransferResult, error) {
			if attempt <= 2 {
				return payment.TransferResult{}, &payment.BankHTTPError{StatusCode: http.StatusServiceUnavailable, Message: "TEMP_DOWN"}
			}
			return payment.TransferResult{ReferenceID: req.ReferenceID, Status: "PAID", Message: "SETTLED"}, nil
		})
		orch := newTestOrchestrator(node, bank)

		orch.PollAuthorizedOnce(ctx)
		assert.Equal(t, smartcontract.PaymentStatusPaid, node.paymentStatus(payID))
		assert.Equal(t, 3, bank.Attempts(payID))
	})

	t.Run("frozen project holds payment without calling bank", func(t *testing.T) {
		t.Parallel()
		node, payID := newFakePaymentNode(t, "1234567000", true)
		bank := payment.NewFakeBank()
		orch := newTestOrchestrator(node, bank)

		orch.PollAuthorizedOnce(ctx)
		assert.Equal(t, smartcontract.PaymentStatusAuthorized, node.paymentStatus(payID))
		assert.Equal(t, 0, bank.Attempts(payID))
		assert.Equal(t, 0, bank.TransferCount())
	})

	t.Run("exactly-once across worker restart", func(t *testing.T) {
		t.Parallel()
		node, payID := newFakePaymentNode(t, "1234567000", false)
		bank := payment.NewFakeBank()

		// Worker 1 calls bank (transfer succeeds at bank!), then crashes before tx is submitted to chain.
		node.dropSubmits = true
		orch1 := newTestOrchestrator(node, bank)
		orch1.PollAuthorizedOnce(ctx)
		assert.Equal(t, smartcontract.PaymentStatusAuthorized, node.paymentStatus(payID))
		assert.Equal(t, 1, bank.TransferCount())

		// Worker 2 starts fresh after restart, polls AUTHORIZED, re-uses Idempotency-Key=payment_id.
		node.dropSubmits = false
		orch2 := newTestOrchestrator(node, bank)
		orch2.PollAuthorizedOnce(ctx)
		assert.Equal(t, smartcontract.PaymentStatusPaid, node.paymentStatus(payID))
		assert.Equal(t, 1, bank.TransferCount(), "bank must still have exactly 1 transfer")
		assert.Equal(t, 2, bank.Attempts(payID))
	})
}

type handlerTransport struct {
	h http.Handler
}

func (t handlerTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	rec := httptest.NewRecorder()
	t.h.ServeHTTP(rec, req)
	return rec.Result(), nil
}

func TestHTTPBankAdapterWithMockBankServer(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	srv := mockbank.NewServer("test-bank-key", 20*time.Millisecond, 200*time.Millisecond, slog.New(slog.NewTextHandler(io.Discard, nil)))
	adapter := payment.NewHTTPBankAdapterWithClient(
		"http://mockbank",
		"test-bank-key",
		&http.Client{Transport: handlerTransport{h: srv.Router()}, Timeout: 50 * time.Millisecond},
	)

	node, payID := newFakePaymentNode(t, "1234567000", false)
	orch := newTestOrchestrator(node, adapter)

	runCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		orch.Run(runCtx)
	}()

	require.Eventually(t, func() bool {
		return node.paymentStatus(payID) == smartcontract.PaymentStatusPaid
	}, 2*time.Second, 10*time.Millisecond)
	cancel()
	<-done

	// Verify inquiry returns PAID directly from mockbank.
	res, err := adapter.Inquiry(ctx, payID)
	require.NoError(t, err)
	assert.Equal(t, "PAID", res.Status)
	assert.Equal(t, "MB-1", res.BankReference)

	// Inquiry on missing reference returns ErrTransferNotFound.
	_, err = adapter.Inquiry(ctx, "non-existent")
	assert.ErrorIs(t, err, payment.ErrTransferNotFound)
}
