package payment

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
)

var _ BankAdapter = (*FakeBank)(nil)

// FakeBankBehavior configures deterministic outcomes for FakeBank in unit tests.
type FakeBankBehavior func(attempt int, req TransferRequest) (TransferResult, error)

// FakeBank is an in-memory idempotent BankAdapter fake for unit testing Orchestrator.
type FakeBank struct {
	mu           sync.Mutex
	counter      int
	behaviors    map[string]FakeBankBehavior
	defaultBehav FakeBankBehavior
	transfers    map[string]TransferResult
	reqBodies    map[string]TransferRequest
	attempts     map[string]int
	inquiryHook  func(referenceID string, stored TransferResult, exists bool) (TransferResult, error)
}

// NewFakeBank constructs an in-memory FakeBank that pays transfers by default.
func NewFakeBank() *FakeBank {
	fb := &FakeBank{
		behaviors: map[string]FakeBankBehavior{},
		transfers: map[string]TransferResult{},
		reqBodies: map[string]TransferRequest{},
		attempts:  map[string]int{},
	}
	fb.defaultBehav = func(_ int, req TransferRequest) (TransferResult, error) {
		return TransferResult{
			ReferenceID:   req.ReferenceID,
			BankReference: fb.nextRefLocked(),
			Status:        "PAID",
			Message:       "TRANSFER_SETTLED",
		}, nil
	}
	return fb
}

// SetBehavior sets a custom behavior keyed by account number (or "*" for default).
func (f *FakeBank) SetBehavior(accountNumber string, fn FakeBankBehavior) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if accountNumber == "*" {
		f.defaultBehav = fn
		return
	}
	f.behaviors[accountNumber] = fn
}

// SetInquiryHook overrides Inquiry behavior for testing PENDING->PAID or UNKNOWN->PAID reconciliation.
func (f *FakeBank) SetInquiryHook(fn func(referenceID string, stored TransferResult, exists bool) (TransferResult, error)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.inquiryHook = fn
}

// RecordTransfer stores a transfer result directly (simulating a transfer that succeeded before client timeout).
func (f *FakeBank) RecordTransfer(req TransferRequest, res TransferResult) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if res.BankReference == "" {
		res.BankReference = f.nextRefLocked()
	}
	f.transfers[req.ReferenceID] = res
	f.reqBodies[req.ReferenceID] = req
}

// TransferCount returns the number of unique persisted transfers.
func (f *FakeBank) TransferCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.transfers)
}

// Attempts returns the number of POST Transfer attempts made for referenceID.
func (f *FakeBank) Attempts(referenceID string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.attempts[referenceID]
}

// Transfer implements BankAdapter with idempotency semantics.
func (f *FakeBank) Transfer(ctx context.Context, req TransferRequest) (TransferResult, error) {
	if err := ctx.Err(); err != nil {
		return TransferResult{}, err
	}

	f.mu.Lock()
	f.attempts[req.ReferenceID]++
	attempt := f.attempts[req.ReferenceID]

	if existing, ok := f.transfers[req.ReferenceID]; ok {
		prevReq := f.reqBodies[req.ReferenceID]
		if prevReq != req {
			f.mu.Unlock()
			return TransferResult{}, &BankHTTPError{StatusCode: http.StatusConflict, Message: "IDEMPOTENCY_CONFLICT"}
		}
		// Allow behavior hook to simulate timeout even on repeat (like suffix 333).
		behav, hasCustom := f.behaviors[req.AccountNumber]
		f.mu.Unlock()
		if hasCustom {
			if _, err := behav(attempt, req); err != nil {
				return TransferResult{}, err
			}
		}
		return existing, nil
	}

	behav := f.behaviors[req.AccountNumber]
	if behav == nil {
		behav = f.defaultBehav
	}
	f.mu.Unlock()

	res, err := behav(attempt, req)
	if err != nil {
		return TransferResult{}, err
	}

	f.mu.Lock()
	if res.BankReference == "" {
		res.BankReference = f.nextRefLocked()
	}
	f.transfers[req.ReferenceID] = res
	f.reqBodies[req.ReferenceID] = req
	f.mu.Unlock()
	return res, nil
}

// Inquiry implements BankAdapter.
func (f *FakeBank) Inquiry(ctx context.Context, referenceID string) (TransferResult, error) {
	if err := ctx.Err(); err != nil {
		return TransferResult{}, err
	}
	f.mu.Lock()
	res, exists := f.transfers[referenceID]
	hook := f.inquiryHook
	f.mu.Unlock()

	if hook != nil {
		updated, err := hook(referenceID, res, exists)
		if err != nil {
			return TransferResult{}, err
		}
		f.mu.Lock()
		f.transfers[referenceID] = updated
		f.mu.Unlock()
		return updated, nil
	}

	if !exists {
		return TransferResult{}, ErrTransferNotFound
	}
	return res, nil
}

func (f *FakeBank) nextRefLocked() string {
	f.counter++
	return fmt.Sprintf("MB-%d", f.counter)
}

// ErrSimulatedTimeout is a convenience timeout error for unit tests.
var ErrSimulatedTimeout = errors.New("context deadline exceeded")
