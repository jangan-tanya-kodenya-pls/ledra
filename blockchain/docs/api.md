# Referensi REST API

## 1. Konvensi Umum

- **Base URL:** `http://localhost:8080/api/v1`
- **Format:** JSON dengan envelope konsisten:
  - Sukses: `{"data": ..., "error": null}`
  - Gagal: `{"data": null, "error": {"code": "...", "message": "...", "details": ...}}`
- **Autentikasi:** `Authorization: Bearer <JWT>` (HS256 dari `POST /api/v1/auth/login`).
- **Sinkronisasi Commit (`?wait=true`):** endpoint pembuat transaksi menerima `?wait=true`. API melakukan polling tiap 200 ms hingga transaksi ter-commit (maks `TX_WAIT_TIMEOUT_MS`), lalu membalas `200 OK` beserta receipt. Tanpa `?wait=true` (atau bila timeout), API membalas `202 Accepted` dengan `status: "SUBMITTED"`.
- **Penolakan Smart Contract:** bukan HTTP error! Jika transaksi valid secara kriptografi namun melanggar aturan bisnis, API membalas `200 OK` dengan `status: "REJECTED"` dan daftar `reasons` karena transaksi tetap dicatat on-chain.
- **Masking Publik & Privasi:** request tanpa JWT otomatis memasking setiap field `account_number` (termasuk di payload explorer) menjadi `******7000`. Field `contact` pelapor warga tidak pernah masuk chain maupun response API.
- **Uang:** seluruh nominal berupa integer Rupiah (`int64`), tanpa float.

---

## 2. Daftar Endpoint REST API

| Method | Path | Akses | Ringkasan |
|---|---|---|---|
| `POST` | `/api/v1/auth/login` | Publik | Login dan dapatkan JWT |
| `POST` | `/api/v1/projects` | `ADMIN` | Buat proyek baru (`PROJECT_CREATED`) |
| `GET` | `/api/v1/projects` | Publik | Daftar proyek (`?limit=&offset=`) |
| `GET` | `/api/v1/projects/{id}` | Publik | Detail proyek, pagu, committed, paid, milestone |
| `POST` | `/api/v1/projects/{id}/milestones/{mid}/progress` | `ADMIN` | Perbarui progress fisik milestone |
| `POST` | `/api/v1/projects/{id}/documents` | `ADMIN` | Upload dokumen (PDF/JPEG/PNG) & registrasi hash |
| `GET` | `/api/v1/projects/{id}/documents` | Publik | Daftar metadata dokumen proyek |
| `GET` | `/api/v1/documents/{sha256}` | `ADMIN`, `AUDITOR` | Unduh file dokumen asli |
| `POST` | `/api/v1/documents/verify` | Publik | Verifikasi keaslian file terhadap hash on-chain |
| `POST` | `/api/v1/projects/{id}/disbursements` | `ADMIN` | Ajukan pencairan termin (wajib `Idempotency-Key`) |
| `POST` | `/api/v1/projects/{id}/disbursements/simulate` | `ADMIN` | Dry-run validasi smart contract tanpa membuat tx |
| `GET` | `/api/v1/projects/{id}/payments` | Publik | Daftar pembayaran proyek |
| `GET` | `/api/v1/payments/{payment_id}` | Publik | Status & riwayat transisi pembayaran |
| `POST` | `/api/v1/projects/{id}/freeze` | `AUDITOR` | Bekukan proyek (`PROJECT_FROZEN`) |
| `POST` | `/api/v1/projects/{id}/unfreeze` | `AUDITOR` | Buka pembekuan proyek (`PROJECT_UNFROZEN`) |
| `GET` | `/api/v1/projects/{id}/qr.png` | Publik | QR code PNG menuju ringkasan publik proyek |
| `GET` | `/api/v1/public/projects/{id}` | Publik | Ringkasan proyek untuk warga (target QR) |
| `POST` | `/api/v1/reports` | Publik (rate-limit) | Kirim laporan warga (multipart + foto opsional) |
| `GET` | `/api/v1/projects/{id}/reports` | Publik | Daftar laporan warga proyek (tanpa PII `contact`) |
| `GET` | `/api/v1/explorer/blocks` | Publik | Daftar block terbaru (`?limit=&offset=`) |
| `GET` | `/api/v1/explorer/blocks/{height}` | Publik | Detail block, transaksi, dan receipt |
| `GET` | `/api/v1/explorer/tx/{hash}` | Publik | Detail transaksi (`PENDING` atau `COMMITTED`) |
| `GET` | `/api/v1/explorer/verify?node=node1` | Publik | Verifikasi kriptografi penuh langsung dari Store node |
| `GET` | `/api/v1/explorer/nodes` | Publik | Status online, height, head hash, leader, fork tiap node |
| `GET` | `/api/v1/explorer/validators` | Publik | Validator set on-chain: anggota, kuorum, pendaftar (`applications`), suara persetujuan (`votes`), dan `slot_leader` saat ini |
| `GET` | `/api/v1/audit/projects/{id}/trail` | `ADMIN`, `AUDITOR` | Seluruh transaksi proyek (termasuk `REJECTED`), unmasked |
| `GET` | `/api/v1/audit/rejections?project_id=` | `ADMIN`, `AUDITOR` | Daftar seluruh penolakan smart contract + kode |
| `GET` | `/healthz`, `/readyz` | Publik | Liveness dan readiness probe (DB + min. 1 node) |

---

## 3. Contoh Penggunaan cURL

### 3.1 Login
```bash
TOKEN=$(curl -sf -X POST http://localhost:8080/api/v1/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"username":"admin","password":"admin123"}' | jq -r '.data.token')
```

### 3.2 Buat Proyek
```bash
curl -s -X POST 'http://localhost:8080/api/v1/projects?wait=true' \
  -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{
    "code": "PRJ-001",
    "name": "Pembangunan Jembatan Desa Sukamaju",
    "agency": "Dinas PUPR Kabupaten Contoh",
    "location": "Desa Sukamaju",
    "fiscal_year": 2026,
    "budget_ceiling": 1500000000,
    "contractor": {
      "name": "CV Maju Jaya",
      "bank_code": "002",
      "account_number": "1234567000",
      "account_name": "CV MAJU JAYA"
    },
    "milestones": [
      {"milestone_id": "M1", "seq": 1, "name": "Pondasi", "amount": 450000000, "required_progress": 30},
      {"milestone_id": "M2", "seq": 2, "name": "Struktur", "amount": 600000000, "required_progress": 70},
      {"milestone_id": "M3", "seq": 3, "name": "Finishing & serah terima", "amount": 450000000, "required_progress": 100}
    ]
  }' | jq
```

### 3.3 Upload & Verifikasi Dokumen
```bash
# Upload dokumen (PDF/JPEG/PNG, maks MAX_UPLOAD_MB)
curl -s -X POST "http://localhost:8080/api/v1/projects/${PROJECT_ID}/documents?wait=true" \
  -H "Authorization: Bearer $TOKEN" \
  -F "milestone_id=M1" \
  -F "doc_type=INVOICE" \
  -F "file=@scripts/fixtures/invoice.pdf" | jq

# Verifikasi publik keaslian dokumen
curl -s -X POST http://localhost:8080/api/v1/documents/verify \
  -F "file=@scripts/fixtures/invoice.pdf" | jq
```

### 3.4 Update Progress, Simulasi, & Pengajuan Pencairan
```bash
# Update progress M1 -> 30%
curl -s -X POST "http://localhost:8080/api/v1/projects/${PROJECT_ID}/milestones/M1/progress?wait=true" \
  -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"progress": 30, "note": "Pondasi selesai 30%", "evidence_hashes": []}' | jq

# Simulasi dry-run (tidak menulis ke blockchain)
curl -s -X POST "http://localhost:8080/api/v1/projects/${PROJECT_ID}/disbursements/simulate" \
  -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d "{
    \"milestone_id\": \"M1\",
    \"amount\": 450000000,
    \"invoice_number\": \"INV/2026/001\",
    \"beneficiary\": {\"bank_code\": \"002\", \"account_number\": \"1234567000\", \"account_name\": \"CV MAJU JAYA\"},
    \"document_hashes\": [\"${INV_SHA}\", \"${REP_SHA}\", \"${PHO_SHA}\"]
  }" | jq

# Ajukan pencairan (wajib Idempotency-Key)
curl -s -X POST "http://localhost:8080/api/v1/projects/${PROJECT_ID}/disbursements?wait=true" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Idempotency-Key: $(uuidgen)" \
  -H 'Content-Type: application/json' \
  -d "{
    \"milestone_id\": \"M1\",
    \"amount\": 450000000,
    \"invoice_number\": \"INV/2026/001\",
    \"beneficiary\": {\"bank_code\": \"002\", \"account_number\": \"1234567000\", \"account_name\": \"CV MAJU JAYA\"},
    \"document_hashes\": [\"${INV_SHA}\", \"${REP_SHA}\", \"${PHO_SHA}\"]
  }" | jq
```

### 3.5 Freeze / Unfreeze (Auditor)
```bash
AUD_TOKEN=$(curl -sf -X POST http://localhost:8080/api/v1/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"username":"auditor","password":"auditor123"}' | jq -r '.data.token')

curl -s -X POST "http://localhost:8080/api/v1/projects/${PROJECT_ID}/freeze?wait=true" \
  -H "Authorization: Bearer $AUD_TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"reason": "Investigasi audit lapangan"}' | jq
```

### 3.6 Laporan Warga, QR Code, Explorer & Audit
```bash
# Laporan warga (rate-limited 5 req/menit per IP)
curl -s -X POST 'http://localhost:8080/api/v1/reports?wait=true' \
  -F "project_id=${PROJECT_ID}" \
  -F "category=QUALITY" \
  -F "description=Pekerjaan pondasi rapi" \
  -F "contact=081234567890" \
  -F "photo=@scripts/fixtures/citizen_photo.png" | jq

# Unduh QR PNG proyek
curl -s "http://localhost:8080/api/v1/projects/${PROJECT_ID}/qr.png" -o project-qr.png

# Explorer & Verifikasi Integritas
curl -s http://localhost:8080/api/v1/explorer/nodes | jq
curl -s "http://localhost:8080/api/v1/explorer/verify?node=node1" | jq

# Audit Trail & Rejections (ADMIN / AUDITOR)
curl -s "http://localhost:8080/api/v1/audit/projects/${PROJECT_ID}/trail" \
  -H "Authorization: Bearer $AUD_TOKEN" | jq
curl -s "http://localhost:8080/api/v1/audit/rejections?project_id=${PROJECT_ID}" \
  -H "Authorization: Bearer $AUD_TOKEN" | jq
```

---

## 4. Ringkasan Kode Error

### 4.1 Kode HTTP API & Validasi Stateless
- `400`: `ERR_VALIDATION`, `ERR_INVALID_PAYLOAD`, `ERR_CHAIN_ID_MISMATCH`, `ERR_UNKNOWN_SIGNER`, `ERR_SIGNER_NOT_ALLOWED`, `ERR_HASH_MISMATCH`, `ERR_BAD_SIGNATURE`, `ERR_NON_CANONICAL_PAYLOAD`, `ERR_TX_EXPIRED`, `ERR_TX_FUTURE`
- `401`: `ERR_UNAUTHORIZED`
- `403`: `ERR_FORBIDDEN`
- `404`: `ERR_NOT_FOUND`
- `409`: `ERR_IDEMPOTENCY_CONFLICT`, `ERR_DUPLICATE_TX`, `ERR_DUPLICATE_NONCE`
- `413`: `ERR_FILE_TOO_LARGE`
- `415`: `ERR_UNSUPPORTED_MEDIA`
- `429`: `ERR_RATE_LIMITED`
- `503`: `ERR_LEADER_UNAVAILABLE`, `ERR_NODE_UNAVAILABLE`, `ERR_MEMPOOL_FULL`
  - `ERR_LEADER_UNAVAILABLE` kini berarti *tidak ada satu pun node yang menerima tx* (leader bergiliran, jadi tidak ada lagi satu leader tetap yang bisa mati).

### 4.2 Kode Penolakan Smart Contract (`DISBURSEMENT_REQUESTED`, Urut R00–R13)
`ERR_INVALID_PAYLOAD`, `ERR_PROJECT_NOT_FOUND`, `ERR_PROJECT_FROZEN`, `ERR_INVALID_AMOUNT`, `ERR_BUDGET_EXCEEDED`, `ERR_BENEFICIARY_MISMATCH`, `ERR_DUPLICATE_INVOICE`, `ERR_MILESTONE_NOT_FOUND`, `ERR_MILESTONE_ORDER`, `ERR_MILESTONE_AMOUNT_EXCEEDED`, `ERR_PROGRESS_NOT_REACHED`, `ERR_DOCUMENT_UNKNOWN`, `ERR_DOCUMENT_MISSING`, `ERR_MILESTONE_ALREADY_DISBURSED`.

## 5. API Antar-Node (bukan untuk klien REST)

Dipakai node, operator, dan explorer. Respons memakai envelope yang sama (`{"data": ...}`).

| Route | Auth | Fungsi |
|---|---|---|
| `GET /p2p/head`, `/p2p/blocks`, `/p2p/peers`, `/p2p/validators` | `X-Node-Key`, kecuali `P2P_PUBLIC=true` | Replikasi, discovery (`/p2p/peers?advertise=id=url` mengumumkan diri), dan validator set |
| `POST /p2p/tx` | idem | Relay tx bertanda tangan ke mempool (tanpa relay ulang) |
| `POST /p2p/consensus/propose`, `/p2p/consensus/commit`; `GET /p2p/consensus/lock?height=` | idem, plus tanda tangan proposer / kuorum | Konsensus; `ERR_CONSENSUS_LOCKED` bila validator sudah memilih blok lain di height itu |
| `POST /internal/validators/apply` `{url, organization}` | `X-Node-Key` node itu sendiri | Node mendaftar sebagai validator (ditandatangani `NODE_PRIVATE_KEY`) |
| `POST /internal/validators/vote` `{candidate_id, action}` | `X-Node-Key` node itu sendiri | Validator memberi suara `ADD` / `REJECT` (pendaftar) atau `REMOVE` (anggota) |

Penolakan governance tercatat sebagai receipt `REJECTED` dengan kode: `GOV_INVALID_PAYLOAD`, `GOV_ALREADY_MEMBER`, `GOV_ALREADY_APPLIED`, `GOV_ID_TAKEN`, `GOV_SIGNER_NOT_VALIDATOR`, `GOV_NO_APPLICATION`, `GOV_NOT_MEMBER`, `GOV_LAST_VALIDATOR`, `GOV_DUPLICATE_VOTE`.
