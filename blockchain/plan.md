# Golang Blockchain Implementation Plan
Membangun blockchain permissioned berbasis Golang untuk pencatatan dan pencairan anggaran pemerintah, dengan validasi smart contract, append-only ledger, dan integrasi payment adapter.

---

## 0. Instruksi untuk AI Executor

> Bagian ini untuk AI coding agent yang mengeksekusi plan. **Section 6–19 adalah spesifikasi yang mengikat.** Section 4 hanya saran awal dan di-override oleh Section 6.

### 0.1 Urutan baca
1. Section 1–3: tujuan, scope, arsitektur.
2. Section 6: keputusan teknis final (stack, dependency whitelist).
3. Section 7–12: topologi, spesifikasi blockchain, smart contract, payment, database, API. Format hash, kode error, dan nama endpoint diikuti **persis**.
4. Section 13: invariant yang tidak boleh dilanggar.
5. Section 14: fase eksekusi dan Definition of Done (DoD).
6. Section 15–16: skenario acceptance dan data demo.

### 0.2 Aturan kerja
1. Kerjakan fase **berurutan** (Phase 0 → 8). Fase berikutnya baru dimulai setelah semua perintah DoD fase sekarang lulus.
2. Setiap akhir fase:
   - jalankan `make fmt vet test` (ditambah `make test-integration` mulai Phase 3),
   - centang progress di Section 17,
   - catat keputusan baru di Section 18 (Decision Log),
3. Jika spesifikasi ambigu, pilih opsi paling sederhana yang konsisten dengan plan, catat di Decision Log, lalu lanjutkan. **Berhenti dan tanya user** hanya jika keputusan itu mengubah scope, model keamanan, atau menambah service/infrastruktur baru.
4. Jangan kerjakan item Out of Scope (Section 2) atau Stretch (Section 14.10) sebelum MVP (Phase 0–8) selesai.
5. Jangan menambah dependency di luar whitelist Section 6.2 tanpa entri Decision Log.
6. Jika test gagal, perbaiki akar masalahnya. Dilarang menghapus/melemahkan assertion, menambah `t.Skip`, atau mengubah golden hash supaya test hijau (kecuali format hash memang sengaja diubah dan dicatat di Decision Log).
7. Laporan akhir tiap fase: perintah yang dijalankan, hasilnya, dan apa yang belum selesai, apa adanya.

### 0.3 Skill Go yang tersedia (`.claude/skills/`)
| Fase | Skill yang relevan |
|---|---|
| 0 | `golang-project-layout`, `golang-dependency-management`, `golang-code-style` |
| 1–2 | `golang-structs-interfaces`, `golang-testing`, `golang-stretchr-testify`, `golang-error-handling`, `golang-safety` |
| 3 | `golang-database` |
| 4 | `golang-concurrency`, `golang-context` |
| 5 | `golang-security`, `golang-naming` |
| 6 | `golang-context`, `golang-error-handling`, `golang-concurrency` |
| 7–8 | `golang-observability`, `golang-documentation`, `golang-lint`, `golang-continuous-integration` (opsional) |

### 0.4 Glosarium domain
| Istilah | Arti dalam sistem |
|---|---|
| Pagu | Batas anggaran total proyek (`budget_ceiling`) |
| Termin / milestone | Tahap pembayaran; tiap milestone punya nominal maksimum dan syarat progress |
| Progress | Persentase fisik pekerjaan (0–100) per milestone |
| BAST | Berita Acara Serah Terima, dokumen wajib milestone terakhir |
| Pencairan (disbursement) | Pengajuan pembayaran satu milestone ke rekening kontraktor |
| Freeze | Proyek dibekukan auditor: pencairan baru ditolak, pembayaran yang belum dikirim ke bank ditahan |
| Payment ID | Sama dengan tx hash dari transaksi `DISBURSEMENT_REQUESTED` |

---

## 1. Project Summary

### Goal
Membangun **Golang Blockchain**, sebuah prototype blockchain permissioned berbasis Go yang:

- mencatat setiap penggunaan anggaran pemerintah,
- memvalidasi pencairan dana melalui **smart contract**,
- hanya mencairkan dana setelah validasi disetujui,
- menghubungkan pencairan ke **API bank sandbox / mock bank adapter**,
- menyimpan transaksi secara **immutable / append-only**,
- menyediakan API untuk dashboard pemerintah, auditor, dan warga,
- dapat dijalankan secara lokal menggunakan Docker Compose.

### Target MVP
MVP harus memiliki:

1. **Permissioned blockchain**
   - beberapa node validator,
   - ledger append-only,
   - block hashing,
   - validasi previous hash,
   - chain synchronization sederhana.

2. **Smart contract layer**
   - validasi pengajuan pencairan anggaran,
   - pengecekan pagu,
   - pengecekan milestone/progress,
   - pengecekan dokumen,
   - anti-duplikasi pembayaran,
   - project freeze flag.

3. **Payment orchestration**
   - jika smart contract accept + commit ke blockchain berhasil,
   - maka sistem mengirim request ke bank adapter,
   - hasil bank dicatat kembali ke blockchain sebagai transaksi baru.

4. **REST API**
   - input proyek,
   - ajukan pencairan,
   - lihat ledger,
   - audit trail,
   - status pembayaran,
   - citizen report.

5. **Mock / sandbox integration**
   - bank adapter mock,
   - status transfer: `PAID`, `FAILED`, `PENDING`, `UNKNOWN`.

6. **Dapat dijalankan**
   - `docker compose up` harus cukup untuk menjalankan seluruh sistem dasar.

---

## 2. Scope

### In Scope (MVP)
- Custom permissioned blockchain in Go
- REST API
- Smart contract validation engine
- SQLite / PostgreSQL
- Mock bank adapter
- Multi-node local deployment with Docker Compose
- Explorer API
- Citizen report API
- QR code project endpoint
- Simple file metadata hash storage

### Out of Scope (MVP)
- Cryptocurrency / token
- Public blockchain
- Production-grade PBFT
- Real production bank integration
- Full mobile app native
- Full OCR / AI image verification
- Advanced cryptography like ZKP
- Full government ERP integration

---

## 3. High-Level Architecture

### Components
1. **API Gateway / Main Backend**
2. **Blockchain Node Service**
3. **Smart Contract Engine**
4. **Ledger Storage**
5. **Document Metadata Service**
6. **Payment Orchestrator**
7. **Bank Adapter**
8. **Citizen Report Service**
9. **Explorer / Auditor API**

### Logical Flow
1. Admin membuat proyek
2. Admin upload dokumen / metadata
3. Admin mengajukan pencairan tahap
4. Smart contract memvalidasi
5. Jika valid:
   - transaksi `PAYMENT_AUTHORIZED` dibuat,
   - dicatat ke blockchain,
   - block baru di-commit
6. Payment Orchestrator membaca event
7. Orchestrator mengirim request ke bank adapter
8. Bank adapter mengembalikan status
9. Sistem mencatat status bank sebagai transaksi blockchain baru
10. Auditor / publik dapat melihat riwayatnya

---

## 4. Suggested Tech Stack

> **Catatan:** daftar ini saran awal. Pilihan final yang wajib diikuti ada di **Section 6**.

### Core
- **Language:** Go 1.23+
- **Web framework:** Gin atau Fiber
- **Database:** PostgreSQL (default), SQLite untuk local quick mode
- **ORM / SQL:** sqlc atau GORM
- **Hashing:** SHA-256
- **Containerization:** Docker, Docker Compose
- **Config:** Viper / envconfig
- **Logging:** Zerolog / Zap
- **Auth:** JWT untuk admin/auditor, API key untuk node internal
- **Testing:** Go test + Testcontainers (opsional)

### Optional Frontend (later)
- React / Next.js
- Tailwind CSS
- PWA for citizen

---

## 5. Repository Structure

`(baru)` = tambahan dari versi awal plan.

```text
golang-blockchain/
├── cmd/
│   ├── api/                 # REST gateway (admin, auditor, warga)
│   ├── node/                # validator node (ledger + konsensus + smart contract)
│   ├── worker/              # payment orchestrator
│   ├── mockbank/            # (baru) server HTTP mock bank sandbox
│   ├── keygen/              # (baru) generate key ed25519 + genesis.json + env dev
│   └── migrate/             # migrasi manual (default: auto-migrate saat startup)
├── internal/
│   ├── app/                 # wiring dependency per binary
│   ├── config/              # struct env per service (caarlos0/env)
│   ├── blockchain/
│   │   ├── block.go
│   │   ├── chain.go         # head, append via Store, replay
│   │   ├── transaction.go
│   │   ├── hasher.go        # semua fungsi hash (Section 8.3)
│   │   ├── crypto.go        # (baru) ed25519 sign/verify, decode key
│   │   ├── genesis.go       # (baru) load genesis.json, bangun genesis block
│   │   ├── mempool.go       # (baru)
│   │   ├── executor.go      # (baru) interface Executor (diimplementasi smartcontract)
│   │   ├── validator.go
│   │   ├── consensus.go
│   │   ├── sync.go
│   │   └── testdata/golden.json  # (baru) golden test vector hash
│   ├── smartcontract/
│   │   ├── state.go         # (baru) WorldState + Clone
│   │   ├── rules.go
│   │   ├── engine.go
│   │   └── policy.go        # enum doc type, kategori laporan, transisi status
│   ├── payment/
│   │   ├── orchestrator.go
│   │   ├── bank_adapter.go  # interface + HTTP client ke bank
│   │   ├── mock_bank.go     # fake in-memory untuk unit test
│   │   ├── retry.go
│   │   └── mockbank/        # (baru) server HTTP mock bank (dipakai cmd/mockbank)
│   ├── nodeclient/          # (baru) HTTP client internal node API (dipakai api, worker, peer)
│   ├── project/
│   ├── document/            # (baru) upload, hash, verifikasi dokumen
│   ├── disbursement/
│   ├── report/
│   ├── explorer/
│   ├── storage/
│   │   ├── memstore/        # (baru) Store in-memory untuk test
│   │   └── postgres/        # (baru) Store PostgreSQL, repo API, runner migrasi
│   ├── auth/
│   └── http/                # router, middleware, error envelope
├── migrations/
│   ├── node/                # (baru) skema ledger per node
│   └── api/                 # (baru) skema off-chain API
├── deployments/
│   ├── Dockerfile           # (baru) multi-stage, satu image berisi semua binary
│   ├── genesis.json         # (baru) hasil `make keygen` (DEV ONLY, di-commit)
│   ├── postgres/init.sql    # (baru) CREATE DATABASE api, node1, node2, node3, chain_test
│   └── env/                 # *.env dev hasil `make keygen` (DEV ONLY, di-commit)
├── scripts/                 # demo.sh, tamper.sh, wait-healthy.sh, fixtures/
├── docs/
├── test/
│   └── e2e/                 # (baru) e2e test Go (build tag e2e)
├── docker-compose.yml       # dipindah ke root agar `docker compose up` cukup dari root
├── Makefile
├── README.md
└── plan.md
```

---

## 6. Keputusan Teknis Final (Locked)

### 6.1 Stack
| Area | Keputusan | Catatan |
|---|---|---|
| Go | 1.27 (`go.mod`: `module golang-blockchain`, `go 1.27.1`) | Builder Docker `golang:1.27-alpine` |
| HTTP | Gin | Dipakai api, internal node API, mockbank |
| Database | PostgreSQL 17 (`postgres:17-alpine`), driver `pgx/v5` (pgxpool), SQL ditulis manual | Tanpa ORM. SQLite masuk Stretch |
| Migrasi | `golang-migrate/migrate/v4` + `embed` | Auto-run saat startup bila `AUTO_MIGRATE=true` |
| Config | `caarlos0/env/v11` | Hanya env var, tanpa file config |
| Logging | `log/slog` JSON handler | Pengganti Zerolog/Zap: stdlib, tanpa dependency |
| Hash | SHA-256, hex lowercase | |
| Signature | Ed25519 (`crypto/ed25519`) | Private key = seed 32 byte, base64 std |
| Auth | JWT HS256 (`golang-jwt/jwt/v5`), password `bcrypt` | API key `X-Node-Key` untuk internal node |
| ID | UUIDv7 (`google/uuid`) | ID transaksi = tx hash |
| QR | `skip2/go-qrcode` | |
| Rate limit | `golang.org/x/time/rate` | Per IP, in-memory |
| Test | `testing` + `stretchr/testify` | Build tag `integration` dan `e2e` |
| Uang | `int64` Rupiah | Tanpa float, tanpa desimal |
| Waktu on-chain | `int64` Unix milliseconds UTC | |
| Runtime image | `alpine:3.22` + `wget` (healthcheck), user non-root | |

### 6.2 Dependency whitelist
```text
github.com/gin-gonic/gin
github.com/jackc/pgx/v5
github.com/golang-migrate/migrate/v4      (database/pgx/v5 + source/iofs)
github.com/caarlos0/env/v11
github.com/golang-jwt/jwt/v5
github.com/google/uuid
github.com/skip2/go-qrcode
github.com/stretchr/testify
golang.org/x/crypto                       (bcrypt)
golang.org/x/time                         (rate)
```
Selain itu hanya stdlib (`crypto/ed25519`, `crypto/sha256`, `log/slog`, `encoding/json`, `net/http`, `embed`, dst).

---

## 7. Topologi Runtime & Konfigurasi

### 7.1 Diagram
```text
  Admin / Auditor            Warga (publik, tanpa login)
        │                           │
        ▼                           ▼
  ┌──────────────────────────────────────┐
  │            api  :8080                │  JWT, upload, idempotency, QR
  └──────────────────┬───────────────────┘
                     │ /internal/* (X-Node-Key)
     ┌───────────────┼────────────────┐
     ▼               ▼                ▼
  node1 :9001     node2 :9002      node3 :9003
  (leader)        (validator)      (validator)
     └──── propose / vote / commit / sync ────┘
                     ▲
                     │ baca state committed, kirim tx status
  ┌──────────────────┴──┐        ┌──────────────────┐
  │  worker (orchestr.) │──────▶ │  mockbank :8090  │
  └─────────────────────┘        └──────────────────┘

  postgres :5432 → database: api, node1, node2, node3 (+ chain_test untuk test)
```

### 7.2 Pemetaan komponen (Section 3) ke proses/package
| Komponen | Proses | Package |
|---|---|---|
| API Gateway / Main Backend | api | `internal/http`, `internal/auth`, `internal/project`, `internal/disbursement` |
| Blockchain Node Service | node ×3 | `internal/blockchain`, `internal/storage` |
| Smart Contract Engine | node (dijalankan setiap validator) | `internal/smartcontract` |
| Ledger Storage | postgres (DB `node1..3`) | `internal/storage/postgres`, `migrations/node` |
| Document Metadata Service | api (file) + chain (metadata & hash) | `internal/document` |
| Payment Orchestrator | worker | `internal/payment` |
| Bank Adapter | worker → mockbank | `internal/payment`, `internal/payment/mockbank` |
| Citizen Report Service | api | `internal/report` |
| Explorer / Auditor API | api | `internal/explorer` |

### 7.3 Port & urutan start
| Service | Port container | Port host |
|---|---|---|
| postgres | 5432 | 5432 |
| node1 / node2 / node3 | 9000 | 9001 / 9002 / 9003 |
| api | 8080 | 8080 |
| worker | 8081 (health saja) | – |
| mockbank | 8090 | 8090 |

Urutan: `postgres` (healthy) → `node1..3` (healthy) → `api`, `worker`. `mockbank` independen. Semua service punya healthcheck `wget -qO- http://localhost:<port>/healthz` dan `depends_on: condition: service_healthy`. Satu image berisi semua binary; tiap service memilih binary lewat `command`.

### 7.4 Environment variable
File: `deployments/env/common.env`, `node1.env`, `node2.env`, `node3.env`, `api.env`, `worker.env`, `mockbank.env`.

| Var | Service | Contoh (dev) | Keterangan |
|---|---|---|---|
| `LOG_LEVEL` | semua | `info` | |
| `HTTP_ADDR` | semua | `:9000` / `:8080` / `:8081` / `:8090` | |
| `DATABASE_URL` | node, api | `postgres://chain:chain@postgres:5432/node1?sslmode=disable` | DB terpisah per node |
| `AUTO_MIGRATE` | node, api | `true` | |
| `CHAIN_ID` | node, api, worker | `golang-blockchain-dev` | Harus sama dengan genesis |
| `GENESIS_FILE` | node | `/app/deployments/genesis.json` | |
| `NODE_ID` | node | `node1` | |
| `NODE_PRIVATE_KEY` | node | hasil keygen | base64 seed 32 byte |
| `LEADER_ID` | node | `node1` | |
| `DNS_SEEDS` | node | `seed.lokal.test` | Satu-satunya sumber peer; `none` mematikan |
| `DNS_RESOLVER` | node | `host.docker.internal:15353` | Server DNS seed (host:port); kosong = DNS sistem |
| `DNS_SEED_PORTS` | node | `9000` | Port HTTP node yang dicoba pada tiap IP hasil record A |
| `NODE_API_KEY` | node, api, worker | `dev-node-key` | Header `X-Node-Key` |
| `BLOCK_INTERVAL_MS` | node | `1000` | |
| `MAX_TX_PER_BLOCK` | node | `200` | |
| `PROPOSE_TIMEOUT_MS` | node | `2000` | |
| `SYNC_INTERVAL_MS` | node | `3000` | |
| `NODE_URLS` | api, worker | `http://node1:9000,http://node2:9000,http://node3:9000` | Dicoba berurutan (fallback) |
| `SIGNER_ID` | api, worker | `api-gateway` / `payment-orchestrator` | |
| `SIGNER_PRIVATE_KEY` | api, worker | hasil keygen | |
| `JWT_SECRET` | api | `dev-only-jwt-secret-change-me-0123456789` | Minimal 32 karakter |
| `JWT_TTL` | api | `8h` | |
| `SEED_USERS` | api | `admin:admin123:ADMIN,auditor:auditor123:AUDITOR` | Upsert saat startup, DEV ONLY |
| `UPLOAD_DIR` | api | `/data/uploads` | Volume `uploads` |
| `MAX_UPLOAD_MB` | api | `10` | |
| `PUBLIC_BASE_URL` | api | `http://localhost:8080` | Isi QR code |
| `CITIZEN_RATE_PER_MIN` | api | `5` | Per IP |
| `TX_WAIT_TIMEOUT_MS` | api | `10000` | Untuk `?wait=true` |
| `BANK_BASE_URL` | worker | `http://mockbank:8090` | |
| `BANK_API_KEY` | worker, mockbank | `dev-bank-key` | |
| `BANK_TIMEOUT_MS` | worker | `3000` | |
| `BANK_MAX_RETRIES` | worker | `3` | |
| `BANK_RETRY_BASE_MS` | worker | `300` | |
| `POLL_INTERVAL_MS` | worker | `1000` | |
| `RECONCILE_INTERVAL_MS` | worker | `3000` | |
| `PENDING_DELAY_MS` | mockbank | `5000` | |
| `TIMEOUT_DELAY_MS` | mockbank | `5000` | Harus > `BANK_TIMEOUT_MS` |

---

## 8. Spesifikasi Blockchain

### 8.1 Identitas, kunci, genesis
- Validator: `node1`, `node2`, `node3`. Signer non-validator: `api-gateway`, `payment-orchestrator`.
- `make keygen` menjalankan `go run ./cmd/keygen -deterministic -out deployments`. Mode deterministic: seed = `SHA256("golang-blockchain-dev/" + id)`, sehingga hasilnya stabil dan bisa di-commit (DEV ONLY). Output: `deployments/genesis.json` + `deployments/env/*.env`. Dengan begitu `docker compose up` dari clone baru langsung jalan.

```json
{
  "chain_id": "golang-blockchain-dev",
  "genesis_time_ms": 1767225600000,
  "validators": [
    {"id": "node1", "public_key": "<base64>"},
    {"id": "node2", "public_key": "<base64>"},
    {"id": "node3", "public_key": "<base64>"}
  ],
  "signers": [
    {"id": "api-gateway", "public_key": "<base64>",
     "allowed_tx_types": ["PROJECT_CREATED", "MILESTONE_PROGRESS_UPDATED", "DOCUMENT_REGISTERED",
                          "DISBURSEMENT_REQUESTED", "PROJECT_FROZEN", "PROJECT_UNFROZEN", "CITIZEN_REPORT_FILED"]},
    {"id": "payment-orchestrator", "public_key": "<base64>",
     "allowed_tx_types": ["PAYMENT_STATUS_RECORDED"]}
  ]
}
```

### 8.2 Struktur data
```go
type Transaction struct {
    Hash        string          `json:"hash"`
    ChainID     string          `json:"chain_id"`
    Type        string          `json:"type"`
    Signer      string          `json:"signer"`       // id di genesis, mis. "api-gateway"
    Actor       string          `json:"actor"`        // username, "public", atau "system"
    ActorRole   string          `json:"actor_role"`   // ADMIN | AUDITOR | PUBLIC | SYSTEM
    Nonce       string          `json:"nonce"`        // UUIDv7, unik per signer
    TimestampMs int64           `json:"timestamp_ms"`
    Payload     json.RawMessage `json:"payload"`      // hasil json.Marshal(struct payload)
    Signature   string          `json:"signature"`    // base64 std
}

type Receipt struct {
    TxHash string   `json:"tx_hash"`
    Status string   `json:"status"`          // ACCEPTED | REJECTED
    Codes  []string `json:"codes"`           // selalu non-nil; [] bila ACCEPTED
    Event  string   `json:"event,omitempty"` // "PAYMENT_AUTHORIZED" bila DISBURSEMENT_REQUESTED diterima
}

type Vote struct {
    ValidatorID string `json:"validator_id"`
    BlockHash   string `json:"block_hash"`
    Signature   string `json:"signature"`
}

type Block struct {
    ChainID      string        `json:"chain_id"`
    Height       uint64        `json:"height"`
    PrevHash     string        `json:"prev_hash"`
    TimestampMs  int64         `json:"timestamp_ms"`
    TxRoot       string        `json:"tx_root"`
    ReceiptRoot  string        `json:"receipt_root"`
    Proposer     string        `json:"proposer"`
    Hash         string        `json:"hash"`
    Transactions []Transaction `json:"transactions"` // selalu non-nil
    Receipts     []Receipt     `json:"receipts"`     // len == len(Transactions), index sejajar
    Signatures   []Vote        `json:"signatures"`   // TIDAK ikut di-hash; urut by ValidatorID
}
```

### 8.3 Hashing & signature (format wajib)
```text
H(x)         = hex lowercase SHA-256 dari x
raw(h)       = 32 byte hasil hex-decode h
tx.Hash      = H( chain_id "\n" type "\n" signer "\n" actor "\n" actor_role "\n" nonce "\n" desimal(timestamp_ms) "\n" payload )
tx.Signature = base64std( ed25519.Sign(priv_signer, raw(tx.Hash)) )
TxRoot       = H( raw(tx_0.Hash) ‖ raw(tx_1.Hash) ‖ … )        // block tanpa tx → H("")
ReceiptRoot  = H( json.Marshal(block.Receipts) )
block.Hash   = H( chain_id "|" desimal(height) "|" prev_hash "|" desimal(timestamp_ms) "|" tx_root "|" receipt_root "|" proposer )
vote.Sig     = base64std( ed25519.Sign(priv_validator, raw(block.Hash)) )
```
- **Genesis block:** height 0, `prev_hash` = `"0"` × 64, `timestamp_ms` = `genesis_time_ms`, tanpa tx/receipt, `proposer` = `"genesis"`, tanpa signature. Ketiga node harus menghasilkan hash genesis yang identik.
- **Payload canonical:** payload selalu dihasilkan `json.Marshal(struct)` (tanpa map, tanpa float, tanpa `SetEscapeHTML(false)`). Node menolak tx bila `!json.Valid(payload)` atau `json.Marshal(json.RawMessage(payload))` tidak byte-identik dengan payload (`ERR_NON_CANONICAL_PAYLOAD`). Ini mencegah hash berubah setelah roundtrip simpan/muat.
- **Golden test:** `internal/blockchain/testdata/golden.json` berisi input tetap dan hash yang diharapkan untuk tx, block, dan genesis. Golden hanya boleh diubah bila format hash sengaja diubah (catat di Decision Log).

### 8.4 Tipe transaksi
| Type | Signer | actor_role | Field payload |
|---|---|---|---|
| `PROJECT_CREATED` | api-gateway | ADMIN | `project_id, code, name, agency, location, fiscal_year, budget_ceiling, contractor{name, bank_code, account_number, account_name}, milestones[{milestone_id, seq, name, amount, required_progress, required_doc_types[]}]` |
| `MILESTONE_PROGRESS_UPDATED` | api-gateway | ADMIN | `project_id, milestone_id, progress, note, evidence_hashes[]` |
| `DOCUMENT_REGISTERED` | api-gateway | ADMIN | `project_id, milestone_id, doc_type, sha256, file_name, mime, size_bytes` |
| `DISBURSEMENT_REQUESTED` | api-gateway | ADMIN | `project_id, milestone_id, amount, invoice_number, beneficiary{bank_code, account_number, account_name}, document_hashes[]` |
| `PAYMENT_STATUS_RECORDED` | payment-orchestrator | SYSTEM | `payment_id, status, bank_reference, bank_message, attempt` |
| `PROJECT_FROZEN` | api-gateway | AUDITOR | `project_id, reason` |
| `PROJECT_UNFROZEN` | api-gateway | AUDITOR | `project_id, reason` |
| `CITIZEN_REPORT_FILED` | api-gateway | PUBLIC | `report_id, project_id, category, content_hash, photo_hash` |

### 8.5 Validasi stateless saat submit (`POST /internal/tx`)
Tx yang gagal di sini **tidak pernah masuk chain**; respons HTTP 4xx/503.

| Kode | Kondisi | HTTP |
|---|---|---|
| `ERR_CHAIN_ID_MISMATCH` | chain_id ≠ genesis | 400 |
| `ERR_UNKNOWN_SIGNER` | signer tidak ada di genesis | 400 |
| `ERR_SIGNER_NOT_ALLOWED` | type tidak ada di `allowed_tx_types` signer | 400 |
| `ERR_HASH_MISMATCH` | hash tidak sesuai 8.3 | 400 |
| `ERR_BAD_SIGNATURE` | signature tidak valid | 400 |
| `ERR_NON_CANONICAL_PAYLOAD` | lihat 8.3 | 400 |
| `ERR_TX_EXPIRED` | timestamp < now − 10 menit | 400 |
| `ERR_TX_FUTURE` | timestamp > now + 30 detik | 400 |
| `ERR_DUPLICATE_TX` | hash sudah ada di chain/mempool | 409 |
| `ERR_DUPLICATE_NONCE` | (signer, nonce) sudah dipakai | 409 |
| `ERR_MEMPOOL_FULL` | mempool > 10.000 tx | 503 |
| `ERR_LEADER_UNAVAILABLE` | follower gagal meneruskan ke leader | 503 |

Cek `ERR_TX_EXPIRED`/`ERR_TX_FUTURE` **hanya** saat submit. Saat validasi block/replay/verify, cek waktu memakai timestamp block (8.7), bukan jam sekarang. Kalau tidak, replay block lama akan gagal.

### 8.6 Konsensus: Proof-of-Authority, leader statis, vote mayoritas
- Validator = `genesis.validators` (N = 3), leader = `LEADER_ID` (`node1`), `QUORUM = ⌊N/2⌋ + 1 = 2`.
- Alur:
  1. Tx masuk ke node mana pun lewat `POST /internal/tx`, divalidasi stateless (8.5). Follower meneruskan ke leader, leader memasukkan ke mempool (FIFO, dedupe hash & nonce).
  2. Setiap `BLOCK_INTERVAL_MS`, bila mempool tidak kosong, leader mengambil ≤ `MAX_TX_PER_BLOCK` tx, menjalankan `Executor` pada clone state, membangun block (timestamp = jam leader, harus > timestamp block sebelumnya), menghitung hash, dan membuat vote sendiri.
  3. Leader mengirim `POST /internal/consensus/propose` ke semua follower secara paralel (timeout `PROPOSE_TIMEOUT_MS`). Follower menjalankan validasi 8.7 (tanpa cek quorum) termasuk re-execute, lalu membalas 200 + `Vote` atau 409 + alasan.
  4. Bila vote valid (termasuk milik leader) ≥ `QUORUM`: leader menyimpan block beserta signatures, apply state, menghapus tx dari mempool, lalu broadcast `POST /internal/consensus/commit` (paralel, best effort).
  5. Bila quorum tidak tercapai: proposal dibuang, tx tetap di mempool, dicoba lagi pada tick berikutnya (log WARN).
  6. Follower yang menerima commit memverifikasi penuh (termasuk quorum), menyimpan, lalu apply. Bila `height ≠ head + 1`, balas 409 dan picu sync.
- Tidak ada block kosong. Follower tidak pernah membuat block. Leader failover = Stretch.

### 8.7 Validasi block (urut)
1. `chain_id` cocok.
2. `height == head.height + 1`.
3. `prev_hash == head.hash`.
4. `timestamp_ms > head.timestamp_ms`; untuk propose/commit live juga `≤ now + 30 dtk`.
5. `proposer == LEADER_ID` dan terdaftar sebagai validator.
6. Setiap tx: hash benar, signature valid, signer boleh untuk type-nya, payload canonical, tidak duplikat (hash & nonce) terhadap chain maupun di dalam block, `tx.timestamp_ms ≤ block.timestamp_ms + 30 dtk`.
7. `tx_root` benar.
8. Re-execute menghasilkan receipts yang identik dengan `block.Receipts`, dan `receipt_root` benar.
9. `block.hash` benar.
10. (commit / sync / verify) ada ≥ `QUORUM` signature valid dari validator **berbeda** atas `block.hash`.

### 8.8 Sync
- Dijalankan saat startup dan setiap `SYNC_INTERVAL_MS`: `GET /internal/chain/head` ke semua peer. Bila ada peer dengan height lebih tinggi, ambil `GET /internal/blocks?from=<lokal+1>&limit=100` berulang, validasi (8.7), simpan, apply.
- Bila peer punya block di height ≤ lokal dengan hash berbeda: set `fork_detected = true`, log ERROR, berhenti sync dari peer tersebut. Tidak ada auto-resolve (out of scope).

### 8.9 Startup node
1. Load genesis, jalankan migrasi bila `AUTO_MIGRATE=true`.
2. Store kosong: simpan genesis block. Store berisi: hash block 0 harus sama dengan genesis hasil hitung, kalau beda exit dengan error `genesis mismatch`.
3. Replay semua block dari DB (validasi 8.7 mode replay) untuk membangun world state dan index (tx hash, nonce, project → tx). Gagal: exit dengan menyebut height yang rusak. Node tidak boleh jalan dengan chain korup.
4. Sync dari peer.
5. Start HTTP server; `/readyz` baru 200 setelah langkah 4. Leader mulai loop produksi block.

---

## 9. Spesifikasi Smart Contract

### 9.1 Prinsip
- Engine adalah fungsi murni atas `(state, tx, block_time_ms)`: tanpa `time.Now()`, random, I/O, goroutine, float, atau iterasi map tanpa sorting.
- Dua jenis penolakan:
  - **Stateless** (8.5): tx cacat format/kriptografi, HTTP 4xx, **tidak** masuk chain.
  - **Contract**: tx valid tetapi melanggar aturan bisnis, tetap **masuk chain** dengan receipt `REJECTED` + kode. Inilah audit trail penolakan.
- Payload di-decode dengan `DisallowUnknownFields`; gagal decode atau field wajib kosong menghasilkan `ERR_INVALID_PAYLOAD`.
- Package `blockchain` tidak boleh import `smartcontract`. Node memanggil contract lewat interface:

```go
// internal/blockchain/executor.go
type Executor interface {
    // Execute menjalankan txs di atas CLONE state committed. State committed tidak berubah.
    // commit() dipanggil SETELAH block tersimpan di Store dengan quorum.
    Execute(txs []Transaction, blockTimeMs int64) (receipts []Receipt, commit func(), err error)
}
```

### 9.2 World state
```go
type WorldState struct {
    Projects  map[string]*Project  // key: project_id
    Payments  map[string]*Payment  // key: payment_id (= tx hash DISBURSEMENT_REQUESTED)
    Documents map[string]*Document // key: sha256
    Reports   map[string]*Report   // key: report_id
}

type Project struct {
    ID, Code, Name, Agency, Location string
    FiscalYear    int
    BudgetCeiling int64
    Committed     int64       // Σ amount payment berstatus AUTHORIZED|PENDING|UNKNOWN|PAID
    Paid          int64       // Σ amount payment PAID
    Contractor    Contractor  // Name, BankCode, AccountNumber, AccountName
    Milestones    []Milestone // urut Seq
    Frozen        bool
    FreezeReason  string
    ReportCount   map[string]int // per kategori
}

type Milestone struct {
    ID               string
    Seq              int
    Name             string
    Amount           int64
    RequiredProgress int      // 0–100
    RequiredDocTypes []string
    Progress         int
    ActivePaymentID  string   // payment non-FAILED terakhir; "" bila belum ada atau FAILED
}

type Payment struct {
    ID, ProjectID, MilestoneID, InvoiceNumber string
    Amount           int64
    Beneficiary      Beneficiary
    Status           string // AUTHORIZED | PENDING | UNKNOWN | PAID | FAILED
    BankReference    string
    AuthorizedHeight uint64
    History          []StatusChange // {Status, TxHash, AtMs}
}
```
`Clone()` wajib deep copy.

### 9.3 Rule `DISBURSEMENT_REQUESTED`
R00–R01 gagal langsung menghentikan evaluasi. Selain itu **semua** rule dievaluasi dan kodenya dikumpulkan sesuai urutan tabel. Bila R07 gagal, R08–R13 dilewati.

| # | Kode | Gagal jika |
|---|---|---|
| R00 | `ERR_INVALID_PAYLOAD` | Payload tidak bisa di-decode / field wajib kosong |
| R01 | `ERR_PROJECT_NOT_FOUND` | `project_id` tidak ada |
| R02 | `ERR_PROJECT_FROZEN` | Project dibekukan |
| R03 | `ERR_INVALID_AMOUNT` | `amount ≤ 0` |
| R04 | `ERR_BUDGET_EXCEEDED` | `Committed + amount > BudgetCeiling` |
| R05 | `ERR_BENEFICIARY_MISMATCH` | `bank_code`/`account_number` beneficiary ≠ rekening kontraktor terdaftar |
| R06 | `ERR_DUPLICATE_INVOICE` | `invoice_number` (trim + uppercase) dipakai payment lain di project yang sama dengan status ≠ FAILED |
| R07 | `ERR_MILESTONE_NOT_FOUND` | `milestone_id` tidak ada |
| R08 | `ERR_MILESTONE_ORDER` | Ada milestone dengan Seq lebih kecil yang belum punya payment PAID |
| R09 | `ERR_MILESTONE_AMOUNT_EXCEEDED` | `amount > milestone.Amount` |
| R10 | `ERR_PROGRESS_NOT_REACHED` | `milestone.Progress < milestone.RequiredProgress` |
| R11 | `ERR_DOCUMENT_UNKNOWN` | Ada `document_hashes` yang tidak terdaftar untuk project + milestone ini |
| R12 | `ERR_DOCUMENT_MISSING` | Doc type dari `document_hashes` yang valid tidak mencakup semua `RequiredDocTypes` |
| R13 | `ERR_MILESTONE_ALREADY_DISBURSED` | `milestone.ActivePaymentID != ""` |

Bila lolos: receipt `ACCEPTED` + `Event: "PAYMENT_AUTHORIZED"`, payment dibuat dengan status `AUTHORIZED`.

### 9.4 Rule tipe tx lain
| Type | Kode yang mungkin |
|---|---|
| `PROJECT_CREATED` | `ERR_INVALID_PAYLOAD`, `ERR_PROJECT_EXISTS`, `ERR_INVALID_BUDGET` (≤ 0), `ERR_MILESTONES_EXCEED_BUDGET` (Σ amount > pagu), `ERR_INVALID_MILESTONE` (kosong, ID duplikat, seq bukan 1..n, amount ≤ 0, required_progress di luar 0–100 atau menurun, doc type tidak dikenal), `ERR_INVALID_CONTRACTOR` |
| `MILESTONE_PROGRESS_UPDATED` | `ERR_PROJECT_NOT_FOUND`, `ERR_PROJECT_FROZEN`, `ERR_MILESTONE_NOT_FOUND`, `ERR_INVALID_PROGRESS` (di luar 0–100), `ERR_PROGRESS_REGRESSION` (lebih kecil dari progress sekarang) |
| `DOCUMENT_REGISTERED` | `ERR_PROJECT_NOT_FOUND`, `ERR_MILESTONE_NOT_FOUND`, `ERR_INVALID_DOC_TYPE`, `ERR_INVALID_HASH` (bukan 64 hex), `ERR_DUPLICATE_DOCUMENT` (hash sudah terdaftar di project) |
| `PROJECT_FROZEN` / `PROJECT_UNFROZEN` | `ERR_PROJECT_NOT_FOUND`, `ERR_FORBIDDEN_ROLE` (actor_role ≠ AUDITOR), `ERR_ALREADY_FROZEN` / `ERR_NOT_FROZEN` |
| `PAYMENT_STATUS_RECORDED` | `ERR_PAYMENT_NOT_FOUND`, `ERR_INVALID_STATUS`, `ERR_INVALID_TRANSITION` (lihat 10.1; status sama juga ditolak) |
| `CITIZEN_REPORT_FILED` | `ERR_PROJECT_NOT_FOUND`, `ERR_INVALID_CATEGORY`, `ERR_INVALID_HASH`, `ERR_DUPLICATE_REPORT`. Tetap diterima walau project frozen |

### 9.5 Efek state (hanya bila ACCEPTED)
| Type | Efek |
|---|---|
| `PROJECT_CREATED` | Tambah project; Committed = Paid = 0 |
| `MILESTONE_PROGRESS_UPDATED` | `milestone.Progress = progress` |
| `DOCUMENT_REGISTERED` | Tambah dokumen (terikat project + milestone + doc_type) |
| `DISBURSEMENT_REQUESTED` | Buat payment AUTHORIZED; `Committed += amount`; `milestone.ActivePaymentID = payment_id` |
| `PAYMENT_STATUS_RECORDED` | Ubah status + tambah History; PAID → `Paid += amount`; FAILED → `Committed -= amount`, `ActivePaymentID = ""` (milestone boleh diajukan ulang, invoice boleh dipakai ulang) |
| `PROJECT_FROZEN` / `UNFROZEN` | Set `Frozen` dan `FreezeReason` |
| `CITIZEN_REPORT_FILED` | Tambah report; `ReportCount[category]++` |

Tx yang REJECTED tidak mengubah state, tetapi hash & nonce-nya tetap tercatat (anti-replay) dan masuk index audit project.

### 9.6 Enum
- Doc type: `CONTRACT`, `INVOICE`, `PROGRESS_REPORT`, `PROGRESS_PHOTO`, `BAST`, `OTHER`.
- Default `required_doc_types` (diisi API bila kosong): `[INVOICE, PROGRESS_REPORT, PROGRESS_PHOTO]`; milestone terakhir ditambah `BAST`.
- Kategori laporan warga: `QUALITY`, `DELAY`, `FRAUD`, `OTHER`.
- Status payment: lihat 10.1.

---

## 10. Payment Orchestration & Bank Adapter

### 10.1 State machine payment
| Dari | Ke yang sah |
|---|---|
| `AUTHORIZED` | `PENDING`, `UNKNOWN`, `PAID`, `FAILED` |
| `PENDING` | `UNKNOWN`, `PAID`, `FAILED` |
| `UNKNOWN` | `PENDING`, `PAID`, `FAILED` |
| `PAID`, `FAILED` | Final, tidak ada transisi |

Transisi lain (termasuk status yang sama) menghasilkan `ERR_INVALID_TRANSITION`.

Status yang ditampilkan API untuk sebuah pengajuan: `SUBMITTED` (masih di mempool) → `REJECTED` atau `AUTHORIZED` → `PENDING` / `UNKNOWN` → `PAID` / `FAILED`.

### 10.2 Loop orchestrator (worker)
Worker **stateless**; sumber kebenaran adalah state committed di chain.
1. Setiap `POLL_INTERVAL_MS`: `GET /internal/state/payments?status=AUTHORIZED`. Untuk tiap payment yang tidak sedang in-flight:
   - bila project frozen: lewati (log `payment held: project frozen`);
   - panggil `Transfer` dengan `Idempotency-Key = payment_id` (retry sesuai 10.3);
   - submit tx `PAYMENT_STATUS_RECORDED` dengan status hasil mapping; tandai in-flight sampai status di chain berubah, tx ditolak, atau 30 detik berlalu.
2. Setiap `RECONCILE_INTERVAL_MS`: `GET /internal/state/payments?status=PENDING,UNKNOWN`, lalu `Inquiry(payment_id)`:
   - 404 (bank belum pernah menerima): panggil `Transfer` lagi dengan key yang **sama**;
   - status berbeda dari chain: submit tx status baru.
3. Worker hanya membaca state committed, tidak pernah mempool.
4. Aman di-restart: bank idempotent pada `payment_id`, jadi pengiriman ulang setelah crash tidak membayar dua kali.

### 10.3 Interface bank & mapping error
```go
type TransferRequest struct {
    ReferenceID   string // = payment_id, juga dipakai sebagai Idempotency-Key
    Amount        int64
    Currency      string // "IDR"
    BankCode      string
    AccountNumber string
    AccountName   string
    Description   string // mis. "Termin M1 - Pembangunan Jembatan Desa Sukamaju"
}

type TransferResult struct {
    ReferenceID   string
    BankReference string
    Status        string // PENDING | PAID | FAILED
    Message       string
}

type BankAdapter interface {
    Transfer(ctx context.Context, req TransferRequest) (TransferResult, error)
    Inquiry(ctx context.Context, referenceID string) (TransferResult, error) // ErrTransferNotFound bila 404
}
```

| Respons bank | Tindakan | Status dicatat |
|---|---|---|
| 2xx + status | – | Sesuai status |
| 400 / 422 | Tanpa retry | `FAILED` (pesan bank) |
| 401 / 403 | Tanpa retry, log ERROR (salah konfigurasi) | Tidak dicatat; coba lagi tick berikutnya |
| 409 (konflik idempotency) | Tanpa retry, log ERROR | `UNKNOWN` |
| 5xx / timeout / network error | Retry maks `BANK_MAX_RETRIES`, backoff `BANK_RETRY_BASE_MS × 2^n` + jitter | Retry habis: `UNKNOWN` |

Dilarang: menganggap timeout sebagai FAILED, dan membuat idempotency key baru untuk payment yang sama.

### 10.4 Mock bank (`cmd/mockbank`)
| Method | Path | Keterangan |
|---|---|---|
| POST | `/v1/transfers` | Header `Authorization: Bearer <BANK_API_KEY>`, `Idempotency-Key`. Body `{reference_id, amount, currency, beneficiary{bank_code, account_number, account_name}, description}` → 201 `{reference_id, bank_reference, status, message}`. Key sama + body sama → respons sama (200). Key sama + body beda → 409 |
| GET | `/v1/transfers/{reference_id}` | 200 atau 404 |
| GET | `/v1/_debug/transfers` | Daftar transfer + `attempts` (jumlah POST per key), untuk test |
| POST | `/v1/_debug/reset` | Kosongkan state |

Perilaku berdasarkan 3 digit terakhir `account_number`:

| Suffix | Perilaku |
|---|---|
| `111` | `FAILED`, pesan `REKENING_TIDAK_VALID` |
| `222` | `PENDING`; inquiry setelah `PENDING_DELAY_MS` menjawab `PAID` |
| `333` | Transfer dicatat `PAID` saat request tiba, tetapi setiap POST baru dijawab setelah `TIMEOUT_DELAY_MS` (> timeout worker). GET menjawab langsung |
| `444` | Dua POST pertama → 503; POST ketiga → `PAID` |
| lainnya | `PAID` |

State in-memory dengan mutex; `bank_reference` = `"MB-"` + counter.

---

## 11. Skema Database

### 11.1 Ledger per node (`migrations/node/0001_init.up.sql`)
```sql
CREATE TABLE blocks (
    height       BIGINT PRIMARY KEY,
    hash         CHAR(64) NOT NULL UNIQUE,
    prev_hash    CHAR(64) NOT NULL,
    timestamp_ms BIGINT NOT NULL,
    proposer     TEXT NOT NULL,
    tx_count     INT NOT NULL,
    raw          BYTEA NOT NULL,   -- json.Marshal(Block) apa adanya. JANGAN pakai JSONB (urutan key & spasi berubah)
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE FUNCTION forbid_mutation() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'ledger is append-only: % on % is forbidden', TG_OP, TG_TABLE_NAME;
END $$;

CREATE TRIGGER blocks_append_only BEFORE UPDATE OR DELETE ON blocks
    FOR EACH ROW EXECUTE FUNCTION forbid_mutation();
CREATE TRIGGER blocks_no_truncate BEFORE TRUNCATE ON blocks
    FOR EACH STATEMENT EXECUTE FUNCTION forbid_mutation();
```
- Store hanya punya `Append`, `Head`, `GetByHeight`, `Range`. `Append` memastikan `height == head + 1` di dalam transaksi DB.
- Index tx hash, nonce, dan project → tx disimpan in-memory dan dibangun ulang saat replay.

### 11.2 Off-chain API (`migrations/api/0001_init.up.sql`)
```sql
CREATE TABLE users (
    id            UUID PRIMARY KEY,
    username      TEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    role          TEXT NOT NULL CHECK (role IN ('ADMIN', 'AUDITOR')),
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE idempotency_keys (
    actor        TEXT NOT NULL,
    key          TEXT NOT NULL,
    request_hash CHAR(64) NOT NULL,   -- sha256 body request
    tx_hash      CHAR(64) NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (actor, key)
);

CREATE TABLE files (
    sha256       CHAR(64) PRIMARY KEY, -- content-addressed: disimpan di UPLOAD_DIR/<sha256>
    file_name    TEXT NOT NULL,
    mime         TEXT NOT NULL,
    size_bytes   BIGINT NOT NULL,
    uploaded_by  TEXT NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE citizen_reports (
    id           UUID PRIMARY KEY,
    project_id   TEXT NOT NULL,
    category     TEXT NOT NULL,
    description  TEXT NOT NULL,
    contact      TEXT,                -- PII: tidak pernah on-chain, tidak pernah di response publik
    photo_sha256 CHAR(64),
    content_hash CHAR(64) NOT NULL,   -- sha256(project_id "|" category "|" description "|" photo_sha256)
    tx_hash      CHAR(64),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
```

---

## 12. REST API

### 12.1 Konvensi
- Base path `/api/v1`, JSON, auth `Authorization: Bearer <JWT>`.
- Envelope sukses `{"data": ..., "error": null}`; gagal `{"data": null, "error": {"code": "...", "message": "...", "details": ...}}`.
- HTTP status: 200, 201 (resource off-chain baru), 202 (tx sudah disubmit tapi belum commit), 400 `ERR_VALIDATION`, 401 `ERR_UNAUTHORIZED`, 403 `ERR_FORBIDDEN`, 404 `ERR_NOT_FOUND`, 409 `ERR_IDEMPOTENCY_CONFLICT` / `ERR_DUPLICATE_TX`, 413 `ERR_FILE_TOO_LARGE`, 415 `ERR_UNSUPPORTED_MEDIA` (hanya PDF/JPEG/PNG), 429 `ERR_RATE_LIMITED`, 503 `ERR_LEADER_UNAVAILABLE` / `ERR_NODE_UNAVAILABLE`.
- Endpoint yang membuat tx menerima `?wait=true`: API polling `GET /internal/tx/{hash}` tiap 200 ms sampai commit (maks `TX_WAIT_TIMEOUT_MS`), lalu membalas 200 + receipt. Timeout → 202.
- **Penolakan smart contract bukan HTTP error.** Responsnya 200 dengan `status: "REJECTED"` dan `reasons`, karena tx-nya tercatat on-chain.
- Pagination `?limit=` (default 20, maks 100) dan `?offset=`.
- Response tanpa JWT memasking setiap field `account_number` (termasuk di payload explorer) menjadi `******7000`, dan tidak pernah memuat `contact` pelapor. Auditor/admin mendapat payload utuh.
- Uang di JSON berupa integer Rupiah (`"amount": 450000000`).

### 12.2 Endpoint
| Method | Path | Akses | Fungsi |
|---|---|---|---|
| POST | `/api/v1/auth/login` | publik | `{username, password}` → `{token, role, expires_at}` |
| POST | `/api/v1/projects` | ADMIN | Buat proyek (API membuat `project_id` UUIDv7) → `PROJECT_CREATED` |
| GET | `/api/v1/projects` | publik | Daftar proyek + ringkasan anggaran |
| GET | `/api/v1/projects/{id}` | publik | Detail: pagu, committed, paid, milestone, status freeze |
| POST | `/api/v1/projects/{id}/milestones/{mid}/progress` | ADMIN | `{progress, note, evidence_hashes}` → `MILESTONE_PROGRESS_UPDATED` |
| POST | `/api/v1/projects/{id}/documents` | ADMIN | Multipart `file`, `milestone_id`, `doc_type` → simpan file + `DOCUMENT_REGISTERED` |
| GET | `/api/v1/projects/{id}/documents` | publik | Metadata dokumen |
| GET | `/api/v1/documents/{sha256}` | ADMIN, AUDITOR | Unduh file |
| POST | `/api/v1/documents/verify` | publik | Multipart `file` → `{sha256, registered, project_id, milestone_id, tx_hash, block_height}` |
| POST | `/api/v1/projects/{id}/disbursements` | ADMIN | Ajukan pencairan; header `Idempotency-Key` wajib |
| POST | `/api/v1/projects/{id}/disbursements/simulate` | ADMIN | Dry-run contract → `{would_accept, reasons}`; tidak membuat tx |
| GET | `/api/v1/projects/{id}/payments` | publik | Daftar payment proyek |
| GET | `/api/v1/payments/{payment_id}` | publik | Status + riwayat (tx hash tiap perubahan) |
| POST | `/api/v1/projects/{id}/freeze` | AUDITOR | `{reason}` → `PROJECT_FROZEN` |
| POST | `/api/v1/projects/{id}/unfreeze` | AUDITOR | `{reason}` → `PROJECT_UNFROZEN` |
| GET | `/api/v1/projects/{id}/qr.png` | publik | PNG QR berisi `{PUBLIC_BASE_URL}/api/v1/public/projects/{id}` |
| GET | `/api/v1/public/projects/{id}` | publik | Ringkasan untuk warga (target QR) |
| POST | `/api/v1/reports` | publik, rate-limit | Multipart `project_id, category, description, contact?, photo?` → 201 + `CITIZEN_REPORT_FILED` |
| GET | `/api/v1/projects/{id}/reports` | publik | Laporan warga (tanpa contact) |
| GET | `/api/v1/explorer/blocks` | publik | Daftar block terbaru |
| GET | `/api/v1/explorer/blocks/{height}` | publik | Detail block + tx + receipt |
| GET | `/api/v1/explorer/tx/{hash}` | publik | Tx + receipt + height, atau `PENDING` |
| GET | `/api/v1/explorer/verify?node=node1` | publik | Verifikasi penuh chain sebuah node |
| GET | `/api/v1/explorer/nodes` | publik | Status tiap node: online, height, head_hash, leader, fork_detected |
| GET | `/api/v1/audit/projects/{id}/trail` | ADMIN, AUDITOR | Semua tx proyek (termasuk REJECTED), urut waktu |
| GET | `/api/v1/audit/rejections?project_id=` | ADMIN, AUDITOR | Daftar penolakan contract + kode |
| GET | `/healthz`, `/readyz` | publik | Liveness / readiness (DB + minimal 1 node terjangkau) |

### 12.3 Contoh request/response
`POST /api/v1/projects?wait=true`
```json
{
  "code": "PRJ-001",
  "name": "Pembangunan Jembatan Desa Sukamaju",
  "agency": "Dinas PUPR Kabupaten Contoh",
  "location": "Desa Sukamaju",
  "fiscal_year": 2026,
  "budget_ceiling": 1500000000,
  "contractor": {"name": "CV Maju Jaya", "bank_code": "002", "account_number": "1234567000", "account_name": "CV MAJU JAYA"},
  "milestones": [
    {"milestone_id": "M1", "seq": 1, "name": "Pondasi", "amount": 450000000, "required_progress": 30},
    {"milestone_id": "M2", "seq": 2, "name": "Struktur", "amount": 600000000, "required_progress": 70},
    {"milestone_id": "M3", "seq": 3, "name": "Finishing & serah terima", "amount": 450000000, "required_progress": 100}
  ]
}
```

`POST /api/v1/projects/{id}/disbursements?wait=true` dengan header `Idempotency-Key: <uuid>`
```json
{
  "milestone_id": "M1",
  "amount": 450000000,
  "invoice_number": "INV/2026/001",
  "beneficiary": {"bank_code": "002", "account_number": "1234567000", "account_name": "CV MAJU JAYA"},
  "document_hashes": ["<sha256 INVOICE>", "<sha256 PROGRESS_REPORT>", "<sha256 PROGRESS_PHOTO>"]
}
```
Respons tanpa `wait` (202):
```json
{"data": {"payment_id": "<tx_hash>", "tx_hash": "<tx_hash>", "status": "SUBMITTED"}, "error": null}
```
Respons `wait=true` yang ditolak contract (200):
```json
{"data": {"payment_id": "<tx_hash>", "status": "REJECTED", "block_height": 12,
          "reasons": ["ERR_PROGRESS_NOT_REACHED", "ERR_DOCUMENT_MISSING"]}, "error": null}
```
Idempotency: key + body sama → respons sama dan hanya satu tx; key sama + body beda → 409 `ERR_IDEMPOTENCY_CONFLICT`.

### 12.4 Internal node API (wajib header `X-Node-Key`, kecuali health)
| Method | Path | Fungsi |
|---|---|---|
| POST | `/internal/tx` | Submit tx → 202 `{tx_hash}`; follower meneruskan ke leader |
| GET | `/internal/tx/{hash}` | `{status: PENDING\|COMMITTED, block_height, tx, receipt}` atau 404 |
| GET | `/internal/chain/head` | `{node_id, leader_id, height, hash, fork_detected}` |
| GET | `/internal/chain/verify` | Verifikasi penuh **dari Store (bukan cache)** → `{valid, height, first_invalid_height, error}` |
| GET | `/internal/blocks?from=&limit=` | Range block (limit maks 100) |
| GET | `/internal/blocks/{height}` | Satu block |
| POST | `/internal/consensus/propose` | Leader → follower; 200 `Vote` / 409 alasan |
| POST | `/internal/consensus/commit` | Leader → follower; block + signatures quorum |
| POST | `/internal/contract/simulate` | Dry-run tx terhadap state head → receipt |
| GET | `/internal/state/projects` | Daftar project (state committed) |
| GET | `/internal/state/projects/{id}` | Detail project |
| GET | `/internal/state/projects/{id}/txs` | Semua tx terkait project (termasuk REJECTED) + receipt |
| GET | `/internal/state/payments?status=&project_id=` | Daftar payment |
| GET | `/internal/state/payments/{id}` | Detail payment + history |
| GET | `/internal/state/documents/{sha256}` | Registrasi dokumen |
| GET | `/healthz`, `/readyz` | Tanpa auth |

---

## 13. Invariant & Konvensi Kode

### 13.1 Invariant (wajib, harus ada test-nya)
1. Uang selalu `int64` Rupiah. Tidak ada float di domain maupun ledger.
2. Contract dan validator deterministik (9.1). Sumber waktu di dalamnya hanya timestamp block.
3. Hash dihitung dari byte yang tersimpan. Raw block disimpan sebagai `BYTEA`. Roundtrip simpan → muat → verifikasi harus lolos, termasuk payload berisi `&`, `<`, `>`, dan unicode.
4. Ledger append-only: Store tidak punya method update/delete; trigger DB menolak UPDATE/DELETE/TRUNCATE.
5. State committed hanya berubah setelah block tersimpan dengan quorum.
6. Transfer ke bank hanya untuk payment `AUTHORIZED` di state committed; idempotency key = `payment_id`; tidak pernah dikirim ulang dengan key baru; timeout ≠ FAILED.
7. Untuk setiap project: `0 ≤ Paid ≤ Committed ≤ BudgetCeiling`.
8. Satu milestone maksimal punya satu payment aktif (non-FAILED).
9. Private key, JWT, password, dan contact pelapor tidak pernah di-log atau dikembalikan API.
10. `internal/blockchain` tidak boleh import `smartcontract`, `payment`, `http`, atau `storage/postgres`.

### 13.2 Konvensi
- Identifier dan komentar kode dalam bahasa Inggris; README dan `docs/` dalam Bahasa Indonesia.
- `context.Context` jadi parameter pertama fungsi I/O; semua panggilan HTTP/DB keluar memakai timeout.
- Error dibungkus `fmt.Errorf("op: %w", err)`. Error domain bertipe dengan kode string (Section 8.5, 9, 12); pemetaan kode → HTTP status ada di satu tempat (`internal/http`).
- Tanpa global state dan tanpa `init()` untuk wiring; dependency lewat konstruktor, dirakit di `internal/app`.
- Concurrency node: satu mutex untuk jalur append + commit; pembacaan state lewat `RWMutex`. Semua test dijalankan dengan `-race`.
- Graceful shutdown: `signal.NotifyContext` + `http.Server.Shutdown` (timeout 10 detik).
- Logging slog JSON dengan field standar: `service`, `node_id`, `request_id`, `tx_hash`, `payment_id`, `height`.
- Test table-driven. Unit test tanpa I/O (pakai `memstore`, fake bank, `httptest`); integration test `//go:build integration`; e2e `//go:build e2e`.
- Target coverage: `blockchain` ≥ 80%, `smartcontract` ≥ 85%, `payment` ≥ 75%.

---

## 14. Fase Eksekusi

**MVP selesai** bila DoD Phase 0–8 lulus, semua skenario Section 15 lulus lewat `make e2e` dari state bersih, dan `docker compose up` dari clone baru berjalan tanpa langkah manual.

### 14.1 Phase 0: Bootstrap
Task:
- `git init`, `.gitignore` (`bin/`, `coverage.out`, `.env.local`, `data/`).
- Pertahankan `go.mod` (`module golang-blockchain`, `go 1.27.1`); dependency ditambah saat dibutuhkan.
- `Makefile` dengan target: `tidy`, `fmt`, `vet`, `lint` (lewati dengan peringatan bila golangci-lint tidak ada), `test` (`go test -race -count=1 ./...`), `test-integration`, `cover`, `build` (`go build -o bin/ ./cmd/...`), `keygen`, `up`, `down`, `logs`, `reset` (`docker compose down -v`), `e2e`, `demo`.
- `deployments/Dockerfile` multi-stage (Section 6.1) yang membangun semua binary ke `/app/bin/`.
- `docker-compose.yml` di root: `postgres` + `deployments/postgres/init.sql`. Service lain ditambahkan di fase masing-masing.
- `internal/config`: struct env per service (7.4) + validasi field wajib.
- `internal/http`: logger slog, middleware request-id, recovery, error envelope, `/healthz`.
- `cmd/{api,node,worker,mockbank}/main.go`: load config, HTTP server `/healthz`, graceful shutdown.

DoD:
```bash
make fmt vet test build
docker compose up -d postgres && docker compose ps    # postgres healthy
```

### 14.2 Phase 1: Blockchain core (tanpa jaringan & DB)
Task: `transaction.go`, `hasher.go`, `crypto.go`, `block.go`, `genesis.go`, `executor.go`, `validator.go`, `chain.go`, `storage/memstore`, `cmd/keygen`, lalu generate dan commit `deployments/genesis.json` + `deployments/env/*.env`. Untuk test di fase ini pakai fake executor yang menerima semua tx.

Test wajib:
- Golden hash untuk tx, block, dan genesis.
- Sign/verify; signature dari key lain ditolak.
- Signer tidak berhak atas type → `ERR_SIGNER_NOT_ALLOWED`; payload non-canonical → `ERR_NON_CANONICAL_PAYLOAD`.
- Chain 5 block valid lolos verify; ubah 1 byte payload di block 3 → verify gagal tepat di height 3.
- `prev_hash` salah atau height melompat ditolak.
- Quorum: 1 signature ditolak; 2 signature dari validator berbeda diterima; 2 signature dari validator yang sama ditolak.
- Genesis identik untuk 3 node.

DoD:
```bash
go test -race ./internal/blockchain/... ./internal/storage/memstore/...   # coverage blockchain ≥ 80%
make keygen && git status --porcelain deployments/                         # dijalankan 2x: tidak ada diff
```

### 14.3 Phase 2: Smart contract engine
Task: `state.go`, `policy.go`, `rules.go`, `engine.go` (implementasi `blockchain.Executor`).

Test wajib:
- Table-driven untuk tiap rule R00–R13 (kasus lolos dan gagal) dan rule di 9.4.
- Multi-pelanggaran: request yang melanggar 3 rule menghasilkan 3 kode dengan urutan benar.
- Determinisme: block yang sama dieksekusi 2x di state baru → `receipt_root` sama.
- Replay: state hasil replay daftar block = state hasil eksekusi bertahap.
- `Clone()` deep copy: mengubah clone tidak mengubah asli.
- Property test (1000 tx acak, seed tetap): invariant 13.1 #7 dan #8 selalu benar.
- Seluruh transisi 10.1 (sah dan tidak sah).

DoD: `go test -race ./internal/smartcontract/...` lulus, coverage ≥ 85%.

### 14.4 Phase 3: Storage PostgreSQL
Task: `migrations/node/0001_init.{up,down}.sql`, `migrations/api/0001_init.{up,down}.sql`, runner migrasi (`embed` + iofs) di `internal/storage/postgres`, `cmd/migrate`, BlockStore Postgres, repository API (users, idempotency_keys, files, citizen_reports).

Integration test (`//go:build integration`, env `TEST_DATABASE_URL` → DB `chain_test`):
- Append → Get → semua hash tetap valid (payload berisi `&<>` dan unicode).
- Append dengan height salah → error.
- UPDATE / DELETE / TRUNCATE `blocks` → error dari trigger.
- Migrasi idempotent (dijalankan 2x).

DoD: `make test-integration` lulus.

### 14.5 Phase 4: Node service & konsensus
Task: `mempool.go`, `consensus.go` (loop leader, propose, vote, commit), `sync.go`, handler internal API (12.4), `internal/nodeclient`, wiring `cmd/node` sesuai startup 8.9, service `node1..3` di compose.

Test wajib (in-process: `httptest` + `memstore` + contract engine asli):
- 3 node: 20 tx dikirim ke node acak → head hash ketiga node sama.
- 1 follower mati → tetap commit (quorum 2/3); follower hidup lagi → sync → head sama.
- 2 follower mati → tidak ada commit, tx tetap di mempool; follower kembali → commit.
- Proposal dengan receipt yang dimanipulasi → follower menolak vote.
- Commit dengan hanya 1 signature → ditolak follower.
- Tx duplikat (hash / nonce) → 409.
- Restart node dengan Store yang sama → state hasil replay sama dengan sebelum restart.

DoD:
```bash
go test -race ./internal/blockchain/... ./internal/nodeclient/...
docker compose up -d --build node1 node2 node3
for p in 9001 9002 9003; do curl -s -H "X-Node-Key: dev-node-key" localhost:$p/internal/chain/head; echo; done   # hash sama
```

### 14.6 Phase 5: API gateway
Task: `auth` (login, JWT, middleware role, seed user), `project`, `document` (upload, verify, download), `disbursement` (submit, simulate, idempotency, `wait`), baca payment, `explorer`, `audit`, `report` (rate limit), QR + ringkasan publik, masking, service `api` + volume `uploads` di compose.

Test wajib (handler test dengan fake `nodeclient`):
- Matriks akses: tiap endpoint × {anonim, ADMIN, AUDITOR} sesuai 12.2.
- Idempotency: key + body sama → tx_hash sama dan hanya 1 submit; body beda → 409.
- Upload: melebihi `MAX_UPLOAD_MB` → 413; MIME tidak didukung → 415; sha256 tersimpan benar.
- Masking `account_number` dan tidak adanya `contact` di endpoint publik.
- Rate limit laporan warga → 429 setelah melewati batas.

DoD: `go test -race ./internal/...` lulus; lewat compose: login → buat proyek → `GET /api/v1/projects/{id}` menampilkan proyek.

### 14.7 Phase 6: Payment orchestrator & mock bank
Task: `payment/bank_adapter.go` (HTTP client), `mock_bank.go` (fake), `retry.go`, `orchestrator.go`, `payment/mockbank` (server), `cmd/worker`, `cmd/mockbank`, service `worker` + `mockbank` di compose.

Test wajib:
- Dengan fake bank: PAID; FAILED; PENDING → PAID; timeout → UNKNOWN → PAID; 503 ×2 → PAID.
- Exactly-once: satu `payment_id` hanya menghasilkan 1 transfer di bank walau worker di-restart di tengah proses.
- Project frozen → transfer tidak dikirim.
- 400 dari bank → FAILED tanpa retry.
- Server mockbank: idempotency (key sama body beda → 409) dan semua perilaku suffix 10.4.

DoD: `go test -race ./internal/payment/...` lulus, coverage ≥ 75%.

### 14.8 Phase 7: Integrasi penuh & E2E
Task:
- Compose lengkap dengan healthcheck dan `depends_on: condition: service_healthy`.
- `scripts/wait-healthy.sh`.
- `test/e2e` (Go, `//go:build e2e`, env `API_URL`, `MOCKBANK_URL`) mencakup semua skenario Section 15, memakai ID/kode unik agar bisa dijalankan ulang. Skenario node mati dan tamper boleh memanggil `docker compose` lewat `os/exec`.
- `scripts/demo.sh` (curl + jq, narasi untuk juri, memakai data Section 16, file contoh di `scripts/fixtures/`).
- `scripts/tamper.sh <node> <height>`: `ALTER TABLE blocks DISABLE TRIGGER blocks_append_only` → `UPDATE blocks SET raw = convert_to(replace(convert_from(raw,'UTF8'), '<nilai lama>', '<nilai baru>'),'UTF8') WHERE height = <h>` → `ENABLE TRIGGER`.

DoD:
```bash
make reset && make e2e     # dari state bersih, semua skenario lulus
make demo                  # berjalan tanpa error
```

### 14.9 Phase 8: Dokumentasi & polish
Task: `README.md` (quickstart ≤ 3 perintah, arsitektur, alur pencairan, cara demo, limitation), `docs/architecture.md` (diagram mermaid: topologi + sequence pencairan), `docs/api.md` (semua endpoint + contoh curl), `docs/security.md` (model kepercayaan + limitation), opsional `.github/workflows/ci.yml` (vet + test + integration dengan service postgres).

DoD: clone baru → ikuti README → `docker compose up` dan `make demo` berjalan; `make lint` bersih bila golangci-lint terpasang.

### 14.10 Stretch (hanya setelah MVP selesai)
- Leader rotation / failover (round-robin + timeout).
- Merkle tree + endpoint bukti inklusi tx.
- SQLite quick mode (`STORAGE=sqlite`).
- Signing key per user (admin/auditor menandatangani tx sendiri).
- Pemulihan node korup dari peer.
- Adapter bank nyata (mis. SNAP BI) di belakang interface `BankAdapter`.
- Frontend dashboard (Next.js) dan PWA warga.
- Metrics Prometheus, OpenAPI + Swagger UI.

---

## 15. Skenario Acceptance (E2E)
| ID | Skenario | Langkah | Hasil yang diharapkan |
|---|---|---|---|
| A | Happy path | PRJ-001; upload INVOICE, PROGRESS_REPORT, PROGRESS_PHOTO untuk M1; progress M1 = 30; cairkan M1 Rp450 jt | Receipt ACCEPTED + `PAYMENT_AUTHORIZED`; payment PAID ≤ 15 dtk; Committed = Paid = 450 jt; mockbank mencatat 1 transfer |
| B | Melebihi termin | Cairkan M1 Rp500 jt | REJECTED `ERR_MILESTONE_AMOUNT_EXCEEDED`; tidak ada panggilan bank; muncul di `/audit/rejections` |
| C | Progress kurang | M2 dengan progress 50 (syarat 70) | REJECTED, kode memuat `ERR_PROGRESS_NOT_REACHED` |
| D | Dokumen kurang | Tanpa PROGRESS_PHOTO | REJECTED, kode memuat `ERR_DOCUMENT_MISSING` |
| E | Duplikasi | Ulangi pencairan M1 dengan invoice yang sama setelah A | REJECTED `ERR_DUPLICATE_INVOICE` + `ERR_MILESTONE_ALREADY_DISBURSED` |
| F | Idempotency API | POST yang sama 2x dengan `Idempotency-Key` sama; lalu body beda dengan key sama | `payment_id` sama dan hanya 1 tx di chain; body beda → 409 |
| G | Freeze | Auditor freeze lalu admin mengajukan pencairan; admin mencoba freeze | `ERR_PROJECT_FROZEN`; freeze oleh admin → 403 |
| H | Rekening beda | Beneficiary ≠ rekening kontraktor | REJECTED `ERR_BENEFICIARY_MISMATCH` |
| I | Bank gagal | PRJ-002 (rekening …111) | AUTHORIZED → FAILED; Committed kembali 0; pengajuan ulang M1 ACCEPTED |
| J | Bank pending | PRJ-003 (…222) | PENDING → PAID |
| K | Bank timeout | PRJ-004 (…333) | UNKNOWN → PAID lewat inquiry; mockbank: transfers = 1 walau attempts > 1 |
| L | Bank 503 | Rekening …444 | Retry → PAID; attempts = 3 |
| M | Follower mati | Stop node3, kirim 3 tx, start node3 | Tx tetap commit (2/3); setelah sync head hash node3 = node1 |
| N | Leader mati | Stop node1, kirim tx | 503 `ERR_LEADER_UNAVAILABLE`; start node1 → submit berhasil lagi |
| O | Tamper | `UPDATE blocks` biasa; lalu `scripts/tamper.sh node2 <h>` | UPDATE biasa ditolak trigger; setelah bypass `/explorer/verify?node=node2` → `valid=false`, `first_invalid_height=h`; node1 tetap valid |
| P | Warga & QR | POST laporan, GET `qr.png`, GET ringkasan publik | 201; PNG valid; jumlah laporan bertambah; `contact` tidak ada di response publik |
| Q | Verifikasi dokumen | Upload file yang sama ke `/documents/verify`; lalu file yang diubah 1 byte | `registered=true`; file yang diubah → `registered=false` |

---

## 16. Data Seed Demo
User (DEV ONLY, lewat `SEED_USERS`): `admin` / `admin123` (ADMIN), `auditor` / `auditor123` (AUDITOR).

| Kode | Nama | Pagu (Rp) | Rekening kontraktor (bank / no.) | Milestone | Tujuan demo |
|---|---|---|---|---|---|
| PRJ-001 | Pembangunan Jembatan Desa Sukamaju | 1.500.000.000 | 002 / 1234567000 (CV Maju Jaya) | M1 Pondasi 450 jt (≥30%), M2 Struktur 600 jt (≥70%), M3 Finishing & serah terima 450 jt (100%, + BAST) | Happy path, penolakan, duplikasi, freeze |
| PRJ-002 | Rehabilitasi Puskesmas Kecamatan | 800.000.000 | 008 / 9876543111 | M1 400 jt (≥50%), M2 400 jt (100%) | Bank FAILED |
| PRJ-003 | Pembangunan Drainase Jalan Utama | 600.000.000 | 009 / 5556667222 | M1 300 jt (≥50%), M2 300 jt (100%) | Bank PENDING → PAID |
| PRJ-004 | Pengadaan Lampu Jalan Tenaga Surya | 400.000.000 | 014 / 1112223333 | M1 200 jt (≥50%), M2 200 jt (100%) | Bank timeout → UNKNOWN → PAID |

File contoh (PDF/PNG kecil) disimpan di `scripts/fixtures/`.

---

## 17. Progress Tracker
AI executor memperbarui bagian ini di akhir setiap fase.

- [x] Phase 0: Bootstrap
- [x] Phase 1: Blockchain core
- [x] Phase 2: Smart contract engine
- [x] Phase 3: Storage PostgreSQL
- [x] Phase 4: Node service & konsensus
- [x] Phase 5: API gateway
- [x] Phase 6: Payment orchestrator & mock bank
- [x] Phase 7: Integrasi penuh & E2E
- [x] Phase 8: Dokumentasi & polish

Status terakhir: MVP selesai (Phase 0–8 lulus penuh; `make fmt vet test build`, `make test-integration`, `make reset && make e2e` skenario A–Q, dan `make demo` semuanya hijau).

---

## 18. Decision Log
| # | Tanggal | Keputusan | Alasan |
|---|---|---|---|
| D1 | 2026-11-24 | Gin, bukan Fiber | Berbasis `net/http` standar, mudah dites dengan `httptest` |
| D2 | 2026-11-24 | `pgx` + SQL manual + golang-migrate, bukan sqlc/GORM | Kontrol penuh atas `BYTEA` dan trigger append-only, tanpa codegen |
| D3 | 2026-11-24 | `log/slog`, bukan Zerolog/Zap | Stdlib, tanpa dependency |
| D4 | 2026-11-24 | `caarlos0/env`, bukan Viper | Config cukup dari env |
| D5 | 2026-11-24 | PoA leader statis + vote mayoritas (leader statis **digantikan D16**; vote mayoritas tetap) | PBFT out of scope; failover masuk Stretch |
| D6 | 2026-11-24 | Go 1.27 mengikuti `go.mod` | Versi yang terpasang di mesin dev |
| D7 | 2026-11-24 | Smart contract = rules engine Go native, bukan VM/bahasa skrip | Deterministik, mudah dites |
| D8 | 2026-11-24 | Penolakan contract tetap dicatat on-chain (receipt REJECTED) | Audit trail transparan |
| D9 | 2026-11-24 | MVP hanya PostgreSQL; SQLite masuk Stretch | Mengurangi dua jalur storage |
| D10 | 2026-11-24 | `docker-compose.yml` di root repo | Agar `docker compose up` cukup dari root |
| D11 | 2026-11-24 | Key dev deterministik di-commit | Clone baru langsung jalan; ditandai DEV ONLY |
| D12 | 2026-11-24 | Port host di `docker-compose.yml` dapat di-override via env (`${POSTGRES_PORT:-5432}`, dst.) | Default tetap sesuai Section 7.3, namun tetap bisa jalan berdampingan bila port 5432/9001 sudah dipakai container lain di host dev |
| D13 | 2026-11-24 | `WorldState` mengindeks dokumen secara per-project (`ProjectDocuments[project_id][sha256]`) sekaligus indeks global `Documents[sha256]` | Sesuai Section 9.4 (`ERR_DUPLICATE_DOCUMENT`: hash sudah terdaftar di project), sehingga file fixture yang sama tetap dapat dipakai pada proyek berbeda sementara verifikasi global `/documents/verify` tetap bekerja |
| D14 | 2026-11-25 | Genesis block di-hardcode bergaya Bitcoin di `internal/blockchain/genesis.go` dengan payload coinbase hex implisit (bukan plaintext) bertimestamp `2026-11-25T00:17:00+07:00` (`1795540620000` ms UTC) dan hash tetap `d84391cdad64a1ac2cdc866d1e77630223e5062704dd35a0c71cea9cf559fc1d` | Permintaan eksplisit user agar pesan genesis tersimpan secara implisit seperti coinbase scriptSig Bitcoin; format hash header tetap sama (Section 8.3), golden vector diperbarui & diverifikasi ulang |
| D15 | 2026-12-02 | Validator terbuka tetapi bergerbang persetujuan: pendaftaran lewat tx on-chain `VALIDATOR_JOIN_REQUESTED` (self-signed), masuk setelah mayoritas validator aktif `VALIDATOR_VOTE` ADD; kuorum = `⌊N/2⌋+1` dari anggota saat ini; perubahan di blok H berlaku untuk blok H+1 | Otomatis tanpa persetujuan rentan Sybil (penyerang menguasai mayoritas lalu mengotorisasi pencairan palsu); PoW bisa reorg padahal transfer bank tidak bisa dibatalkan |
| D16 | 2026-12-02 | Leader bergiliran: `SlotLeader = members[(height+1+round) % N]`, `round = (now − head.timestamp) / ROUND_TIMEOUT_MS`; `LEADER_ID` dihapus | Menghapus single point of failure (node1 mati, blok tetap final ≤3 dtk) |
| D17 | 2026-12-02 | Keselamatan dari lock satu-vote-per-height (dipersist ke `LOCK_FILE` sebelum vote keluar); slot hanya untuk liveness; leader baru mengajukan ulang blok yang paling banyak di-lock. Ditolak: adopsi lock round tertinggi (bisa fork) dan cek slot di follower (hampa saat chain idle) | Dua mayoritas pasti beririsan. Konsekuensi: CFT bukan BFT, dan ada deadlock langka bila suara terpecah ≥3 ronde |
| D18 | 2026-12-02 | Node dapat diikuti siapa pun: `NODE_PRIVATE_KEY` opsional (tanpa key = observer yang memverifikasi dan me-relay), bootstrap peers file → DNS seed (TXT `id=url`) → `genesis.seed_nodes`, peer exchange `GET /p2p/peers?advertise=`; gossip tidak boleh membajak id validator dan maks 8 peer | Meniru discovery Bitcoin, tetapi node di sini adalah endpoint HTTP + id sehingga DNS memakai TXT, bukan A |
| D19 | 2026-12-02 | RPC konsensus dipindah dari `/internal/consensus/*` ke `/p2p/*` dan diautentikasi tanda tangan (proposal wajib membawa vote proposer); `X-Node-Key` di `/p2p` hanya bila `P2P_PUBLIC=false` (default) | Validator lembaga lain tidak memegang `NODE_API_KEY` lembaga lain. Mode publik membuka nomor rekening tanpa masking, sehingga default tertutup |
| D20 | 2026-12 | Explorer membaca validator set lewat `GET /api/v1/explorer/validators` (proxy `GET /p2p/validators` ke node mana pun yang hidup); `/explorer/nodes` tetap hanya menampilkan `NODE_URLS` | Perubahan terkecil; daftar node dinamis belum dibutuhkan |
| D21 | 2026-12-09 | Penemuan peer hanya lewat DNS seed (`dnsseed/`, record A + probe `/p2p/head` per IP dan port `DNS_SEED_PORTS`), ditanya ulang berkala. Dihapus: `PEERS`, `PEERS_FILE`/`peers.json`, `genesis.seed_nodes`, TXT seed, `PUBLIC_URL`, gossip `GET /p2p/peers`. Menggantikan sebagian D18 | Satu sumber yang jelas ala kontak pertama Bitcoin; gossip dan aturan kepercayaannya tidak lagi dibutuhkan. Harga: seed menjadi titik gagal untuk penemuan dan harus memuat semua validator genesis; hash genesis tidak berubah |

---

## 19. Known Limitations (untuk README & presentasi)
- Leader bergiliran (D16): validator mana pun boleh mati selama mayoritas validator aktif online; menambah validator menaikkan kuorum (N=4 → 3). (Section 8.6 dan 12.4 masih menggambarkan desain awal leader statis; D15–D19 yang berlaku.)
- Hanya tahan crash (crash-fault tolerant), bukan Byzantine-fault tolerant.
- Batas kepercayaan: `api-gateway` menandatangani tx atas nama user; identitas user dicatat di `actor`, tetapi signature per user masuk Stretch.
- Integrasi bank hanya mock; adapter bank nyata di belakang interface yang sama.
- World state di memori dan dibangun ulang lewat replay saat startup (O(n) terhadap jumlah block).
- Fork hanya dideteksi, tidak diselesaikan otomatis.
- Node yang DB-nya di-tamper akan menolak start (perilaku yang diharapkan); pemulihan otomatis dari peer masuk Stretch.
- Explorer publik memasking nomor rekening, sehingga publik tidak bisa menghitung ulang hash tx sendiri; verifikasi publik lewat endpoint `/explorer/verify`, sedangkan auditor mendapat payload utuh.
