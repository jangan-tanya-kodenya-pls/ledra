package mockbank_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"golang-blockchain/internal/payment/mockbank"
)

func postTransfer(t *testing.T, h http.Handler, apiKey, idemKey string, body map[string]any) *httptest.ResponseRecorder {
	t.Helper()
	raw, err := json.Marshal(body)
	require.NoError(t, err)
	req := httptest.NewRequest(http.MethodPost, "/v1/transfers", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	if apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}
	if idemKey != "" {
		req.Header.Set("Idempotency-Key", idemKey)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func transferBody(refID, acct string, amount int64) map[string]any {
	return map[string]any{
		"reference_id": refID,
		"amount":       amount,
		"currency":     "IDR",
		"beneficiary": map[string]string{
			"bank_code":      "002",
			"account_number": acct,
			"account_name":   "CV TEST",
		},
		"description": "Termin M1",
	}
}

func TestMockBankAuthIdempotencyAndSuffixes(t *testing.T) {
	t.Parallel()

	srv := mockbank.NewServer("dev-bank-key", 40*time.Millisecond, 120*time.Millisecond, slog.New(slog.NewTextHandler(io.Discard, nil)))
	router := srv.Router()

	// Auth failure -> 401.
	recAuth := postTransfer(t, router, "wrong-key", "k0", transferBody("ref-0", "1234567000", 100))
	assert.Equal(t, http.StatusUnauthorized, recAuth.Code)

	// Normal suffix -> 201 PAID; repeat same body -> 200 same bank_reference; different body -> 409.
	rec1 := postTransfer(t, router, "dev-bank-key", "k-ok", transferBody("ref-ok", "1234567000", 450000000))
	require.Equal(t, http.StatusCreated, rec1.Code)
	var r1 map[string]string
	require.NoError(t, json.Unmarshal(rec1.Body.Bytes(), &r1))
	assert.Equal(t, "PAID", r1["status"])
	assert.Equal(t, "MB-1", r1["bank_reference"])

	rec2 := postTransfer(t, router, "dev-bank-key", "k-ok", transferBody("ref-ok", "1234567000", 450000000))
	require.Equal(t, http.StatusOK, rec2.Code)
	var r2 map[string]string
	require.NoError(t, json.Unmarshal(rec2.Body.Bytes(), &r2))
	assert.Equal(t, r1["bank_reference"], r2["bank_reference"])

	recConflict := postTransfer(t, router, "dev-bank-key", "k-ok", transferBody("ref-ok", "1234567000", 999999))
	assert.Equal(t, http.StatusConflict, recConflict.Code)

	// Suffix 111 -> FAILED REKENING_TIDAK_VALID.
	rec111 := postTransfer(t, router, "dev-bank-key", "k-111", transferBody("ref-111", "9876543111", 400000000))
	require.Equal(t, http.StatusCreated, rec111.Code)
	assert.Contains(t, rec111.Body.String(), `"status":"FAILED"`)
	assert.Contains(t, rec111.Body.String(), `"REKENING_TIDAK_VALID"`)

	// Suffix 222 -> PENDING, then GET after PendingDelay -> PAID.
	rec222 := postTransfer(t, router, "dev-bank-key", "k-222", transferBody("ref-222", "5556667222", 300000000))
	require.Equal(t, http.StatusCreated, rec222.Code)
	assert.Contains(t, rec222.Body.String(), `"status":"PENDING"`)

	time.Sleep(50 * time.Millisecond)
	getReq := httptest.NewRequest(http.MethodGet, "/v1/transfers/ref-222", nil)
	getReq.Header.Set("Authorization", "Bearer dev-bank-key")
	getRec := httptest.NewRecorder()
	router.ServeHTTP(getRec, getReq)
	require.Equal(t, http.StatusOK, getRec.Code)
	assert.Contains(t, getRec.Body.String(), `"status":"PAID"`)

	// Suffix 333 -> POST cancels on short client context timeout, yet transfer is ALREADY PAID on GET!
	raw333, _ := json.Marshal(transferBody("ref-333", "1112223333", 200000000))
	shortCtx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	req333 := httptest.NewRequest(http.MethodPost, "/v1/transfers", bytes.NewReader(raw333)).WithContext(shortCtx)
	req333.Header.Set("Content-Type", "application/json")
	req333.Header.Set("Authorization", "Bearer dev-bank-key")
	req333.Header.Set("Idempotency-Key", "k-333")
	rec333 := httptest.NewRecorder()
	router.ServeHTTP(rec333, req333)

	get333 := httptest.NewRequest(http.MethodGet, "/v1/transfers/ref-333", nil)
	get333.Header.Set("Authorization", "Bearer dev-bank-key")
	get333Rec := httptest.NewRecorder()
	router.ServeHTTP(get333Rec, get333)
	require.Equal(t, http.StatusOK, get333Rec.Code)
	assert.Contains(t, get333Rec.Body.String(), `"status":"PAID"`)

	// Suffix 444 -> 503 twice, then 201 PAID on 3rd POST.
	assert.Equal(t, http.StatusServiceUnavailable, postTransfer(t, router, "dev-bank-key", "k-444", transferBody("ref-444", "9998887444", 100000)).Code)
	assert.Equal(t, http.StatusServiceUnavailable, postTransfer(t, router, "dev-bank-key", "k-444", transferBody("ref-444", "9998887444", 100000)).Code)
	rec444 := postTransfer(t, router, "dev-bank-key", "k-444", transferBody("ref-444", "9998887444", 100000))
	require.Equal(t, http.StatusCreated, rec444.Code)
	assert.Contains(t, rec444.Body.String(), `"status":"PAID"`)

	// Debug transfers shows recorded transfers and attempts=3 for ref-444.
	dbgReq := httptest.NewRequest(http.MethodGet, "/v1/_debug/transfers", nil)
	dbgRec := httptest.NewRecorder()
	router.ServeHTTP(dbgRec, dbgReq)
	require.Equal(t, http.StatusOK, dbgRec.Code)
	var dbgResp struct {
		Count     int                      `json:"count"`
		Transfers []mockbank.DebugTransfer `json:"transfers"`
	}
	require.NoError(t, json.Unmarshal(dbgRec.Body.Bytes(), &dbgResp))
	assert.Equal(t, 5, dbgResp.Count)
	var found444 *mockbank.DebugTransfer
	for i := range dbgResp.Transfers {
		if dbgResp.Transfers[i].ReferenceID == "ref-444" {
			found444 = &dbgResp.Transfers[i]
		}
	}
	require.NotNil(t, found444)
	assert.Equal(t, 3, found444.Attempts)

	// Reset clears all state.
	rstReq := httptest.NewRequest(http.MethodPost, "/v1/_debug/reset", nil)
	rstRec := httptest.NewRecorder()
	router.ServeHTTP(rstRec, rstReq)
	require.Equal(t, http.StatusOK, rstRec.Code)

	dbgRec2 := httptest.NewRecorder()
	router.ServeHTTP(dbgRec2, httptest.NewRequest(http.MethodGet, "/v1/_debug/transfers", nil))
	assert.Contains(t, dbgRec2.Body.String(), `"count":0`)
}
