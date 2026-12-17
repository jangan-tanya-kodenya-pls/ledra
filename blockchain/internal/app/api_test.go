package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"golang-blockchain/internal/app"
	"golang-blockchain/internal/blockchain"
	"golang-blockchain/internal/config"
	internalhttp "golang-blockchain/internal/http"
	"golang-blockchain/internal/nodeclient"
	"golang-blockchain/internal/smartcontract"
	"golang-blockchain/internal/storage/postgres"
)

type memAPIStore struct {
	mu      sync.Mutex
	users   map[string]postgres.User
	idem    map[string]postgres.IdempotencyRecord
	files   map[string]postgres.FileRecord
	reports []postgres.CitizenReportRecord
}

func newMemAPIStore() *memAPIStore {
	return &memAPIStore{
		users:   map[string]postgres.User{},
		idem:    map[string]postgres.IdempotencyRecord{},
		files:   map[string]postgres.FileRecord{},
		reports: []postgres.CitizenReportRecord{},
	}
}

func (s *memAPIStore) Ping(_ context.Context) error { return nil }

func (s *memAPIStore) UpsertUser(_ context.Context, u postgres.User) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.users[u.Username] = u
	return nil
}

func (s *memAPIStore) GetUserByUsername(_ context.Context, username string) (postgres.User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.users[username]
	if !ok {
		return postgres.User{}, postgres.ErrNotFound
	}
	return u, nil
}

func (s *memAPIStore) GetIdempotencyKey(_ context.Context, actor, key string) (postgres.IdempotencyRecord, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.idem[actor+"\x00"+key]
	return rec, ok, nil
}

func (s *memAPIStore) InsertIdempotencyKey(_ context.Context, rec postgres.IdempotencyRecord) (postgres.IdempotencyRecord, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	k := rec.Actor + "\x00" + rec.Key
	if existing, ok := s.idem[k]; ok {
		return existing, false, nil
	}
	s.idem[k] = rec
	return rec, true, nil
}

func (s *memAPIStore) UpsertFile(_ context.Context, f postgres.FileRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.files[f.SHA256]; !ok {
		s.files[f.SHA256] = f
	}
	return nil
}

func (s *memAPIStore) GetFileBySHA256(_ context.Context, sha256Hex string) (postgres.FileRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, ok := s.files[sha256Hex]
	if !ok {
		return postgres.FileRecord{}, postgres.ErrNotFound
	}
	return f, nil
}

func (s *memAPIStore) CreateCitizenReport(_ context.Context, rep postgres.CitizenReportRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	rep.CreatedAt = time.Now().UTC()
	s.reports = append(s.reports, rep)
	return nil
}

func (s *memAPIStore) UpdateCitizenReportTxHash(_ context.Context, id, txHash string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.reports {
		if s.reports[i].ID == id {
			h := txHash
			s.reports[i].TxHash = &h
		}
	}
	return nil
}

func (s *memAPIStore) ListCitizenReportsByProject(_ context.Context, projectID string, limit, offset int) ([]postgres.CitizenReportRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	filtered := []postgres.CitizenReportRecord{}
	for _, r := range s.reports {
		if r.ProjectID == projectID {
			filtered = append(filtered, r)
		}
	}
	if offset >= len(filtered) {
		return []postgres.CitizenReportRecord{}, nil
	}
	end := offset + limit
	if end > len(filtered) {
		end = len(filtered)
	}
	return filtered[offset:end], nil
}

type fakeNodeClient struct {
	mu          sync.Mutex
	submitCount int
	submitted   []blockchain.Transaction
	txStatuses  map[string]nodeclient.TxStatusResponse
	projects    map[string]*smartcontract.Project
	payments    map[string]*smartcontract.Payment
	documents   map[string]*smartcontract.Document
	blocks      []blockchain.Block
}

func newFakeNodeClient() *fakeNodeClient {
	proj := &smartcontract.Project{
		ID:            "prj-1",
		Code:          "PRJ-001",
		Name:          "Jembatan Sukamaju",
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
		Milestones: []smartcontract.Milestone{
			{ID: "M1", Seq: 1, Name: "Pondasi", Amount: 450000000, RequiredProgress: 30, RequiredDocTypes: smartcontract.DefaultRequiredDocTypes(false)},
		},
		ReportCount: map[string]int{},
	}
	pay := &smartcontract.Payment{
		ID:          "pay-1",
		ProjectID:   "prj-1",
		MilestoneID: "M1",
		Amount:      450000000,
		Beneficiary: smartcontract.Beneficiary{BankCode: "002", AccountNumber: "1234567000", AccountName: "CV MAJU JAYA"},
		Status:      smartcontract.PaymentStatusPaid,
		History:     []smartcontract.StatusChange{},
	}
	rawPayload, _ := json.Marshal(smartcontract.DisbursementRequestedPayload{
		ProjectID:     "prj-1",
		MilestoneID:   "M1",
		Amount:        450000000,
		InvoiceNumber: "INV-1",
		Beneficiary:   smartcontract.Beneficiary{BankCode: "002", AccountNumber: "1234567000", AccountName: "CV MAJU JAYA"},
	})
	sampleTx := blockchain.Transaction{
		Hash:    blockchain.HashBytes([]byte("sample-tx")),
		Type:    blockchain.TxDisbursementRequested,
		Payload: rawPayload,
	}
	b0 := blockchain.Block{
		Height:       0,
		Hash:         blockchain.HashBytes([]byte("b0")),
		Transactions: []blockchain.Transaction{},
		Receipts:     []blockchain.Receipt{},
		Signatures:   []blockchain.Vote{},
	}
	b1 := blockchain.Block{
		Height:       1,
		Hash:         blockchain.HashBytes([]byte("b1")),
		Transactions: []blockchain.Transaction{sampleTx},
		Receipts:     []blockchain.Receipt{{TxHash: sampleTx.Hash, Status: blockchain.ReceiptAccepted, Codes: []string{}}},
		Signatures:   []blockchain.Vote{},
	}

	return &fakeNodeClient{
		submitted: []blockchain.Transaction{},
		txStatuses: map[string]nodeclient.TxStatusResponse{
			sampleTx.Hash: {
				Status:      "COMMITTED",
				BlockHeight: 1,
				Tx:          sampleTx,
				Receipt:     &blockchain.Receipt{TxHash: sampleTx.Hash, Status: blockchain.ReceiptAccepted, Codes: []string{}},
			},
		},
		projects:  map[string]*smartcontract.Project{"prj-1": proj},
		payments:  map[string]*smartcontract.Payment{"pay-1": pay},
		documents: map[string]*smartcontract.Document{},
		blocks:    []blockchain.Block{b0, b1},
	}
}

func (f *fakeNodeClient) NodeURLs() []string {
	return []string{"http://node1:9000", "http://node2:9000"}
}
func (f *fakeNodeClient) PingAny(context.Context) error { return nil }

func (f *fakeNodeClient) SubmitTx(_ context.Context, tx blockchain.Transaction) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.submitCount++
	f.submitted = append(f.submitted, tx)

	ev := ""
	if tx.Type == blockchain.TxDisbursementRequested {
		ev = blockchain.EventPaymentAuthorized
	}
	if tx.Type == blockchain.TxDocumentRegistered {
		var dp smartcontract.DocumentRegisteredPayload
		if json.Unmarshal(tx.Payload, &dp) == nil {
			f.documents[dp.SHA256] = &smartcontract.Document{
				SHA256:      dp.SHA256,
				ProjectID:   dp.ProjectID,
				MilestoneID: dp.MilestoneID,
				DocType:     dp.DocType,
				FileName:    dp.FileName,
				Mime:        dp.Mime,
				SizeBytes:   dp.SizeBytes,
				TxHash:      tx.Hash,
				BlockHeight: 2,
			}
		}
	}

	rec := &blockchain.Receipt{
		TxHash: tx.Hash,
		Status: blockchain.ReceiptAccepted,
		Codes:  []string{},
		Event:  ev,
	}
	f.txStatuses[tx.Hash] = nodeclient.TxStatusResponse{
		Status:      "COMMITTED",
		BlockHeight: 2,
		Tx:          tx,
		Receipt:     rec,
	}
	return tx.Hash, nil
}

func (f *fakeNodeClient) GetTx(_ context.Context, hash string) (nodeclient.TxStatusResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	r, ok := f.txStatuses[hash]
	if !ok {
		return nodeclient.TxStatusResponse{}, nodeclient.ErrNotFound
	}
	return r, nil
}

func (f *fakeNodeClient) GetHead(_ context.Context, peerURL string) (blockchain.HeadInfo, error) {
	return blockchain.HeadInfo{NodeID: "node1", LeaderID: "node1", Height: 1, Hash: f.blocks[1].Hash}, nil
}

func (f *fakeNodeClient) GetAnyHead(ctx context.Context) (blockchain.HeadInfo, error) {
	return f.GetHead(ctx, "http://node1:9000")
}

func (f *fakeNodeClient) GetValidators(context.Context) (nodeclient.ValidatorsResponse, error) {
	return nodeclient.ValidatorsResponse{
		ValidatorSetSnapshot: blockchain.ValidatorSetSnapshot{
			Quorum:     2,
			Validators: []blockchain.ValidatorInfo{{ID: "node1"}, {ID: "node2"}, {ID: "node3"}},
		},
		SlotLeader: "node1",
	}, nil
}

func (f *fakeNodeClient) VerifyChain(_ context.Context, _ string) (blockchain.VerifyResult, error) {
	return blockchain.VerifyResult{Valid: true, Height: 1}, nil
}

func (f *fakeNodeClient) GetRangeBlocks(_ context.Context, from uint64, limit int) ([]blockchain.Block, error) {
	out := []blockchain.Block{}
	for _, b := range f.blocks {
		if b.Height >= from && len(out) < limit {
			out = append(out, b)
		}
	}
	return out, nil
}

func (f *fakeNodeClient) GetBlock(_ context.Context, height uint64) (blockchain.Block, error) {
	if int(height) >= len(f.blocks) {
		return blockchain.Block{}, nodeclient.ErrNotFound
	}
	return f.blocks[height], nil
}

func (f *fakeNodeClient) SimulateTx(_ context.Context, tx blockchain.Transaction) (blockchain.Receipt, error) {
	return blockchain.Receipt{TxHash: tx.Hash, Status: blockchain.ReceiptAccepted, Codes: []string{}}, nil
}

func (f *fakeNodeClient) ListProjects(_ context.Context) ([]*smartcontract.Project, error) {
	out := make([]*smartcontract.Project, 0, len(f.projects))
	for _, p := range f.projects {
		out = append(out, p)
	}
	return out, nil
}

func (f *fakeNodeClient) GetProject(_ context.Context, id string) (*smartcontract.Project, error) {
	p, ok := f.projects[id]
	if !ok {
		return nil, nodeclient.ErrNotFound
	}
	return p, nil
}

func (f *fakeNodeClient) GetProjectTxs(_ context.Context, _ string) ([]blockchain.TxLocation, error) {
	return []blockchain.TxLocation{}, nil
}

func (f *fakeNodeClient) GetProjectDocuments(_ context.Context, _ string) ([]*smartcontract.Document, error) {
	return []*smartcontract.Document{}, nil
}

func (f *fakeNodeClient) GetRejections(_ context.Context, _ string) ([]blockchain.TxLocation, error) {
	return []blockchain.TxLocation{}, nil
}

func (f *fakeNodeClient) ListPayments(_ context.Context, _, _ string) ([]*smartcontract.Payment, error) {
	out := make([]*smartcontract.Payment, 0, len(f.payments))
	for _, p := range f.payments {
		out = append(out, p)
	}
	return out, nil
}

func (f *fakeNodeClient) GetPayment(_ context.Context, id string) (*smartcontract.Payment, error) {
	p, ok := f.payments[id]
	if !ok {
		return nil, nodeclient.ErrNotFound
	}
	return p, nil
}

func (f *fakeNodeClient) GetDocument(_ context.Context, sha256Hex string) (*smartcontract.Document, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	d, ok := f.documents[sha256Hex]
	if !ok {
		return nil, nodeclient.ErrNotFound
	}
	return d, nil
}

type apiHarness struct {
	api          *app.APIApp
	nodes        *fakeNodeClient
	store        *memAPIStore
	adminToken   string
	auditorToken string
}

func newAPIHarness(t *testing.T, maxUploadMB int64, ratePerMin int) *apiHarness {
	t.Helper()
	_, priv := blockchain.DeterministicKeyPair("golang-blockchain-dev", "api-gateway")
	store := newMemAPIStore()
	nodes := newFakeNodeClient()

	apiApp := app.NewAPIApp(app.APIDeps{
		ChainID:           "golang-blockchain-dev",
		SignerID:          "api-gateway",
		SignerPrivKey:     priv,
		JWTSecret:         "test-jwt-secret-must-be-at-least-32-chars",
		JWTTTL:            time.Hour,
		UploadDir:         t.TempDir(),
		MaxUploadMB:       maxUploadMB,
		PublicBaseURL:     "http://localhost:8080",
		CitizenRatePerMin: ratePerMin,
		TxWaitTimeout:     time.Second,
		TxPollInterval:    10 * time.Millisecond,
		Store:             store,
		Nodes:             nodes,
		Logger:            slog.New(slog.NewTextHandler(io.Discard, nil)),
	})

	require.NoError(t, apiApp.Auth.SeedUsers(context.Background(), []config.SeedUser{
		{Username: "admin", Password: "admin123", Role: "ADMIN"},
		{Username: "auditor", Password: "auditor123", Role: "AUDITOR"},
	}))

	adminResp, err := apiApp.Auth.Login(context.Background(), "admin", "admin123")
	require.NoError(t, err)
	auditorResp, err := apiApp.Auth.Login(context.Background(), "auditor", "auditor123")
	require.NoError(t, err)

	return &apiHarness{
		api:          apiApp,
		nodes:        nodes,
		store:        store,
		adminToken:   adminResp.Token,
		auditorToken: auditorResp.Token,
	}
}

func doJSONReq(t *testing.T, h http.Handler, method, path, token string, body any, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	var r io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		require.NoError(t, err)
		r = bytes.NewReader(raw)
	}
	req := httptest.NewRequest(method, path, r)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestAPIAccessControlMatrix(t *testing.T) {
	t.Parallel()

	h := newAPIHarness(t, 1, 100)
	fakeHash := blockchain.HashBytes([]byte("missing-doc"))

	// Access matrix: endpoint x {anon, ADMIN, AUDITOR}.
	matrix := []struct {
		name           string
		method         string
		path           string
		anonStatus     int
		adminAllowed   bool
		auditorAllowed bool
	}{
		{"create project", http.MethodPost, "/api/v1/projects", http.StatusUnauthorized, true, false},
		{"list projects", http.MethodGet, "/api/v1/projects", http.StatusOK, true, true},
		{"get project", http.MethodGet, "/api/v1/projects/prj-1", http.StatusOK, true, true},
		{"update progress", http.MethodPost, "/api/v1/projects/prj-1/milestones/M1/progress", http.StatusUnauthorized, true, false},
		{"upload document", http.MethodPost, "/api/v1/projects/prj-1/documents", http.StatusUnauthorized, true, false},
		{"list documents", http.MethodGet, "/api/v1/projects/prj-1/documents", http.StatusOK, true, true},
		{"download document", http.MethodGet, "/api/v1/documents/" + fakeHash, http.StatusUnauthorized, true, true},
		{"submit disbursement", http.MethodPost, "/api/v1/projects/prj-1/disbursements", http.StatusUnauthorized, true, false},
		{"simulate disbursement", http.MethodPost, "/api/v1/projects/prj-1/disbursements/simulate", http.StatusUnauthorized, true, false},
		{"list project payments", http.MethodGet, "/api/v1/projects/prj-1/payments", http.StatusOK, true, true},
		{"get payment", http.MethodGet, "/api/v1/payments/pay-1", http.StatusOK, true, true},
		{"freeze project", http.MethodPost, "/api/v1/projects/prj-1/freeze", http.StatusUnauthorized, false, true},
		{"unfreeze project", http.MethodPost, "/api/v1/projects/prj-1/unfreeze", http.StatusUnauthorized, false, true},
		{"qr code", http.MethodGet, "/api/v1/projects/prj-1/qr.png", http.StatusOK, true, true},
		{"public summary", http.MethodGet, "/api/v1/public/projects/prj-1", http.StatusOK, true, true},
		{"list reports", http.MethodGet, "/api/v1/projects/prj-1/reports", http.StatusOK, true, true},
		{"explorer blocks", http.MethodGet, "/api/v1/explorer/blocks", http.StatusOK, true, true},
		{"explorer block 0", http.MethodGet, "/api/v1/explorer/blocks/0", http.StatusOK, true, true},
		{"explorer verify", http.MethodGet, "/api/v1/explorer/verify?node=node1", http.StatusOK, true, true},
		{"explorer nodes", http.MethodGet, "/api/v1/explorer/nodes", http.StatusOK, true, true},
		{"explorer validators", http.MethodGet, "/api/v1/explorer/validators", http.StatusOK, true, true},
		{"audit trail", http.MethodGet, "/api/v1/audit/projects/prj-1/trail", http.StatusUnauthorized, true, true},
		{"audit rejections", http.MethodGet, "/api/v1/audit/rejections", http.StatusUnauthorized, true, true},
	}

	for _, tc := range matrix {
		t.Run(tc.name, func(t *testing.T) {
			recAnon := doJSONReq(t, h.api.Router, tc.method, tc.path, "", nil, nil)
			assert.Equal(t, tc.anonStatus, recAnon.Code, "anon status mismatch")

			recAdmin := doJSONReq(t, h.api.Router, tc.method, tc.path, h.adminToken, nil, nil)
			if tc.adminAllowed {
				assert.NotEqual(t, http.StatusUnauthorized, recAdmin.Code)
				assert.NotEqual(t, http.StatusForbidden, recAdmin.Code)
			} else {
				assert.Equal(t, http.StatusForbidden, recAdmin.Code)
			}

			recAud := doJSONReq(t, h.api.Router, tc.method, tc.path, h.auditorToken, nil, nil)
			if tc.auditorAllowed {
				assert.NotEqual(t, http.StatusUnauthorized, recAud.Code)
				assert.NotEqual(t, http.StatusForbidden, recAud.Code)
			} else {
				assert.Equal(t, http.StatusForbidden, recAud.Code)
			}
		})
	}
}

func TestDisbursementIdempotency(t *testing.T) {
	t.Parallel()

	h := newAPIHarness(t, 1, 10)
	body := map[string]any{
		"milestone_id":    "M1",
		"amount":          450000000,
		"invoice_number":  "INV/2026/001",
		"beneficiary":     map[string]string{"bank_code": "002", "account_number": "1234567000", "account_name": "CV MAJU JAYA"},
		"document_hashes": []string{},
	}

	// Missing Idempotency-Key -> 400.
	recNoKey := doJSONReq(t, h.api.Router, http.MethodPost, "/api/v1/projects/prj-1/disbursements", h.adminToken, body, nil)
	assert.Equal(t, http.StatusBadRequest, recNoKey.Code)

	// First request with key -> submitted once.
	headers := map[string]string{"Idempotency-Key": "idem-key-1"}
	rec1 := doJSONReq(t, h.api.Router, http.MethodPost, "/api/v1/projects/prj-1/disbursements?wait=true", h.adminToken, body, headers)
	require.Equal(t, http.StatusOK, rec1.Code)
	var env1 struct {
		Data map[string]any `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec1.Body.Bytes(), &env1))
	payID1 := env1.Data["payment_id"].(string)
	assert.NotEmpty(t, payID1)

	// Identical repeat with same key -> exact same payment_id, still only 1 SubmitTx!
	rec2 := doJSONReq(t, h.api.Router, http.MethodPost, "/api/v1/projects/prj-1/disbursements?wait=true", h.adminToken, body, headers)
	require.Equal(t, http.StatusOK, rec2.Code)
	var env2 struct {
		Data map[string]any `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec2.Body.Bytes(), &env2))
	assert.Equal(t, payID1, env2.Data["payment_id"])
	assert.Equal(t, 1, h.nodes.submitCount)

	// Different body with same key -> 409 ERR_IDEMPOTENCY_CONFLICT.
	bodyDiff := map[string]any{
		"milestone_id":    "M1",
		"amount":          500000000,
		"invoice_number":  "INV/2026/002",
		"beneficiary":     map[string]string{"bank_code": "002", "account_number": "1234567000", "account_name": "CV MAJU JAYA"},
		"document_hashes": []string{},
	}
	recConflict := doJSONReq(t, h.api.Router, http.MethodPost, "/api/v1/projects/prj-1/disbursements", h.adminToken, bodyDiff, headers)
	assert.Equal(t, http.StatusConflict, recConflict.Code)
	assert.Contains(t, recConflict.Body.String(), internalhttp.ErrIdempotencyConflict)
}

func TestDocumentUploadLimitsMIMEAndVerify(t *testing.T) {
	t.Parallel()

	h := newAPIHarness(t, 1, 10) // 1 MB limit
	pdfBytes := []byte("%PDF-1.4\n1 0 obj\n<<>>\nendobj\ntrailer\n<<>>\n%%EOF\n")

	upload := func(fileName string, content []byte) *httptest.ResponseRecorder {
		var buf bytes.Buffer
		w := multipart.NewWriter(&buf)
		_ = w.WriteField("milestone_id", "M1")
		_ = w.WriteField("doc_type", "INVOICE")
		part, err := w.CreateFormFile("file", fileName)
		require.NoError(t, err)
		_, err = part.Write(content)
		require.NoError(t, err)
		require.NoError(t, w.Close())

		req := httptest.NewRequest(http.MethodPost, "/api/v1/projects/prj-1/documents?wait=true", &buf)
		req.Header.Set("Content-Type", w.FormDataContentType())
		req.Header.Set("Authorization", "Bearer "+h.adminToken)
		rec := httptest.NewRecorder()
		h.api.Router.ServeHTTP(rec, req)
		return rec
	}

	// Unsupported MIME (plain text) -> 415.
	recMime := upload("notes.txt", []byte("plain text is not allowed"))
	assert.Equal(t, http.StatusUnsupportedMediaType, recMime.Code)

	// Too large (> 1 MB) -> 413.
	oversized := append([]byte("%PDF-1.4\n"), bytes.Repeat([]byte("A"), 1024*1024+10)...)
	recLarge := upload("big.pdf", oversized)
	assert.Equal(t, http.StatusRequestEntityTooLarge, recLarge.Code)

	// Valid PDF upload -> 200 with exact sha256.
	recOK := upload("invoice.pdf", pdfBytes)
	require.Equal(t, http.StatusOK, recOK.Code)
	expectedSHA := blockchain.HashBytes(pdfBytes)
	assert.Contains(t, recOK.Body.String(), expectedSHA)

	// Download as auditor returns exact bytes.
	recDL := doJSONReq(t, h.api.Router, http.MethodGet, "/api/v1/documents/"+expectedSHA, h.auditorToken, nil, nil)
	require.Equal(t, http.StatusOK, recDL.Code)
	assert.Equal(t, pdfBytes, recDL.Body.Bytes())

	// Verify exact file -> registered=true; modified 1 byte -> registered=false.
	verify := func(content []byte) map[string]any {
		var buf bytes.Buffer
		w := multipart.NewWriter(&buf)
		part, err := w.CreateFormFile("file", "check.pdf")
		require.NoError(t, err)
		_, err = part.Write(content)
		require.NoError(t, err)
		require.NoError(t, w.Close())

		req := httptest.NewRequest(http.MethodPost, "/api/v1/documents/verify", &buf)
		req.Header.Set("Content-Type", w.FormDataContentType())
		rec := httptest.NewRecorder()
		h.api.Router.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)
		var env struct {
			Data map[string]any `json:"data"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &env))
		return env.Data
	}

	v1 := verify(pdfBytes)
	assert.Equal(t, true, v1["registered"])
	assert.Equal(t, "prj-1", v1["project_id"])

	modified := append([]byte{}, pdfBytes...)
	modified[len(modified)-1] = 'X'
	v2 := verify(modified)
	assert.Equal(t, false, v2["registered"])
}

func TestMaskingPIIQRAndCitizenRateLimit(t *testing.T) {
	t.Parallel()

	h := newAPIHarness(t, 1, 3)

	// Public project & explorer endpoints MUST mask account_number -> ******7000.
	publicPaths := []string{
		"/api/v1/projects/prj-1",
		"/api/v1/projects/prj-1/payments",
		"/api/v1/payments/pay-1",
		"/api/v1/public/projects/prj-1",
		"/api/v1/explorer/blocks/1",
		"/api/v1/explorer/tx/" + blockchain.HashBytes([]byte("sample-tx")),
	}
	for _, path := range publicPaths {
		recAnon := doJSONReq(t, h.api.Router, http.MethodGet, path, "", nil, nil)
		require.Equal(t, http.StatusOK, recAnon.Code, path)
		assert.Contains(t, recAnon.Body.String(), "******7000", path)
		assert.NotContains(t, recAnon.Body.String(), "1234567000", path)
	}

	// Auditor receives full unmasked account_number.
	recAud := doJSONReq(t, h.api.Router, http.MethodGet, "/api/v1/explorer/blocks/1", h.auditorToken, nil, nil)
	require.Equal(t, http.StatusOK, recAud.Code)
	assert.Contains(t, recAud.Body.String(), "1234567000")

	// QR endpoint returns valid PNG.
	recQR := doJSONReq(t, h.api.Router, http.MethodGet, "/api/v1/projects/prj-1/qr.png", "", nil, nil)
	require.Equal(t, http.StatusOK, recQR.Code)
	assert.Equal(t, "image/png", recQR.Header().Get("Content-Type"))
	assert.True(t, bytes.HasPrefix(recQR.Body.Bytes(), []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}))

	// Citizen reports: 3 succeed (201) without leaking contact, 4th returns 429 ERR_RATE_LIMITED.
	submitReport := func() *httptest.ResponseRecorder {
		var buf bytes.Buffer
		w := multipart.NewWriter(&buf)
		_ = w.WriteField("project_id", "prj-1")
		_ = w.WriteField("category", "QUALITY")
		_ = w.WriteField("description", "Aspal mulai retak")
		_ = w.WriteField("contact", "081299998888")
		require.NoError(t, w.Close())

		req := httptest.NewRequest(http.MethodPost, "/api/v1/reports?wait=true", &buf)
		req.RemoteAddr = "203.0.113.10:12345"
		req.Header.Set("Content-Type", w.FormDataContentType())
		rec := httptest.NewRecorder()
		h.api.Router.ServeHTTP(rec, req)
		return rec
	}

	for i := range 3 {
		rec := submitReport()
		require.Equal(t, http.StatusCreated, rec.Code, "report %d", i)
		assert.NotContains(t, rec.Body.String(), "081299998888")
		assert.NotContains(t, rec.Body.String(), `"contact"`)
	}

	recLimited := submitReport()
	assert.Equal(t, http.StatusTooManyRequests, recLimited.Code)
	assert.Contains(t, recLimited.Body.String(), internalhttp.ErrRateLimited)

	// Public list of reports never leaks contact PII.
	recList := doJSONReq(t, h.api.Router, http.MethodGet, "/api/v1/projects/prj-1/reports", "", nil, nil)
	require.Equal(t, http.StatusOK, recList.Code)
	assert.NotContains(t, recList.Body.String(), "081299998888")
	assert.NotContains(t, recList.Body.String(), `"contact"`)
}

func TestAPICORS(t *testing.T) {
	t.Parallel()

	_, priv := blockchain.DeterministicKeyPair("golang-blockchain-dev", "api-gateway")
	apiApp := app.NewAPIApp(app.APIDeps{
		ChainID:            "golang-blockchain-dev",
		SignerID:           "api-gateway",
		SignerPrivKey:      priv,
		JWTSecret:          "test-jwt-secret-must-be-at-least-32-chars",
		JWTTTL:             time.Hour,
		UploadDir:          t.TempDir(),
		MaxUploadMB:        10,
		PublicBaseURL:      "http://localhost:8080",
		CitizenRatePerMin:  5,
		TxWaitTimeout:      time.Second,
		TxPollInterval:     10 * time.Millisecond,
		CORSAllowedOrigins: []string{"http://localhost:3000"},
		Store:              newMemAPIStore(),
		Nodes:              newFakeNodeClient(),
		Logger:             slog.New(slog.NewTextHandler(io.Discard, nil)),
	})

	reqOpt := httptest.NewRequest(http.MethodOptions, "/api/v1/projects", nil)
	reqOpt.Header.Set("Origin", "http://localhost:3000")
	reqOpt.Header.Set("Access-Control-Request-Method", "POST")
	reqOpt.Header.Set("Access-Control-Request-Headers", "Authorization, Content-Type, Idempotency-Key")
	recOpt := httptest.NewRecorder()
	apiApp.Router.ServeHTTP(recOpt, reqOpt)
	require.Equal(t, http.StatusNoContent, recOpt.Code)
	assert.Equal(t, "http://localhost:3000", recOpt.Header().Get("Access-Control-Allow-Origin"))

	reqHealth := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	reqHealth.Header.Set("Origin", "http://localhost:3000")
	recHealth := httptest.NewRecorder()
	apiApp.Router.ServeHTTP(recHealth, reqHealth)
	require.Equal(t, http.StatusOK, recHealth.Code)
	assert.Equal(t, "http://localhost:3000", recHealth.Header().Get("Access-Control-Allow-Origin"))
}
