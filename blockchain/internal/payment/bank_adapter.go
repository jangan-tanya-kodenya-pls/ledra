package payment

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// ErrTransferNotFound is returned by Inquiry when the bank has no record for referenceID (HTTP 404).
var ErrTransferNotFound = errors.New("bank transfer not found")

// TransferRequest is the outgoing payment transfer payload sent to the bank adapter (Section 10.3).
type TransferRequest struct {
	ReferenceID   string `json:"reference_id"`
	Amount        int64  `json:"amount"`
	Currency      string `json:"currency"`
	BankCode      string `json:"bank_code"`
	AccountNumber string `json:"account_number"`
	AccountName   string `json:"account_name"`
	Description   string `json:"description"`
}

// TransferResult is the bank's normalized response for a transfer or inquiry (Section 10.3).
type TransferResult struct {
	ReferenceID   string `json:"reference_id"`
	BankReference string `json:"bank_reference"`
	Status        string `json:"status"` // PENDING | PAID | FAILED
	Message       string `json:"message"`
}

// BankAdapter defines the bank integration boundary (Section 10.3).
type BankAdapter interface {
	Transfer(ctx context.Context, req TransferRequest) (TransferResult, error)
	Inquiry(ctx context.Context, referenceID string) (TransferResult, error)
}

// BankHTTPError carries an HTTP status code returned by the bank API.
type BankHTTPError struct {
	StatusCode int
	Message    string
}

// Error implements error.
func (e *BankHTTPError) Error() string {
	return fmt.Sprintf("bank http %d: %s", e.StatusCode, e.Message)
}

// HTTPBankAdapter implements BankAdapter against an HTTP bank API (mockbank or real adapter).
type HTTPBankAdapter struct {
	baseURL    string
	apiKey     string
	httpClient *http.Client
}

// NewHTTPBankAdapter creates an HTTPBankAdapter with request timeout.
func NewHTTPBankAdapter(baseURL, apiKey string, timeout time.Duration) *HTTPBankAdapter {
	if timeout <= 0 {
		timeout = 3 * time.Second
	}
	return NewHTTPBankAdapterWithClient(baseURL, apiKey, &http.Client{Timeout: timeout})
}

// NewHTTPBankAdapterWithClient creates an HTTPBankAdapter using a caller-supplied *http.Client.
func NewHTTPBankAdapterWithClient(baseURL, apiKey string, client *http.Client) *HTTPBankAdapter {
	if client == nil {
		client = &http.Client{Timeout: 3 * time.Second}
	}
	return &HTTPBankAdapter{
		baseURL:    strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		apiKey:     apiKey,
		httpClient: client,
	}
}

type bankTransferPayload struct {
	ReferenceID string `json:"reference_id"`
	Amount      int64  `json:"amount"`
	Currency    string `json:"currency"`
	Beneficiary struct {
		BankCode      string `json:"bank_code"`
		AccountNumber string `json:"account_number"`
		AccountName   string `json:"account_name"`
	} `json:"beneficiary"`
	Description string `json:"description"`
}

// Transfer sends POST /v1/transfers with Idempotency-Key = req.ReferenceID.
func (a *HTTPBankAdapter) Transfer(ctx context.Context, req TransferRequest) (TransferResult, error) {
	var body bankTransferPayload
	body.ReferenceID = req.ReferenceID
	body.Amount = req.Amount
	body.Currency = req.Currency
	body.Beneficiary.BankCode = req.BankCode
	body.Beneficiary.AccountNumber = req.AccountNumber
	body.Beneficiary.AccountName = req.AccountName
	body.Description = req.Description

	raw, err := json.Marshal(body)
	if err != nil {
		return TransferResult{}, fmt.Errorf("marshal bank transfer request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, a.baseURL+"/v1/transfers", bytes.NewReader(raw))
	if err != nil {
		return TransferResult{}, fmt.Errorf("build bank transfer request: %w", err)
	}
	httpReq.Header.Set("Authorization", "Bearer "+a.apiKey)
	httpReq.Header.Set("Idempotency-Key", req.ReferenceID)
	httpReq.Header.Set("Content-Type", "application/json")

	return a.doRequest(httpReq)
}

// Inquiry queries GET /v1/transfers/{reference_id}. Returns ErrTransferNotFound on 404.
func (a *HTTPBankAdapter) Inquiry(ctx context.Context, referenceID string) (TransferResult, error) {
	endpoint := a.baseURL + "/v1/transfers/" + url.PathEscape(referenceID)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return TransferResult{}, fmt.Errorf("build bank inquiry request: %w", err)
	}
	httpReq.Header.Set("Authorization", "Bearer "+a.apiKey)

	return a.doRequest(httpReq)
}

func (a *HTTPBankAdapter) doRequest(req *http.Request) (TransferResult, error) {
	resp, err := a.httpClient.Do(req)
	if err != nil {
		return TransferResult{}, fmt.Errorf("bank request %s %s: %w", req.Method, req.URL.Path, err)
	}
	defer func() {
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
	}()

	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return TransferResult{}, fmt.Errorf("read bank response: %w", err)
	}

	if resp.StatusCode == http.StatusNotFound {
		return TransferResult{}, ErrTransferNotFound
	}

	if resp.StatusCode >= 400 {
		msg := extractBankErrorMessage(respBytes)
		return TransferResult{}, &BankHTTPError{
			StatusCode: resp.StatusCode,
			Message:    msg,
		}
	}

	var result TransferResult
	if err := json.Unmarshal(respBytes, &result); err != nil {
		return TransferResult{}, fmt.Errorf("decode bank response: %w", err)
	}
	return result, nil
}

func extractBankErrorMessage(raw []byte) string {
	var parsed struct {
		Message string `json:"message"`
		Error   string `json:"error"`
	}
	if err := json.Unmarshal(raw, &parsed); err == nil {
		if parsed.Message != "" {
			return parsed.Message
		}
		if parsed.Error != "" {
			return parsed.Error
		}
	}
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" {
		return "bank error"
	}
	return trimmed
}
