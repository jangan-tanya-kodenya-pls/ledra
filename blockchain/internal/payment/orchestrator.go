package payment

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"

	"golang-blockchain/internal/blockchain"
	"golang-blockchain/internal/smartcontract"
)

const inFlightTTL = 30 * time.Second

// NodeClient abstracts blockchain node reads and tx submissions for the payment orchestrator.
type NodeClient interface {
	ListPayments(ctx context.Context, statusFilter, projectID string) ([]*smartcontract.Payment, error)
	GetProject(ctx context.Context, id string) (*smartcontract.Project, error)
	SubmitTx(ctx context.Context, tx blockchain.Transaction) (string, error)
}

// OrchestratorOptions configures a stateless Payment Orchestrator (Section 10.2).
type OrchestratorOptions struct {
	ChainID           string
	SignerID          string
	SignerPrivKey     ed25519.PrivateKey
	Nodes             NodeClient
	Bank              BankAdapter
	Logger            *slog.Logger
	BankTimeout       time.Duration
	MaxRetries        int
	RetryBaseDelay    time.Duration
	PollInterval      time.Duration
	ReconcileInterval time.Duration
	NowFn             func() time.Time
}

type inFlightEntry struct {
	observedStatus string
	expiresAt      time.Time
}

// Orchestrator polls committed AUTHORIZED/PENDING/UNKNOWN payments, calls BankAdapter, and records outcomes on-chain.
type Orchestrator struct {
	chainID           string
	signerID          string
	privKey           ed25519.PrivateKey
	nodes             NodeClient
	bank              BankAdapter
	logger            *slog.Logger
	bankTimeout       time.Duration
	maxRetries        int
	retryBaseDelay    time.Duration
	pollInterval      time.Duration
	reconcileInterval time.Duration
	nowFn             func() time.Time

	mu       sync.Mutex
	inFlight map[string]inFlightEntry
}

// NewOrchestrator constructs a stateless payment Orchestrator.
func NewOrchestrator(opts OrchestratorOptions) *Orchestrator {
	logger := opts.Logger
	if logger == nil {
		logger = slog.Default()
	}
	nowFn := opts.NowFn
	if nowFn == nil {
		nowFn = time.Now
	}
	bankTimeout := opts.BankTimeout
	if bankTimeout <= 0 {
		bankTimeout = 3 * time.Second
	}
	retryBase := opts.RetryBaseDelay
	if retryBase <= 0 {
		retryBase = 300 * time.Millisecond
	}
	pollInterval := opts.PollInterval
	if pollInterval <= 0 {
		pollInterval = time.Second
	}
	reconcileInterval := opts.ReconcileInterval
	if reconcileInterval <= 0 {
		reconcileInterval = 3 * time.Second
	}
	return &Orchestrator{
		chainID:           opts.ChainID,
		signerID:          opts.SignerID,
		privKey:           opts.SignerPrivKey,
		nodes:             opts.Nodes,
		bank:              opts.Bank,
		logger:            logger,
		bankTimeout:       bankTimeout,
		maxRetries:        opts.MaxRetries,
		retryBaseDelay:    retryBase,
		pollInterval:      pollInterval,
		reconcileInterval: reconcileInterval,
		nowFn:             nowFn,
		inFlight:          map[string]inFlightEntry{},
	}
}

// Run executes the poll and reconcile loops until ctx is canceled.
func (o *Orchestrator) Run(ctx context.Context) {
	pollTicker := time.NewTicker(o.pollInterval)
	reconcileTicker := time.NewTicker(o.reconcileInterval)
	defer pollTicker.Stop()
	defer reconcileTicker.Stop()

	// Run an immediate initial pass on startup so restarts resume promptly.
	o.PollAuthorizedOnce(ctx)
	o.ReconcileOnce(ctx)

	for {
		select {
		case <-ctx.Done():
			return
		case <-pollTicker.C:
			o.PollAuthorizedOnce(ctx)
		case <-reconcileTicker.C:
			o.ReconcileOnce(ctx)
		}
	}
}

// PollAuthorizedOnce fetches committed AUTHORIZED payments and dispatches bank transfers (Section 10.2 #1).
func (o *Orchestrator) PollAuthorizedOnce(ctx context.Context) {
	payments, err := o.nodes.ListPayments(ctx, smartcontract.PaymentStatusAuthorized, "")
	if err != nil {
		if !errors.Is(err, context.Canceled) {
			o.logger.Warn("poll authorized payments failed", slog.Any("error", err))
		}
		return
	}

	for _, pay := range payments {
		if ctx.Err() != nil {
			return
		}
		if pay.Status != smartcontract.PaymentStatusAuthorized {
			continue
		}
		if o.isInFlight(pay.ID, pay.Status) {
			continue
		}

		proj, err := o.nodes.GetProject(ctx, pay.ProjectID)
		if err != nil {
			o.logger.Warn("fetch project for payment failed", slog.String("payment_id", pay.ID), slog.Any("error", err))
			continue
		}
		if proj.Frozen {
			o.logger.Info("payment held: project frozen", slog.String("payment_id", pay.ID), slog.String("project_id", proj.ID))
			continue
		}

		o.dispatchTransfer(ctx, pay, proj)
	}
}

// ReconcileOnce checks committed PENDING and UNKNOWN payments via bank Inquiry (Section 10.2 #2).
func (o *Orchestrator) ReconcileOnce(ctx context.Context) {
	payments, err := o.nodes.ListPayments(
		ctx,
		smartcontract.PaymentStatusPending+","+smartcontract.PaymentStatusUnknown,
		"",
	)
	if err != nil {
		if !errors.Is(err, context.Canceled) {
			o.logger.Warn("poll pending/unknown payments failed", slog.Any("error", err))
		}
		return
	}

	for _, pay := range payments {
		if ctx.Err() != nil {
			return
		}
		if pay.Status != smartcontract.PaymentStatusPending && pay.Status != smartcontract.PaymentStatusUnknown {
			continue
		}
		if o.isInFlight(pay.ID, pay.Status) {
			continue
		}

		inqCtx, cancel := context.WithTimeout(ctx, o.bankTimeout)
		res, err := o.bank.Inquiry(inqCtx, pay.ID)
		cancel()

		if err != nil {
			if errors.Is(err, ErrTransferNotFound) {
				// Bank never received this payment -> re-send Transfer with the exact same Idempotency-Key.
				proj, pErr := o.nodes.GetProject(ctx, pay.ProjectID)
				if pErr != nil {
					o.logger.Warn("reconcile: fetch project failed", slog.String("payment_id", pay.ID), slog.Any("error", pErr))
					continue
				}
				if proj.Frozen {
					o.logger.Info("payment held: project frozen", slog.String("payment_id", pay.ID))
					continue
				}
				o.dispatchTransfer(ctx, pay, proj)
				continue
			}

			o.logger.Warn("reconcile inquiry failed", slog.String("payment_id", pay.ID), slog.Any("error", err))
			continue
		}

		if res.Status == "" || res.Status == pay.Status {
			continue
		}
		if !smartcontract.CanTransitionPaymentStatus(pay.Status, res.Status) {
			continue
		}

		if err := o.recordPaymentStatus(ctx, pay, res.Status, res.BankReference, res.Message, 1); err != nil {
			o.logger.Warn("reconcile: submit status tx failed",
				slog.String("payment_id", pay.ID),
				slog.String("target_status", res.Status),
				slog.Any("error", err),
			)
		}
	}
}

func (o *Orchestrator) dispatchTransfer(ctx context.Context, pay *smartcontract.Payment, proj *smartcontract.Project) {
	req := TransferRequest{
		ReferenceID:   pay.ID,
		Amount:        pay.Amount,
		Currency:      "IDR",
		BankCode:      pay.Beneficiary.BankCode,
		AccountNumber: pay.Beneficiary.AccountNumber,
		AccountName:   pay.Beneficiary.AccountName,
		Description:   fmt.Sprintf("Termin %s - %s", pay.MilestoneID, proj.Name),
	}

	targetStatus, bankRef, bankMsg, attempts, shouldRecord := o.executeTransferWithRetry(ctx, req)
	if !shouldRecord {
		return
	}
	if targetStatus == pay.Status || !smartcontract.CanTransitionPaymentStatus(pay.Status, targetStatus) {
		return
	}

	if err := o.recordPaymentStatus(ctx, pay, targetStatus, bankRef, bankMsg, attempts); err != nil {
		o.logger.Warn("submit payment status tx failed",
			slog.String("payment_id", pay.ID),
			slog.String("status", targetStatus),
			slog.Any("error", err),
		)
	}
}

func (o *Orchestrator) executeTransferWithRetry(
	ctx context.Context,
	req TransferRequest,
) (status, bankRef, bankMsg string, attempts int, shouldRecord bool) {
	maxAttempts := o.maxRetries + 1
	if maxAttempts < 1 {
		maxAttempts = 1
	}

	var lastErr error
	for i := range maxAttempts {
		if ctx.Err() != nil {
			return "", "", "", attempts, false
		}
		attempts = i + 1

		callCtx, cancel := context.WithTimeout(ctx, o.bankTimeout)
		res, err := o.bank.Transfer(callCtx, req)
		cancel()

		if err == nil {
			return res.Status, res.BankReference, res.Message, attempts, true
		}

		lastErr = err
		switch ClassifyBankError(err) {
		case DecisionClientReject:
			// HTTP 400 / 422: no retry -> FAILED with bank message.
			var httpErr *BankHTTPError
			msg := err.Error()
			if errors.As(err, &httpErr) && httpErr.Message != "" {
				msg = httpErr.Message
			}
			return smartcontract.PaymentStatusFailed, "", msg, attempts, true

		case DecisionAuthError:
			// HTTP 401 / 403: misconfiguration, log ERROR, do NOT record status.
			o.logger.Error("bank authentication/authorization failed; check BANK_API_KEY",
				slog.String("payment_id", req.ReferenceID),
				slog.Any("error", err),
			)
			return "", "", "", attempts, false

		case DecisionConflict:
			// HTTP 409: idempotency conflict, no retry -> UNKNOWN.
			o.logger.Error("bank idempotency conflict",
				slog.String("payment_id", req.ReferenceID),
				slog.Any("error", err),
			)
			return smartcontract.PaymentStatusUnknown, "", "IDEMPOTENCY_CONFLICT", attempts, true

		case DecisionRetryable:
			// 5xx / timeout / network error: retry with exponential backoff + jitter.
			o.logger.Warn("bank transfer attempt failed; will retry if attempts remain",
				slog.String("payment_id", req.ReferenceID),
				slog.Int("attempt", attempts),
				slog.Int("max_attempts", maxAttempts),
				slog.Any("error", err),
			)
			if i < maxAttempts-1 {
				if sleepErr := SleepContext(ctx, BackoffDuration(o.retryBaseDelay, i)); sleepErr != nil {
					return "", "", "", attempts, false
				}
			}
		}
	}

	// Retries exhausted on 5xx/timeout/network error -> UNKNOWN (NEVER FAILED).
	msg := "BANK_TRANSFER_UNKNOWN"
	if lastErr != nil {
		msg = lastErr.Error()
	}
	return smartcontract.PaymentStatusUnknown, "", msg, attempts, true
}

func (o *Orchestrator) recordPaymentStatus(
	ctx context.Context,
	pay *smartcontract.Payment,
	targetStatus, bankRef, bankMsg string,
	attempt int,
) error {
	payload := smartcontract.PaymentStatusRecordedPayload{
		PaymentID:     pay.ID,
		Status:        targetStatus,
		BankReference: bankRef,
		BankMessage:   bankMsg,
		Attempt:       attempt,
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal payment status payload: %w", err)
	}

	nonceID, err := uuid.NewV7()
	if err != nil {
		nonceID = uuid.New()
	}

	tx := blockchain.Transaction{
		ChainID:     o.chainID,
		Type:        blockchain.TxPaymentStatusRecorded,
		Signer:      o.signerID,
		Actor:       "system",
		ActorRole:   blockchain.RoleSystem,
		Nonce:       nonceID.String(),
		TimestampMs: o.nowFn().UnixMilli(),
		Payload:     raw,
	}
	if err := blockchain.SignTransaction(&tx, o.privKey); err != nil {
		return fmt.Errorf("sign payment status tx: %w", err)
	}

	txHash, err := o.nodes.SubmitTx(ctx, tx)
	if err != nil {
		return fmt.Errorf("submit payment status tx: %w", err)
	}

	o.markInFlight(pay.ID, pay.Status)
	o.logger.Info("submitted payment status transaction",
		slog.String("payment_id", pay.ID),
		slog.String("tx_hash", txHash),
		slog.String("from_status", pay.Status),
		slog.String("to_status", targetStatus),
		slog.String("bank_reference", bankRef),
		slog.Int("attempt", attempt),
	)
	return nil
}

func (o *Orchestrator) isInFlight(paymentID, currentStatus string) bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	entry, ok := o.inFlight[paymentID]
	if !ok {
		return false
	}
	if entry.observedStatus != currentStatus || o.nowFn().After(entry.expiresAt) {
		delete(o.inFlight, paymentID)
		return false
	}
	return true
}

func (o *Orchestrator) markInFlight(paymentID, observedStatus string) {
	o.mu.Lock()
	o.inFlight[paymentID] = inFlightEntry{
		observedStatus: observedStatus,
		expiresAt:      o.nowFn().Add(inFlightTTL),
	}
	o.mu.Unlock()
}
