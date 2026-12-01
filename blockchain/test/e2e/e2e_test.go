//go:build e2e

package e2e_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type apiEnvelope struct {
	Data  json.RawMessage `json:"data"`
	Error *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

type e2eClient struct {
	apiURL      string
	mockbankURL string
	httpClient  *http.Client
	adminToken  string
	audToken    string
	repoRoot    string
}

func newE2EClient(t *testing.T) *e2eClient {
	t.Helper()
	apiURL := strings.TrimRight(os.Getenv("API_URL"), "/")
	if apiURL == "" {
		apiURL = "http://localhost:8080"
	}
	mockbankURL := strings.TrimRight(os.Getenv("MOCKBANK_URL"), "/")
	if mockbankURL == "" {
		mockbankURL = "http://localhost:8090"
	}
	root, err := filepath.Abs("../..")
	require.NoError(t, err)

	c := &e2eClient{
		apiURL:      apiURL,
		mockbankURL: mockbankURL,
		httpClient:  &http.Client{Timeout: 20 * time.Second},
		repoRoot:    root,
	}
	c.adminToken = c.login(t, "admin", "admin123")
	c.audToken = c.login(t, "auditor", "auditor123")
	return c
}

func (c *e2eClient) login(t *testing.T, username, password string) string {
	t.Helper()
	status, env := c.doJSON(t, http.MethodPost, "/api/v1/auth/login", "", map[string]string{
		"username": username,
		"password": password,
	}, nil)
	require.Equal(t, http.StatusOK, status)
	var data struct {
		Token string `json:"token"`
	}
	require.NoError(t, json.Unmarshal(env.Data, &data))
	require.NotEmpty(t, data.Token)
	return data.Token
}

func (c *e2eClient) doJSON(t *testing.T, method, path, token string, body any, headers map[string]string) (int, apiEnvelope) {
	t.Helper()
	var bodyReader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		require.NoError(t, err)
		bodyReader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, c.apiURL+path, bodyReader)
	require.NoError(t, err)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := c.httpClient.Do(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()

	rawResp, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	var env apiEnvelope
	if len(rawResp) > 0 {
		_ = json.Unmarshal(rawResp, &env)
	}
	return resp.StatusCode, env
}

func (c *e2eClient) doRawGet(t *testing.T, path string) (int, string, []byte) {
	t.Helper()
	resp, err := c.httpClient.Get(c.apiURL + path)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	b, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return resp.StatusCode, resp.Header.Get("Content-Type"), b
}

func (c *e2eClient) uploadDocument(t *testing.T, projectID, milestoneID, docType, fileName string, content []byte) (int, map[string]any) {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	require.NoError(t, w.WriteField("milestone_id", milestoneID))
	require.NoError(t, w.WriteField("doc_type", docType))
	part, err := w.CreateFormFile("file", fileName)
	require.NoError(t, err)
	_, err = part.Write(content)
	require.NoError(t, err)
	require.NoError(t, w.Close())

	req, err := http.NewRequest(http.MethodPost, c.apiURL+"/api/v1/projects/"+projectID+"/documents?wait=true", &buf)
	require.NoError(t, err)
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+c.adminToken)

	resp, err := c.httpClient.Do(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(resp.Body)
	require.NoError(t, err)

	var env apiEnvelope
	require.NoError(t, json.Unmarshal(raw, &env))
	var out map[string]any
	if len(env.Data) > 0 {
		_ = json.Unmarshal(env.Data, &out)
	}
	return resp.StatusCode, out
}

func (c *e2eClient) createProject(t *testing.T, code, name, bankCode, acct string, ceiling int64, milestones []map[string]any) string {
	t.Helper()
	status, env := c.doJSON(t, http.MethodPost, "/api/v1/projects?wait=true", c.adminToken, map[string]any{
		"code":           code,
		"name":           name,
		"agency":         "Dinas PUPR Kabupaten Contoh",
		"location":       "Desa Sukamaju",
		"fiscal_year":    2026,
		"budget_ceiling": ceiling,
		"contractor": map[string]string{
			"name":           "CV Kontraktor",
			"bank_code":      bankCode,
			"account_number": acct,
			"account_name":   "CV KONTRAKTOR",
		},
		"milestones": milestones,
	}, nil)
	require.Equal(t, http.StatusOK, status)
	var data struct {
		ProjectID string `json:"project_id"`
		Status    string `json:"status"`
	}
	require.NoError(t, json.Unmarshal(env.Data, &data))
	require.Equal(t, "ACCEPTED", data.Status)
	return data.ProjectID
}

func (c *e2eClient) setProgress(t *testing.T, projectID, milestoneID string, progress int) {
	t.Helper()
	status, env := c.doJSON(t, http.MethodPost, fmt.Sprintf("/api/v1/projects/%s/milestones/%s/progress?wait=true", projectID, milestoneID), c.adminToken, map[string]any{
		"progress":        progress,
		"note":            fmt.Sprintf("Progress %d%%", progress),
		"evidence_hashes": []string{},
	}, nil)
	require.Equal(t, http.StatusOK, status)
	var data struct {
		Status string `json:"status"`
	}
	require.NoError(t, json.Unmarshal(env.Data, &data))
	require.Equal(t, "ACCEPTED", data.Status)
}

func (c *e2eClient) uploadStandardDocs(t *testing.T, projectID, milestoneID, tag string) []string {
	t.Helper()
	invBytes := []byte("%PDF-1.4\n% invoice " + tag + "\n%%EOF\n")
	repBytes := []byte("%PDF-1.4\n% report " + tag + "\n%%EOF\n")
	pngBytes, err := os.ReadFile(filepath.Join(c.repoRoot, "scripts", "fixtures", "progress_photo.png"))
	require.NoError(t, err)
	// Append unique PNG trailing comment chunk bytes so each upload is distinct while staying valid PNG.
	photoBytes := append(append([]byte{}, pngBytes...), []byte(tag)...)

	s1, d1 := c.uploadDocument(t, projectID, milestoneID, "INVOICE", "invoice.pdf", invBytes)
	require.Equal(t, http.StatusOK, s1)
	require.Equal(t, "ACCEPTED", d1["status"])

	s2, d2 := c.uploadDocument(t, projectID, milestoneID, "PROGRESS_REPORT", "report.pdf", repBytes)
	require.Equal(t, http.StatusOK, s2)
	require.Equal(t, "ACCEPTED", d2["status"])

	s3, d3 := c.uploadDocument(t, projectID, milestoneID, "PROGRESS_PHOTO", "photo.png", photoBytes)
	require.Equal(t, http.StatusOK, s3)
	require.Equal(t, "ACCEPTED", d3["status"])

	return []string{d1["sha256"].(string), d2["sha256"].(string), d3["sha256"].(string)}
}

type paymentDetail struct {
	ID            string `json:"payment_id"`
	Status        string `json:"status"`
	BankReference string `json:"bank_reference"`
	Amount        int64  `json:"amount"`
	History       []struct {
		Status string `json:"status"`
		TxHash string `json:"tx_hash"`
	} `json:"history"`
}

func (c *e2eClient) waitPaymentStatus(t *testing.T, paymentID, wantStatus string, timeout time.Duration) paymentDetail {
	t.Helper()
	deadline := time.Now().Add(timeout)
	var last paymentDetail
	for time.Now().Before(deadline) {
		status, env := c.doJSON(t, http.MethodGet, "/api/v1/payments/"+paymentID, c.adminToken, nil, nil)
		if status == http.StatusOK && len(env.Data) > 0 {
			_ = json.Unmarshal(env.Data, &last)
			if last.Status == wantStatus {
				return last
			}
		}
		time.Sleep(500 * time.Millisecond)
	}
	t.Fatalf("payment %s did not reach status %s within %s (last=%+v)", paymentID, wantStatus, timeout, last)
	return last
}

type mockBankDebug struct {
	Count     int `json:"count"`
	Transfers []struct {
		ReferenceID   string `json:"reference_id"`
		BankReference string `json:"bank_reference"`
		Status        string `json:"status"`
		Attempts      int    `json:"attempts"`
	} `json:"transfers"`
}

func (c *e2eClient) getMockBankDebug(t *testing.T) mockBankDebug {
	t.Helper()
	resp, err := c.httpClient.Get(c.mockbankURL + "/v1/_debug/transfers")
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	var out mockBankDebug
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&out))
	return out
}

func (c *e2eClient) resetMockBank(t *testing.T) {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, c.mockbankURL+"/v1/_debug/reset", nil)
	require.NoError(t, err)
	resp, err := c.httpClient.Do(req)
	require.NoError(t, err)
	_ = resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
}

func (c *e2eClient) runCmd(name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	cmd.Dir = c.repoRoot
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func TestAcceptanceScenariosAtoQ(t *testing.T) {
	c := newE2EClient(t)
	c.resetMockBank(t)
	runID := uuid.NewString()[:8]

	// Shared PRJ-001 for scenarios A, C, D, E, F, G, H, P, Q.
	prj1ID := c.createProject(t, "PRJ-001-"+runID, "Pembangunan Jembatan Desa Sukamaju", "002", "1234567000", 1500000000, []map[string]any{
		{"milestone_id": "M1", "seq": 1, "name": "Pondasi", "amount": 450000000, "required_progress": 30},
		{"milestone_id": "M2", "seq": 2, "name": "Struktur", "amount": 600000000, "required_progress": 70},
		{"milestone_id": "M3", "seq": 3, "name": "Finishing & serah terima", "amount": 450000000, "required_progress": 100},
	})
	m1InvoiceBytes := []byte("%PDF-1.4\n% PRJ-001 M1 Invoice " + runID + "\n%%EOF\n")
	m1ReportBytes := []byte("%PDF-1.4\n% PRJ-001 M1 Report " + runID + "\n%%EOF\n")
	fixturePNG, err := os.ReadFile(filepath.Join(c.repoRoot, "scripts", "fixtures", "progress_photo.png"))
	require.NoError(t, err)
	m1PhotoBytes := append(append([]byte{}, fixturePNG...), []byte(runID)...)

	sInv, dInv := c.uploadDocument(t, prj1ID, "M1", "INVOICE", "m1_invoice.pdf", m1InvoiceBytes)
	require.Equal(t, http.StatusOK, sInv)
	sRep, dRep := c.uploadDocument(t, prj1ID, "M1", "PROGRESS_REPORT", "m1_report.pdf", m1ReportBytes)
	require.Equal(t, http.StatusOK, sRep)
	sPho, dPho := c.uploadDocument(t, prj1ID, "M1", "PROGRESS_PHOTO", "m1_photo.png", m1PhotoBytes)
	require.Equal(t, http.StatusOK, sPho)
	m1Docs := []string{dInv["sha256"].(string), dRep["sha256"].(string), dPho["sha256"].(string)}
	c.setProgress(t, prj1ID, "M1", 30)

	// Scenario B: Melebihi termin (500 jt > 450 jt) -> REJECTED ERR_MILESTONE_AMOUNT_EXCEEDED; no bank call; in /audit/rejections.
	t.Run("B_ExceedsMilestone", func(t *testing.T) {
		status, env := c.doJSON(t, http.MethodPost, "/api/v1/projects/"+prj1ID+"/disbursements?wait=true", c.adminToken, map[string]any{
			"milestone_id":    "M1",
			"amount":          500000000,
			"invoice_number":  "INV/B/" + runID,
			"beneficiary":     map[string]string{"bank_code": "002", "account_number": "1234567000", "account_name": "CV KONTRAKTOR"},
			"document_hashes": m1Docs,
		}, map[string]string{"Idempotency-Key": "e2e-B-" + runID})
		require.Equal(t, http.StatusOK, status)
		var resp struct {
			PaymentID string   `json:"payment_id"`
			Status    string   `json:"status"`
			Reasons   []string `json:"reasons"`
		}
		require.NoError(t, json.Unmarshal(env.Data, &resp))
		assert.Equal(t, "REJECTED", resp.Status)
		assert.Contains(t, resp.Reasons, "ERR_MILESTONE_AMOUNT_EXCEEDED")

		// No bank call recorded.
		dbg := c.getMockBankDebug(t)
		for _, tr := range dbg.Transfers {
			assert.NotEqual(t, resp.PaymentID, tr.ReferenceID)
		}

		// Recorded in /audit/rejections.
		stRej, envRej := c.doJSON(t, http.MethodGet, "/api/v1/audit/rejections?project_id="+prj1ID, c.audToken, nil, nil)
		require.Equal(t, http.StatusOK, stRej)
		assert.Contains(t, string(envRej.Data), resp.PaymentID)
	})

	// Scenario D: Dokumen kurang (omitting PROGRESS_PHOTO) -> REJECTED ERR_DOCUMENT_MISSING.
	t.Run("D_MissingDocument", func(t *testing.T) {
		status, env := c.doJSON(t, http.MethodPost, "/api/v1/projects/"+prj1ID+"/disbursements?wait=true", c.adminToken, map[string]any{
			"milestone_id":    "M1",
			"amount":          450000000,
			"invoice_number":  "INV/D/" + runID,
			"beneficiary":     map[string]string{"bank_code": "002", "account_number": "1234567000", "account_name": "CV KONTRAKTOR"},
			"document_hashes": []string{m1Docs[0], m1Docs[1]},
		}, map[string]string{"Idempotency-Key": "e2e-D-" + runID})
		require.Equal(t, http.StatusOK, status)
		var resp struct {
			Status  string   `json:"status"`
			Reasons []string `json:"reasons"`
		}
		require.NoError(t, json.Unmarshal(env.Data, &resp))
		assert.Equal(t, "REJECTED", resp.Status)
		assert.Contains(t, resp.Reasons, "ERR_DOCUMENT_MISSING")
	})

	// Scenario H: Beneficiary mismatch -> REJECTED ERR_BENEFICIARY_MISMATCH.
	t.Run("H_BeneficiaryMismatch", func(t *testing.T) {
		status, env := c.doJSON(t, http.MethodPost, "/api/v1/projects/"+prj1ID+"/disbursements?wait=true", c.adminToken, map[string]any{
			"milestone_id":    "M1",
			"amount":          450000000,
			"invoice_number":  "INV/H/" + runID,
			"beneficiary":     map[string]string{"bank_code": "002", "account_number": "9999999999", "account_name": "OTHER"},
			"document_hashes": m1Docs,
		}, map[string]string{"Idempotency-Key": "e2e-H-" + runID})
		require.Equal(t, http.StatusOK, status)
		var resp struct {
			Status  string   `json:"status"`
			Reasons []string `json:"reasons"`
		}
		require.NoError(t, json.Unmarshal(env.Data, &resp))
		assert.Equal(t, "REJECTED", resp.Status)
		assert.Contains(t, resp.Reasons, "ERR_BENEFICIARY_MISMATCH")
	})

	// Scenario A: Happy path M1 Rp450 jt -> AUTHORIZED -> PAID <= 15s; Committed = Paid = 450 jt; mockbank transfers = 1.
	m1InvoiceNo := "INV/A/" + runID
	var pay1ID string
	t.Run("A_HappyPath", func(t *testing.T) {
		status, env := c.doJSON(t, http.MethodPost, "/api/v1/projects/"+prj1ID+"/disbursements?wait=true", c.adminToken, map[string]any{
			"milestone_id":    "M1",
			"amount":          450000000,
			"invoice_number":  m1InvoiceNo,
			"beneficiary":     map[string]string{"bank_code": "002", "account_number": "1234567000", "account_name": "CV KONTRAKTOR"},
			"document_hashes": m1Docs,
		}, map[string]string{"Idempotency-Key": "e2e-A-" + runID})
		require.Equal(t, http.StatusOK, status)
		var resp struct {
			PaymentID string `json:"payment_id"`
			Status    string `json:"status"`
			Event     string `json:"event"`
		}
		require.NoError(t, json.Unmarshal(env.Data, &resp))
		assert.Equal(t, "AUTHORIZED", resp.Status)
		assert.Equal(t, "PAYMENT_AUTHORIZED", resp.Event)
		pay1ID = resp.PaymentID

		paid := c.waitPaymentStatus(t, pay1ID, "PAID", 15*time.Second)
		assert.Equal(t, "PAID", paid.Status)
		assert.NotEmpty(t, paid.BankReference)

		stP, envP := c.doJSON(t, http.MethodGet, "/api/v1/projects/"+prj1ID, c.adminToken, nil, nil)
		require.Equal(t, http.StatusOK, stP)
		var proj struct {
			Committed int64 `json:"committed"`
			Paid      int64 `json:"paid"`
		}
		require.NoError(t, json.Unmarshal(envP.Data, &proj))
		assert.Equal(t, int64(450000000), proj.Committed)
		assert.Equal(t, int64(450000000), proj.Paid)

		dbg := c.getMockBankDebug(t)
		matches := 0
		for _, tr := range dbg.Transfers {
			if tr.ReferenceID == pay1ID {
				matches++
			}
		}
		assert.Equal(t, 1, matches)
	})

	// Scenario C: Progress kurang (M2 progress 50 < required 70) -> REJECTED ERR_PROGRESS_NOT_REACHED.
	t.Run("C_ProgressNotReached", func(t *testing.T) {
		c.setProgress(t, prj1ID, "M2", 50)
		m2Docs := c.uploadStandardDocs(t, prj1ID, "M2", "c-m2-"+runID)
		status, env := c.doJSON(t, http.MethodPost, "/api/v1/projects/"+prj1ID+"/disbursements?wait=true", c.adminToken, map[string]any{
			"milestone_id":    "M2",
			"amount":          600000000,
			"invoice_number":  "INV/C/" + runID,
			"beneficiary":     map[string]string{"bank_code": "002", "account_number": "1234567000", "account_name": "CV KONTRAKTOR"},
			"document_hashes": m2Docs,
		}, map[string]string{"Idempotency-Key": "e2e-C-" + runID})
		require.Equal(t, http.StatusOK, status)
		var resp struct {
			Status  string   `json:"status"`
			Reasons []string `json:"reasons"`
		}
		require.NoError(t, json.Unmarshal(env.Data, &resp))
		assert.Equal(t, "REJECTED", resp.Status)
		assert.Contains(t, resp.Reasons, "ERR_PROGRESS_NOT_REACHED")
	})

	// Scenario E: Duplikasi M1 dengan invoice sama -> REJECTED ERR_DUPLICATE_INVOICE + ERR_MILESTONE_ALREADY_DISBURSED.
	t.Run("E_DuplicateDisbursement", func(t *testing.T) {
		status, env := c.doJSON(t, http.MethodPost, "/api/v1/projects/"+prj1ID+"/disbursements?wait=true", c.adminToken, map[string]any{
			"milestone_id":    "M1",
			"amount":          450000000,
			"invoice_number":  m1InvoiceNo,
			"beneficiary":     map[string]string{"bank_code": "002", "account_number": "1234567000", "account_name": "CV KONTRAKTOR"},
			"document_hashes": m1Docs,
		}, map[string]string{"Idempotency-Key": "e2e-E-" + runID})
		require.Equal(t, http.StatusOK, status)
		var resp struct {
			Status  string   `json:"status"`
			Reasons []string `json:"reasons"`
		}
		require.NoError(t, json.Unmarshal(env.Data, &resp))
		assert.Equal(t, "REJECTED", resp.Status)
		assert.Contains(t, resp.Reasons, "ERR_DUPLICATE_INVOICE")
		assert.Contains(t, resp.Reasons, "ERR_MILESTONE_ALREADY_DISBURSED")
	})

	// Scenario F: Idempotency API (2x same body -> same payment_id, 1 tx; different body -> 409).
	t.Run("F_APIIdempotency", func(t *testing.T) {
		idemKey := "e2e-F-" + runID
		body := map[string]any{
			"milestone_id":    "M2",
			"amount":          600000000,
			"invoice_number":  "INV/F/" + runID,
			"beneficiary":     map[string]string{"bank_code": "002", "account_number": "1234567000", "account_name": "CV KONTRAKTOR"},
			"document_hashes": []string{},
		}
		st1, env1 := c.doJSON(t, http.MethodPost, "/api/v1/projects/"+prj1ID+"/disbursements?wait=true", c.adminToken, body, map[string]string{"Idempotency-Key": idemKey})
		require.Equal(t, http.StatusOK, st1)
		st2, env2 := c.doJSON(t, http.MethodPost, "/api/v1/projects/"+prj1ID+"/disbursements?wait=true", c.adminToken, body, map[string]string{"Idempotency-Key": idemKey})
		require.Equal(t, http.StatusOK, st2)

		var r1, r2 struct {
			PaymentID string `json:"payment_id"`
		}
		require.NoError(t, json.Unmarshal(env1.Data, &r1))
		require.NoError(t, json.Unmarshal(env2.Data, &r2))
		assert.Equal(t, r1.PaymentID, r2.PaymentID)

		bodyDiff := map[string]any{
			"milestone_id":    "M2",
			"amount":          550000000,
			"invoice_number":  "INV/F2/" + runID,
			"beneficiary":     map[string]string{"bank_code": "002", "account_number": "1234567000", "account_name": "CV KONTRAKTOR"},
			"document_hashes": []string{},
		}
		st3, env3 := c.doJSON(t, http.MethodPost, "/api/v1/projects/"+prj1ID+"/disbursements", c.adminToken, bodyDiff, map[string]string{"Idempotency-Key": idemKey})
		assert.Equal(t, http.StatusConflict, st3)
		require.NotNil(t, env3.Error)
		assert.Equal(t, "ERR_IDEMPOTENCY_CONFLICT", env3.Error.Code)
	})

	// Scenario G: Freeze by Auditor -> ERR_PROJECT_FROZEN; freeze by Admin -> 403.
	t.Run("G_FreezeAndRBAC", func(t *testing.T) {
		stAdminFreeze, _ := c.doJSON(t, http.MethodPost, "/api/v1/projects/"+prj1ID+"/freeze?wait=true", c.adminToken, map[string]string{"reason": "try"}, nil)
		assert.Equal(t, http.StatusForbidden, stAdminFreeze)

		stAudFreeze, _ := c.doJSON(t, http.MethodPost, "/api/v1/projects/"+prj1ID+"/freeze?wait=true", c.audToken, map[string]string{"reason": "Audit check"}, nil)
		require.Equal(t, http.StatusOK, stAudFreeze)

		stDisb, envDisb := c.doJSON(t, http.MethodPost, "/api/v1/projects/"+prj1ID+"/disbursements?wait=true", c.adminToken, map[string]any{
			"milestone_id":    "M2",
			"amount":          600000000,
			"invoice_number":  "INV/G/" + runID,
			"beneficiary":     map[string]string{"bank_code": "002", "account_number": "1234567000", "account_name": "CV KONTRAKTOR"},
			"document_hashes": []string{},
		}, map[string]string{"Idempotency-Key": "e2e-G-" + runID})
		require.Equal(t, http.StatusOK, stDisb)
		var resp struct {
			Status  string   `json:"status"`
			Reasons []string `json:"reasons"`
		}
		require.NoError(t, json.Unmarshal(envDisb.Data, &resp))
		assert.Equal(t, "REJECTED", resp.Status)
		assert.Contains(t, resp.Reasons, "ERR_PROJECT_FROZEN")

		stUnfreeze, _ := c.doJSON(t, http.MethodPost, "/api/v1/projects/"+prj1ID+"/unfreeze?wait=true", c.audToken, map[string]string{"reason": "Audit done"}, nil)
		require.Equal(t, http.StatusOK, stUnfreeze)
	})

	// Scenario I: Bank gagal (PRJ-002 ...111) -> FAILED, Committed=0, retry M1 ACCEPTED.
	t.Run("I_BankFailedAndRetryAllowed", func(t *testing.T) {
		p2 := c.createProject(t, "PRJ-002-"+runID, "Rehabilitasi Puskesmas", "008", "9876543111", 800000000, []map[string]any{
			{"milestone_id": "M1", "seq": 1, "name": "Tahap 1", "amount": 400000000, "required_progress": 50},
			{"milestone_id": "M2", "seq": 2, "name": "Tahap 2", "amount": 400000000, "required_progress": 100},
		})
		c.setProgress(t, p2, "M1", 50)
		docs := c.uploadStandardDocs(t, p2, "M1", "i-"+runID)

		st, env := c.doJSON(t, http.MethodPost, "/api/v1/projects/"+p2+"/disbursements?wait=true", c.adminToken, map[string]any{
			"milestone_id":    "M1",
			"amount":          400000000,
			"invoice_number":  "INV/I/" + runID,
			"beneficiary":     map[string]string{"bank_code": "008", "account_number": "9876543111", "account_name": "CV KONTRAKTOR"},
			"document_hashes": docs,
		}, map[string]string{"Idempotency-Key": "e2e-I1-" + runID})
		require.Equal(t, http.StatusOK, st)
		var r struct {
			PaymentID string `json:"payment_id"`
		}
		require.NoError(t, json.Unmarshal(env.Data, &r))

		c.waitPaymentStatus(t, r.PaymentID, "FAILED", 15*time.Second)

		stP, envP := c.doJSON(t, http.MethodGet, "/api/v1/projects/"+p2, c.adminToken, nil, nil)
		require.Equal(t, http.StatusOK, stP)
		var proj struct {
			Committed int64 `json:"committed"`
		}
		require.NoError(t, json.Unmarshal(envP.Data, &proj))
		assert.Equal(t, int64(0), proj.Committed)

		// Resubmitting M1 with same invoice is now ACCEPTED!
		stRetry, envRetry := c.doJSON(t, http.MethodPost, "/api/v1/projects/"+p2+"/disbursements?wait=true", c.adminToken, map[string]any{
			"milestone_id":    "M1",
			"amount":          400000000,
			"invoice_number":  "INV/I/" + runID,
			"beneficiary":     map[string]string{"bank_code": "008", "account_number": "9876543111", "account_name": "CV KONTRAKTOR"},
			"document_hashes": docs,
		}, map[string]string{"Idempotency-Key": "e2e-I2-" + runID})
		require.Equal(t, http.StatusOK, stRetry)
		var rr struct {
			Status string `json:"status"`
		}
		require.NoError(t, json.Unmarshal(envRetry.Data, &rr))
		assert.Equal(t, "AUTHORIZED", rr.Status)
	})

	// Scenario J: Bank pending (PRJ-003 ...222) -> PENDING -> PAID.
	t.Run("J_BankPendingToPaid", func(t *testing.T) {
		p3 := c.createProject(t, "PRJ-003-"+runID, "Drainase Jalan Utama", "009", "5556667222", 600000000, []map[string]any{
			{"milestone_id": "M1", "seq": 1, "name": "Tahap 1", "amount": 300000000, "required_progress": 50},
			{"milestone_id": "M2", "seq": 2, "name": "Tahap 2", "amount": 300000000, "required_progress": 100},
		})
		c.setProgress(t, p3, "M1", 50)
		docs := c.uploadStandardDocs(t, p3, "M1", "j-"+runID)

		st, env := c.doJSON(t, http.MethodPost, "/api/v1/projects/"+p3+"/disbursements?wait=true", c.adminToken, map[string]any{
			"milestone_id":    "M1",
			"amount":          300000000,
			"invoice_number":  "INV/J/" + runID,
			"beneficiary":     map[string]string{"bank_code": "009", "account_number": "5556667222", "account_name": "CV KONTRAKTOR"},
			"document_hashes": docs,
		}, map[string]string{"Idempotency-Key": "e2e-J-" + runID})
		require.Equal(t, http.StatusOK, st)
		var r struct {
			PaymentID string `json:"payment_id"`
		}
		require.NoError(t, json.Unmarshal(env.Data, &r))

		detail := c.waitPaymentStatus(t, r.PaymentID, "PAID", 25*time.Second)
		statuses := []string{}
		for _, h := range detail.History {
			statuses = append(statuses, h.Status)
		}
		assert.Contains(t, statuses, "PENDING")
		assert.Contains(t, statuses, "PAID")
	})

	// Scenario K: Bank timeout (PRJ-004 ...333) -> UNKNOWN -> PAID via inquiry; mockbank transfers=1, attempts>1.
	t.Run("K_BankTimeoutUnknownToPaid", func(t *testing.T) {
		p4 := c.createProject(t, "PRJ-004-"+runID, "Lampu Jalan Tenaga Surya", "014", "1112223333", 400000000, []map[string]any{
			{"milestone_id": "M1", "seq": 1, "name": "Tahap 1", "amount": 200000000, "required_progress": 50},
			{"milestone_id": "M2", "seq": 2, "name": "Tahap 2", "amount": 200000000, "required_progress": 100},
		})
		c.setProgress(t, p4, "M1", 50)
		docs := c.uploadStandardDocs(t, p4, "M1", "k-"+runID)

		st, env := c.doJSON(t, http.MethodPost, "/api/v1/projects/"+p4+"/disbursements?wait=true", c.adminToken, map[string]any{
			"milestone_id":    "M1",
			"amount":          200000000,
			"invoice_number":  "INV/K/" + runID,
			"beneficiary":     map[string]string{"bank_code": "014", "account_number": "1112223333", "account_name": "CV KONTRAKTOR"},
			"document_hashes": docs,
		}, map[string]string{"Idempotency-Key": "e2e-K-" + runID})
		require.Equal(t, http.StatusOK, st)
		var r struct {
			PaymentID string `json:"payment_id"`
		}
		require.NoError(t, json.Unmarshal(env.Data, &r))

		detail := c.waitPaymentStatus(t, r.PaymentID, "PAID", 35*time.Second)
		statuses := []string{}
		for _, h := range detail.History {
			statuses = append(statuses, h.Status)
		}
		assert.Contains(t, statuses, "UNKNOWN")
		assert.Contains(t, statuses, "PAID")

		dbg := c.getMockBankDebug(t)
		matches := 0
		attempts := 0
		for _, tr := range dbg.Transfers {
			if tr.ReferenceID == r.PaymentID {
				matches++
				attempts = tr.Attempts
			}
		}
		assert.Equal(t, 1, matches)
		assert.Greater(t, attempts, 1)
	})

	// Scenario L: Bank 503 (...444) -> Retry -> PAID; attempts = 3.
	t.Run("L_Bank503RetryToPaid", func(t *testing.T) {
		p5 := c.createProject(t, "PRJ-005-"+runID, "Renovasi Sekolah Dasar", "014", "9998887444", 300000000, []map[string]any{
			{"milestone_id": "M1", "seq": 1, "name": "Tahap 1", "amount": 150000000, "required_progress": 50},
			{"milestone_id": "M2", "seq": 2, "name": "Tahap 2", "amount": 150000000, "required_progress": 100},
		})
		c.setProgress(t, p5, "M1", 50)
		docs := c.uploadStandardDocs(t, p5, "M1", "l-"+runID)

		st, env := c.doJSON(t, http.MethodPost, "/api/v1/projects/"+p5+"/disbursements?wait=true", c.adminToken, map[string]any{
			"milestone_id":    "M1",
			"amount":          150000000,
			"invoice_number":  "INV/L/" + runID,
			"beneficiary":     map[string]string{"bank_code": "014", "account_number": "9998887444", "account_name": "CV KONTRAKTOR"},
			"document_hashes": docs,
		}, map[string]string{"Idempotency-Key": "e2e-L-" + runID})
		require.Equal(t, http.StatusOK, st)
		var r struct {
			PaymentID string `json:"payment_id"`
		}
		require.NoError(t, json.Unmarshal(env.Data, &r))

		c.waitPaymentStatus(t, r.PaymentID, "PAID", 20*time.Second)

		dbg := c.getMockBankDebug(t)
		attempts := 0
		for _, tr := range dbg.Transfers {
			if tr.ReferenceID == r.PaymentID {
				attempts = tr.Attempts
			}
		}
		assert.Equal(t, 3, attempts)
	})

	// Scenario P: Citizen report + QR PNG + public summary without contact PII.
	t.Run("P_CitizenReportAndQR", func(t *testing.T) {
		var buf bytes.Buffer
		w := multipart.NewWriter(&buf)
		require.NoError(t, w.WriteField("project_id", prj1ID))
		require.NoError(t, w.WriteField("category", "QUALITY"))
		require.NoError(t, w.WriteField("description", "Pekerjaan pondasi perlu pengawasan tambahan"))
		require.NoError(t, w.WriteField("contact", "081234567890"))
		part, err := w.CreateFormFile("photo", "citizen.png")
		require.NoError(t, err)
		_, err = part.Write(fixturePNG)
		require.NoError(t, err)
		require.NoError(t, w.Close())

		req, err := http.NewRequest(http.MethodPost, c.apiURL+"/api/v1/reports?wait=true", &buf)
		require.NoError(t, err)
		req.Header.Set("Content-Type", w.FormDataContentType())
		resp, err := c.httpClient.Do(req)
		require.NoError(t, err)
		rawRep, err := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		require.NoError(t, err)
		require.Equal(t, http.StatusCreated, resp.StatusCode, string(rawRep))
		assert.NotContains(t, string(rawRep), "081234567890")

		stQR, ctQR, qrBytes := c.doRawGet(t, "/api/v1/projects/"+prj1ID+"/qr.png")
		require.Equal(t, http.StatusOK, stQR)
		assert.Equal(t, "image/png", ctQR)
		assert.True(t, bytes.HasPrefix(qrBytes, []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}))

		stPub, _, pubBytes := c.doRawGet(t, "/api/v1/public/projects/"+prj1ID)
		require.Equal(t, http.StatusOK, stPub)
		assert.Contains(t, string(pubBytes), "******7000")
		assert.NotContains(t, string(pubBytes), "1234567000")
		assert.NotContains(t, string(pubBytes), "081234567890")
		assert.NotContains(t, string(pubBytes), `"contact"`)
		var pubEnv apiEnvelope
		require.NoError(t, json.Unmarshal(pubBytes, &pubEnv))
		var pubData struct {
			TotalReports int `json:"total_reports"`
		}
		require.NoError(t, json.Unmarshal(pubEnv.Data, &pubData))
		assert.GreaterOrEqual(t, pubData.TotalReports, 1)
	})

	// Scenario Q: Document verification (original registered=true, 1-byte modified registered=false).
	t.Run("Q_DocumentVerify", func(t *testing.T) {
		verifyBytes := func(content []byte) map[string]any {
			var buf bytes.Buffer
			w := multipart.NewWriter(&buf)
			part, err := w.CreateFormFile("file", "doc.pdf")
			require.NoError(t, err)
			_, err = part.Write(content)
			require.NoError(t, err)
			require.NoError(t, w.Close())

			req, err := http.NewRequest(http.MethodPost, c.apiURL+"/api/v1/documents/verify", &buf)
			require.NoError(t, err)
			req.Header.Set("Content-Type", w.FormDataContentType())
			resp, err := c.httpClient.Do(req)
			require.NoError(t, err)
			raw, err := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			require.NoError(t, err)
			require.Equal(t, http.StatusOK, resp.StatusCode)
			var env apiEnvelope
			require.NoError(t, json.Unmarshal(raw, &env))
			var out map[string]any
			require.NoError(t, json.Unmarshal(env.Data, &out))
			return out
		}

		resOrig := verifyBytes(m1InvoiceBytes)
		assert.Equal(t, true, resOrig["registered"])
		assert.Equal(t, prj1ID, resOrig["project_id"])
		assert.Equal(t, "M1", resOrig["milestone_id"])

		tampered := append([]byte{}, m1InvoiceBytes...)
		tampered[len(tampered)-1] ^= 0x01
		resMod := verifyBytes(tampered)
		assert.Equal(t, false, resMod["registered"])
	})

	// Scenario M: Follower down (stop node3, commit 3 txs, start node3 -> syncs head hash == node1).
	t.Run("M_FollowerDownAndSync", func(t *testing.T) {
		out, err := c.runCmd("docker", "compose", "stop", "node3")
		require.NoError(t, err, out)
		defer func() {
			_, _ = c.runCmd("docker", "compose", "start", "node3")
		}()

		for i := range 3 {
			c.createProject(t, fmt.Sprintf("PRJ-M%d-%s", i, runID), fmt.Sprintf("Follower Down %d", i), "002", "1234567000", 100000000, []map[string]any{
				{"milestone_id": "M1", "seq": 1, "name": "T1", "amount": 100000000, "required_progress": 100},
			})
		}

		out, err = c.runCmd("docker", "compose", "start", "node3")
		require.NoError(t, err, out)

		require.Eventually(t, func() bool {
			st, env := c.doJSON(t, http.MethodGet, "/api/v1/explorer/nodes", "", nil, nil)
			if st != http.StatusOK {
				return false
			}
			var nodes []struct {
				NodeID   string `json:"node_id"`
				Online   bool   `json:"online"`
				Height   uint64 `json:"height"`
				HeadHash string `json:"head_hash"`
			}
			if json.Unmarshal(env.Data, &nodes) != nil {
				return false
			}
			byID := map[string]struct {
				online bool
				height uint64
				hash   string
			}{}
			for _, n := range nodes {
				byID[n.NodeID] = struct {
					online bool
					height uint64
					hash   string
				}{n.Online, n.Height, n.HeadHash}
			}
			n1, ok1 := byID["node1"]
			n3, ok3 := byID["node3"]
			return ok1 && ok3 && n1.online && n3.online && n1.height == n3.height && n1.hash == n3.hash && n1.height > 0
		}, 25*time.Second, 500*time.Millisecond)
	})

	// Scenario N: Leader down (stop node1 -> 503 ERR_LEADER_UNAVAILABLE; start node1 -> submit succeeds).
	t.Run("N_LeaderDownReturns503AndRecovers", func(t *testing.T) {
		out, err := c.runCmd("docker", "compose", "stop", "node1")
		require.NoError(t, err, out)

		stDown, envDown := c.doJSON(t, http.MethodPost, "/api/v1/projects/"+prj1ID+"/freeze", c.audToken, map[string]string{"reason": "leader down check"}, nil)
		assert.Equal(t, http.StatusServiceUnavailable, stDown)
		require.NotNil(t, envDown.Error)
		assert.Equal(t, "ERR_LEADER_UNAVAILABLE", envDown.Error.Code)

		out, err = c.runCmd("docker", "compose", "start", "node1")
		require.NoError(t, err, out)

		// Wait until node1 reports online.
		require.Eventually(t, func() bool {
			st, env := c.doJSON(t, http.MethodGet, "/api/v1/explorer/nodes", "", nil, nil)
			if st != http.StatusOK {
				return false
			}
			var nodes []struct {
				NodeID string `json:"node_id"`
				Online bool   `json:"online"`
			}
			if json.Unmarshal(env.Data, &nodes) != nil {
				return false
			}
			for _, n := range nodes {
				if n.NodeID == "node1" && n.Online {
					return true
				}
			}
			return false
		}, 25*time.Second, 500*time.Millisecond)

		// Submit succeeds again once leader is back!
		c.createProject(t, "PRJ-N-"+runID, "Leader Recovered Project", "002", "1234567000", 100000000, []map[string]any{
			{"milestone_id": "M1", "seq": 1, "name": "T1", "amount": 100000000, "required_progress": 100},
		})
	})

	// Scenario O: Append-only trigger rejects normal UPDATE; bypass tamper detected at exact height on node2 while node1 stays valid.
	t.Run("O_TamperTriggerAndVerify", func(t *testing.T) {
		outUpdate, errUpdate := c.runCmd("docker", "compose", "exec", "-T", "postgres",
			"psql", "-U", "chain", "-d", "node2", "-v", "ON_ERROR_STOP=1",
			"-c", "UPDATE blocks SET proposer = 'evil' WHERE height = 1;")
		require.Error(t, errUpdate, "ordinary UPDATE on blocks must be rejected by trigger")
		assert.Contains(t, strings.ToLower(outUpdate), "append-only")

		outTamper, errTamper := c.runCmd("bash", "scripts/tamper.sh", "node2", "1")
		require.NoError(t, errTamper, outTamper)

		st2, env2 := c.doJSON(t, http.MethodGet, "/api/v1/explorer/verify?node=node2", "", nil, nil)
		require.Equal(t, http.StatusOK, st2)
		var v2 struct {
			Valid              bool    `json:"valid"`
			FirstInvalidHeight *uint64 `json:"first_invalid_height"`
		}
		require.NoError(t, json.Unmarshal(env2.Data, &v2))
		assert.False(t, v2.Valid)
		require.NotNil(t, v2.FirstInvalidHeight)
		assert.Equal(t, uint64(1), *v2.FirstInvalidHeight)

		st1, env1 := c.doJSON(t, http.MethodGet, "/api/v1/explorer/verify?node=node1", "", nil, nil)
		require.Equal(t, http.StatusOK, st1)
		var v1 struct {
			Valid bool `json:"valid"`
		}
		require.NoError(t, json.Unmarshal(env1.Data, &v1))
		assert.True(t, v1.Valid)
	})
}
