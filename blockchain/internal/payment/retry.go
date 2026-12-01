package payment

import (
	"context"
	"errors"
	"math/rand/v2"
	"net/http"
	"time"
)

// RetryDecision classifies bank responses according to Section 10.3.
type RetryDecision int

const (
	// DecisionSuccess indicates a 2xx bank response.
	DecisionSuccess RetryDecision = iota
	// DecisionRetryable indicates 5xx, timeout, or transport failure.
	DecisionRetryable
	// DecisionClientReject indicates HTTP 400 or 422 -> immediate FAILED without retry.
	DecisionClientReject
	// DecisionAuthError indicates HTTP 401 or 403 -> log error, do not record status.
	DecisionAuthError
	// DecisionConflict indicates HTTP 409 idempotency conflict -> immediate UNKNOWN without retry.
	DecisionConflict
)

// ClassifyBankError maps a BankAdapter error into a RetryDecision (Section 10.3).
func ClassifyBankError(err error) RetryDecision {
	if err == nil {
		return DecisionSuccess
	}
	var httpErr *BankHTTPError
	if errors.As(err, &httpErr) {
		switch httpErr.StatusCode {
		case http.StatusBadRequest, http.StatusUnprocessableEntity:
			return DecisionClientReject
		case http.StatusUnauthorized, http.StatusForbidden:
			return DecisionAuthError
		case http.StatusConflict:
			return DecisionConflict
		default:
			if httpErr.StatusCode >= 500 {
				return DecisionRetryable
			}
			return DecisionRetryable
		}
	}
	return DecisionRetryable
}

// BackoffDuration computes baseDelay * 2^attemptIndex + random jitter up to baseDelay/2.
func BackoffDuration(baseDelay time.Duration, attemptIndex int) time.Duration {
	if baseDelay <= 0 {
		baseDelay = 300 * time.Millisecond
	}
	if attemptIndex < 0 {
		attemptIndex = 0
	}
	if attemptIndex > 10 {
		attemptIndex = 10
	}
	delay := baseDelay << uint(attemptIndex)
	jitterMax := baseDelay / 2
	if jitterMax > 0 {
		delay += time.Duration(rand.Int64N(int64(jitterMax)))
	}
	return delay
}

// SleepContext waits for d or returns early if ctx is canceled.
func SleepContext(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
