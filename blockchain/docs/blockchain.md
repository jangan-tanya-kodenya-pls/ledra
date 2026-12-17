# Referensi Blockchain, Smart Contract & Payment State Machine

Dokumen ini menjelaskan model ledger permissioned Go, identitas genesis, seluruh tipe transaksi & event, aturan validasi smart contract, state machine pembayaran, perilaku mock bank untuk testing, dan spesifikasi kriptografi.

---

## 1. Model Jaringan & Identitas Chain

Sistem ini adalah **custom Go permissioned blockchain** (Proof-of-Authority dengan rotating proposer + mayoritas kuorum `⌊N/2⌋ + 1`), bukan jaringan EVM/Solidity.

- **Interaksi Frontend:** Frontend **tidak** terhubung ke RPC node, **tidak** memerlukan MetaMask/wallet signature, dan **tidak** memakai ABI. Seluruh transaksi dibangun dan ditandatangani oleh `api-gateway` (atau `worker`) menggunakan Ed25519.
- **Identitas Genesis (`deployments/genesis.json` & `internal/blockchain/genesis.go`):**

| Properti | Nilai |
|---|---|
| `chain_id` | `"golang-blockchain-dev"` |
| `genesis_time_ms` | `1795540620000` (`2026-11-24T17:17:00Z`) |
| `GenesisHash` (height 0) | `"d84391cdad64a1ac2cdc866d1e77630223e5062704dd35a0c71cea9cf559fc1d"` |
| `GenesisTxHash` | `"3c13d750634c5c5d34392f035be2d383be47f1e56c023e601ec8b491bc71a826"` |
| `GenesisTxRoot` | `"15959f3ac0a086e5e5aec857ba8f0b711e1187ea9a1b93e790a91db4c4a7b8ec"` |
| `GenesisReceiptRoot` | `"39c8b59e698ec22b6b67987b3062d3cae8859f3348624f13c3f04a7787f464cc"` |

**Validator Awal & Signer Terdaftar (`deployments/genesis.json`):**

| Entitas | ID | Tipe | `allowed_tx_types` |
|---|---|---|---|
| Validator 1 | `node1` | Validator (PoA) | Vote & propose block; juga bisa mengirim `VALIDATOR_VOTE` |
| Validator 2 | `node2` | Validator (PoA) | Vote & propose block; juga bisa mengirim `VALIDATOR_VOTE` |
| Validator 3 | `node3` | Validator (PoA) | Vote & propose block; juga bisa mengirim `VALIDATOR_VOTE` |
| REST API Gateway | `api-gateway` | Non-validator Signer | `PROJECT_CREATED`, `MILESTONE_PROGRESS_UPDATED`, `DOCUMENT_REGISTERED`, `DISBURSEMENT_REQUESTED`, `PROJECT_FROZEN`, `PROJECT_UNFROZEN`, `CITIZEN_REPORT_FILED` |
| Payment Worker | `payment-orchestrator` | Non-validator Signer | `PAYMENT_STATUS_RECORDED` |

> **Catatan Governance:** Validator set bersifat dinamis di chain (berawal dari 3 validator di `genesis.json`). Lembaga baru dapat langsung bergabung menjadi validator lewat `VALIDATOR_JOIN_REQUESTED` (`/internal/validators/apply`) tanpa persetujuan voting, sedangkan pengeluaran validator dilakukan dengan mayoritas suara `REMOVE` lewat `VALIDATOR_VOTE` (`/internal/validators/vote`). `[TODO/INCOMPLETE]` Saat ini belum ada endpoint REST API Gateway (`:8080`) untuk mutasi governance validator; hanya tersedia endpoint read-only `GET /api/v1/explorer/validators`.

---

## 2. Katalog 11 Tipe Transaksi & Events

Sumber: `internal/blockchain/transaction.go`, `internal/blockchain/validatorset.go`, `internal/smartcontract/payloads.go`.

| `tx.type` | Signer Diizinkan | `actor_role` | Field Payload Utama | Event (`receipt.event`) |
|---|---|---|---|---|
| `GENESIS` | `genesis` (block 0 only) | `SYSTEM` | `coinbase` | `""` |
| `PROJECT_CREATED` | `api-gateway` | `ADMIN` | `project_id, code, name, agency, location, fiscal_year, budget_ceiling, contractor, milestones` | `""` |
| `MILESTONE_PROGRESS_UPDATED` | `api-gateway` | `ADMIN` | `project_id, milestone_id, progress, note, evidence_hashes` | `""` |
| `DOCUMENT_REGISTERED` | `api-gateway` | `ADMIN` | `project_id, milestone_id, doc_type, sha256, file_name, mime, size_bytes` | `""` |
| `DISBURSEMENT_REQUESTED` | `api-gateway` | `ADMIN` | `project_id, milestone_id, amount, invoice_number, beneficiary, document_hashes` | `"PAYMENT_AUTHORIZED"` (saat `ACCEPTED`) |
| `PAYMENT_STATUS_RECORDED` | `payment-orchestrator` | `SYSTEM` | `payment_id, status, bank_reference, bank_message, attempt` | `""` |
| `PROJECT_FROZEN` | `api-gateway` | `AUDITOR` | `project_id, reason` | `""` |
| `PROJECT_UNFROZEN` | `api-gateway` | `AUDITOR` | `project_id, reason` | `""` |
| `CITIZEN_REPORT_FILED` | `api-gateway` | `PUBLIC` | `report_id, project_id, category, content_hash, photo_hash` | `""` |
| `VALIDATOR_JOIN_REQUESTED` | Self-signed (`validator_id == signer`) | `SYSTEM` | `validator_id, public_key, url, organization` | `"VALIDATOR_ADDED"` |
| `VALIDATOR_VOTE` | Validator aktif | `SYSTEM` | `candidate_id, action` (`ADD` \| `REJECT` \| `REMOVE`) | `"VALIDATOR_ADDED"` / `"VALIDATOR_APPLICATION_REJECTED"` / `"VALIDATOR_REMOVED"` (saat kuorum tercapai) |

---

## 3. Aturan Validasi Smart Contract & Governance

Semua transaksi bisnis (`internal/smartcontract/rules.go`) menggunakan `json.NewDecoder` dengan `DisallowUnknownFields()`. Pelanggaran tidak membatalkan block, melainkan mencatat receipt `REJECTED` dengan daftar `codes` (`reasons` di REST API).

### 3.1 Aturan `DISBURSEMENT_REQUESTED` (`R00`–`R13`)
Dieksekusi berurutan pada `applyDisbursementRequested`. Aturan `R00`, `R01`, dan `R07` langsung mengembalikan receipt `REJECTED` jika gagal; aturan lainnya diakumulasi dalam array `codes`:

| Rule | Kondisi Validasi | Kode Penolakan (`reasons[]`) | Stop Early? |
|---|---|---|---|
| `R00` | Payload valid & tidak ada field kosong (`project_id`, `milestone_id`, `invoice_number`, `beneficiary.*`) | `ERR_INVALID_PAYLOAD` | Ya |
| `R01` | Proyek `project_id` ada di `WorldState.Projects` | `ERR_PROJECT_NOT_FOUND` | Ya |
| `R02` | `project.frozen == false` | `ERR_PROJECT_FROZEN` | Tidak |
| `R03` | `amount > 0` | `ERR_INVALID_AMOUNT` | Tidak |
| `R04` | `amount <= project.budget_ceiling - project.committed` | `ERR_BUDGET_EXCEEDED` | Tidak |
| `R05` | `trim(beneficiary.bank_code) == contractor.bank_code` dan `trim(beneficiary.account_number) == contractor.account_number` | `ERR_BENEFICIARY_MISMATCH` | Tidak |
| `R06` | `upper(trim(invoice_number))` belum dipakai oleh payment non-`FAILED` di proyek yang sama | `ERR_DUPLICATE_INVOICE` | Tidak |
| `R07` | `milestone_id` ada di `project.milestones` | `ERR_MILESTONE_NOT_FOUND` | Ya (skip `R08–R13`) |
| `R08` | Seluruh milestone dengan `seq < target.seq` sudah memiliki payment berstatus `PAID` | `ERR_MILESTONE_ORDER` | Tidak |
| `R09` | `amount <= milestone.amount` | `ERR_MILESTONE_AMOUNT_EXCEEDED` | Tidak |
| `R10` | `milestone.progress >= milestone.required_progress` | `ERR_PROGRESS_NOT_REACHED` | Tidak |
| `R11` | Setiap hash di `document_hashes` harus terdaftar di proyek yang sama DAN memiliki `doc.milestone_id == target.milestone_id` | `ERR_DOCUMENT_UNKNOWN` | Tidak |
| `R12` | Gabungan `doc_type` dari `document_hashes` valid mencakup seluruh `milestone.required_doc_types` | `ERR_DOCUMENT_MISSING` | Tidak |
| `R13` | `milestone.active_payment_id == ""` (belum ada payment aktif non-`FAILED`) | `ERR_MILESTONE_ALREADY_DISBURSED` | Tidak |

**Efek saat `ACCEPTED`:** Membuat `Payment` dengan `payment_id = tx.hash`, `status = "AUTHORIZED"`, `project.committed += amount`, `milestone.active_payment_id = tx.hash`, dan `receipt.event = "PAYMENT_AUTHORIZED"`.

### 3.2 Aturan Transaksi Bisnis Lainnya

| Tipe Transaksi | Aturan Utama | Kode Penolakan |
|---|---|---|
| `PROJECT_CREATED` | `project_id` unik; `budget_ceiling > 0`; semua field `contractor` non-kosong; `milestones` non-kosong, `seq` terurut `1..N`, `milestone_id` unik, `amount > 0`, `required_progress` `0..100` dan non-decreasing, semua `required_doc_types` valid (`CONTRACT`, `INVOICE`, `PROGRESS_REPORT`, `PROGRESS_PHOTO`, `BAST`, `OTHER`), dan total `amount` milestone `<= budget_ceiling` | `ERR_INVALID_PAYLOAD`, `ERR_PROJECT_EXISTS`, `ERR_INVALID_BUDGET`, `ERR_INVALID_CONTRACTOR`, `ERR_INVALID_MILESTONE`, `ERR_MILESTONES_EXCEED_BUDGET` |
| `MILESTONE_PROGRESS_UPDATED` | Proyek ada & tidak frozen; milestone ada; `0 <= progress <= 100`; `progress >= current_progress` (boleh sama, tidak boleh turun) | `ERR_INVALID_PAYLOAD`, `ERR_PROJECT_NOT_FOUND`, `ERR_PROJECT_FROZEN`, `ERR_MILESTONE_NOT_FOUND`, `ERR_INVALID_PROGRESS`, `ERR_PROGRESS_REGRESSION` |
| `DOCUMENT_REGISTERED` | Proyek & milestone ada; `doc_type` valid; `sha256` 64 hex lowercase; belum pernah terdaftar di proyek yang sama | `ERR_INVALID_PAYLOAD`, `ERR_PROJECT_NOT_FOUND`, `ERR_MILESTONE_NOT_FOUND`, `ERR_INVALID_DOC_TYPE`, `ERR_INVALID_HASH`, `ERR_DUPLICATE_DOCUMENT` |
| `PROJECT_FROZEN` / `PROJECT_UNFROZEN` | `actor_role == "AUDITOR"`; proyek ada; status `frozen` harus berlawanan dengan aksi (`!frozen` untuk freeze, `frozen` untuk unfreeze) | `ERR_INVALID_PAYLOAD`, `ERR_FORBIDDEN_ROLE`, `ERR_PROJECT_NOT_FOUND`, `ERR_ALREADY_FROZEN`, `ERR_NOT_FROZEN` |
| `CITIZEN_REPORT_FILED` | Proyek ada; `category` ∈ `{QUALITY, DELAY, FRAUD, OTHER}`; `content_hash` & (jika ada) `photo_hash` 64 hex lowercase; `report_id` belum ada | `ERR_INVALID_PAYLOAD`, `ERR_PROJECT_NOT_FOUND`, `ERR_INVALID_CATEGORY`, `ERR_INVALID_HASH`, `ERR_DUPLICATE_REPORT` |
| `PAYMENT_STATUS_RECORDED` | `payment_id` ada; `status` valid; transisi lolos `CanTransitionPaymentStatus` | `ERR_INVALID_PAYLOAD`, `ERR_PAYMENT_NOT_FOUND`, `ERR_INVALID_STATUS`, `ERR_INVALID_TRANSITION` |

### 3.3 Aturan Governance Validator (`internal/blockchain/validatorset.go`)
- `VALIDATOR_JOIN_REQUESTED`: `validator_id` cocok `[A-Za-z0-9._-]{1,64}` dan `== tx.signer`; `url` absolute `http(s)`; ID belum menjadi member dan belum pernah dipakai public key lain (`GOV_INVALID_PAYLOAD`, `GOV_ALREADY_MEMBER`, `GOV_ID_TAKEN`). Saat ter-commit di blok H, kandidat **langsung masuk ke `validators` aktif** (`EventValidatorAdded`) dan berlaku mulai **block berikutnya** (`H+1`).
- `VALIDATOR_VOTE`: signer adalah validator aktif (`GOV_SIGNER_NOT_VALIDATOR`); untuk `REMOVE` harus member (`GOV_NOT_MEMBER`) dan bukan validator terakhir (`GOV_LAST_VALIDATOR`); untuk `ADD`/`REJECT` (backward-compatibility jika ada antrean lama) harus ada di `applications` (`GOV_NO_APPLICATION`); 1 suara per validator per `(action, candidate_id)` (`GOV_DUPLICATE_VOTE`). Perubahan berlaku di **block berikutnya** (`H+1`).

### 3.4 Invariant Keuangan On-Chain
Di setiap block committed, smart contract menjaga invariant:
- `0 <= project.paid <= project.committed <= project.budget_ceiling`
- Setiap milestone memiliki paling banyak **1 payment aktif** (status `AUTHORIZED`, `PENDING`, atau `UNKNOWN`).

---

## 4. State Machine Pembayaran & Skenario Mock Bank

### 4.1 Transisi Status (`CanTransitionPaymentStatus`)
Transisi status identik (mis. `PENDING` → `PENDING`) dan transisi keluar dari `PAID` atau `FAILED` **selalu ditolak**:

```text
AUTHORIZED ──▶ PENDING  ──▶ PAID (terminal: project.paid += amount)
    │            │  ▲
    │            ▼  │
    ├────────▶ UNKNOWN ───▶ FAILED (terminal: project.committed -= amount,
    │            │           milestone.active_payment_id = "")
    └────────────┴─────────▶ PAID / FAILED
```

| Dari | Tujuan yang Diizinkan |
|---|---|
| `AUTHORIZED` | `PENDING`, `UNKNOWN`, `PAID`, `FAILED` |
| `PENDING` | `UNKNOWN`, `PAID`, `FAILED` |
| `UNKNOWN` | `PENDING`, `PAID`, `FAILED` |
| `PAID` | *(terminal — tidak ada)* |
| `FAILED` | *(terminal — tidak ada)* |

**Catatan Operasional Worker (`internal/payment/orchestrator.go`):**
- Worker polling `AUTHORIZED` setiap `POLL_INTERVAL_MS` (default 1000 ms) dan rekonsiliasi `PENDING,UNKNOWN` setiap `RECONCILE_INTERVAL_MS` (default 3000 ms).
- Jika `project.frozen == true`, worker **menahan** pengiriman transfer ke bank (status tetap `AUTHORIZED` sampai proyek di-unfreeze).
- Jika bank mengembalikan 5xx atau timeout setelah `BANK_MAX_RETRIES` (default 3x retry, total 4 percobaan), status dicatat sebagai `UNKNOWN` (bukan `FAILED`) agar rekonsiliasi `GET /v1/transfers/{id}` memastikan tidak terjadi double transfer.
- Saat status menjadi `FAILED`, `project.committed` dikurangi kembali dan `milestone.active_payment_id` dikosongkan, sehingga Admin dapat mengajukan ulang pencairan untuk milestone tersebut (termasuk dengan nomor invoice yang sama maupun baru).

### 4.2 Suffix Rekening Mock Bank (`:8090`, Dev/Testing Only)
Perilaku simulator `mockbank` ditentukan dari 3 digit terakhir `account_number` pada contractor & beneficiary:

| 3 Digit Terakhir `account_number` | Perilaku `mockbank` | Transisi Status On-Chain |
|---|---|---|
| `...111` | Langsung `FAILED` (`message: "REKENING_TIDAK_VALID"`) | `AUTHORIZED` → `FAILED` |
| `...222` | Awal `PENDING` (`TRANSFER_IN_PROGRESS`), lalu otomatis menjadi `PAID` setelah `PENDING_DELAY_MS` (default 5000 ms) | `AUTHORIZED` → `PENDING` → `PAID` |
| `...333` | Dicatat `PAID`, tetapi response `POST /v1/transfers` ditunda `TIMEOUT_DELAY_MS` (5000 ms > `BANK_TIMEOUT_MS` 3000 ms); `GET` inquiry cepat | `AUTHORIZED` → `UNKNOWN` → `PAID` (via rekonsiliasi, tepat 1 transfer) |
| `...444` | 2 `POST /v1/transfers` pertama membalas `503 Service Unavailable`, percobaan ke-3 membalas `201 PAID` | Retry otomatis → `PAID` (`attempt: 3`) |
| Lainnya (mis. `1234567000`) | Langsung `201 PAID` (`TRANSFER_SETTLED`) | `AUTHORIZED` → `PAID` |

---

## 5. Spesifikasi Kriptografi & Hashing

Sumber: `internal/blockchain/hasher.go`, `internal/blockchain/crypto.go`, dan `internal/report/handler.go`.

- `tx.hash = sha256_hex(chain_id + "\n" + type + "\n" + signer + "\n" + actor + "\n" + actor_role + "\n" + nonce + "\n" + timestamp_ms + "\n" + payload)`
- `tx.signature = base64std(Ed25519.Sign(privKey, raw_32_bytes(tx.hash)))`
- `tx_root = sha256_hex(raw_32_bytes(tx_0.hash) || raw_32_bytes(tx_1.hash) || ...)` (untuk list kosong: `sha256_hex("")`)
- `receipt_root = sha256_hex(json.Marshal(receipts))`
- `block.hash = sha256_hex(chain_id + "|" + height + "|" + prev_hash + "|" + timestamp_ms + "|" + tx_root + "|" + receipt_root + "|" + proposer)`
- `vote.signature = base64std(Ed25519.Sign(validatorPrivKey, raw_32_bytes(block.hash)))`
- `content_hash` laporan warga: `sha256_hex(project_id + "|" + category + "|" + description + "|" + photo_sha256)` (`photo_sha256` string kosong `""` jika tanpa foto).
- **Canonical Payload:** Node menolak transaksi dengan `400 ERR_NON_CANONICAL_PAYLOAD` jika `payload` tidak valid JSON atau hasil `json.Marshal(payload)` tidak byte-identik dengan input.
