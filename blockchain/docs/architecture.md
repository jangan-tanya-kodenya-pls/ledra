# Arsitektur Sistem Golang Blockchain

Dokumen ini menjelaskan topologi runtime, alur transaksi & pencairan dana, desain blockchain inti, smart contract deterministik, serta penyimpanan append-only.

---

## 1. Topologi Runtime

Seluruh layanan dikemas dalam satu Docker image multi-stage (`golang:1.27-alpine` → `alpine:3.22` non-root) dan memilih binary lewat `command`.

```mermaid
flowchart TD
    Admin["Admin / Auditor (JWT)"] --> API["api :8080\n(REST Gateway, Auth, Upload, QR, Masking)"]
    Citizen["Warga (Publik)"] --> API

    API -->|"/internal/* (X-Node-Key)"| N1["node1 :9001\n(Leader PoA)"]
    API -->|"/internal/* (X-Node-Key)"| N2["node2 :9002\n(Validator)"]
    API -->|"/internal/* (X-Node-Key)"| N3["node3 :9003\n(Validator)"]

    N1 <-->|"propose / vote / commit / sync"| N2
    N1 <-->|"propose / vote / commit / sync"| N3
    N2 <-->|"sync"| N3

    Worker["worker :8081\n(Payment Orchestrator)"] -->|"Baca state committed &\nkirim PAYMENT_STATUS_RECORDED"| N1
    Worker -->|"POST /v1/transfers (Idempotency-Key)\nGET /v1/transfers/{id}"| Bank["mockbank :8090\n(Bank Sandbox)"]

    API --> PGAPI[("PostgreSQL :5432\nDB: api")]
    N1 --> PGN1[("PostgreSQL :5432\nDB: node1")]
    N2 --> PGN2[("PostgreSQL :5432\nDB: node2")]
    N3 --> PGN3[("PostgreSQL :5432\nDB: node3")]
```

---

## 2. Sequence Diagram Alur Pencairan Anggaran

```mermaid
sequenceDiagram
    actor Admin
    participant API as api (:8080)
    participant DB as Postgres (api)
    participant N1 as node1 (Leader)
    participant N2 as node2 & node3 (Validators)
    participant W as worker (Orchestrator)
    participant Bank as mockbank (:8090)

    Admin->>API: POST /api/v1/projects/{id}/disbursements?wait=true<br/>(Idempotency-Key: K)
    API->>DB: Cek idempotency_keys(actor, K)
    API->>API: Bangun & tanda tangani tx DISBURSEMENT_REQUESTED (Ed25519)
    API->>N1: POST /internal/tx (X-Node-Key)
    N1->>N1: Validasi stateless (hash, sig, nonce, canonical JSON) & masuk mempool
    API->>DB: Simpan idempotency_keys(actor, K, req_hash, tx_hash)

    loop Setiap BLOCK_INTERVAL_MS (1 detik)
        N1->>N1: Eksekusi smart contract (R00-R13) pada CLONE WorldState
        N1->>N2: POST /internal/consensus/propose (candidate block)
        N2->>N2: Validasi block + re-execute smart contract + cocokkan receipt_root
        N2-->>N1: 200 Vote (tanda tangan Ed25519 atas block.Hash)
        N1->>N1: Kuorum >= 2 tercapai -> Append BYTEA ke DB -> Commit WorldState
        N1->>N2: POST /internal/consensus/commit (block + signatures kuorum)
        N2->>N2: Verifikasi penuh + Append BYTEA ke DB -> Commit WorldState
    end

    API-->>Admin: 200 OK (status: AUTHORIZED + event PAYMENT_AUTHORIZED, atau REJECTED + reasons)

    loop Setiap POLL_INTERVAL_MS (1 detik)
        W->>N1: GET /internal/state/payments?status=AUTHORIZED
        W->>N1: GET /internal/state/projects/{id} (cek proyek tidak frozen)
        W->>Bank: POST /v1/transfers (Idempotency-Key = payment_id)
        alt Bank menjawab PAID / FAILED / PENDING
            Bank-->>W: 201 {bank_reference, status, message}
            W->>N1: POST /internal/tx (PAYMENT_STATUS_RECORDED)
        else Bank 5xx / timeout (setelah retry backoff)
            W->>N1: POST /internal/tx (PAYMENT_STATUS_RECORDED: UNKNOWN)
        end
    end

    loop Setiap RECONCILE_INTERVAL_MS (3 detik)
        W->>N1: GET /internal/state/payments?status=PENDING,UNKNOWN
        W->>Bank: GET /v1/transfers/{payment_id}
        alt Status berubah (mis. PAID / FAILED)
            W->>N1: POST /internal/tx (PAYMENT_STATUS_RECORDED: PAID/FAILED)
        else 404 (bank belum menerima)
            W->>Bank: POST /v1/transfers dengan Idempotency-Key sama
        end
    end
```

---

## 3. Komponen Inti

### 3.1 Blockchain Core (`internal/blockchain`)
Package `internal/blockchain` bebas dari dependency transport, database, maupun aturan bisnis (`smartcontract`, `payment`, `http`, `storage/postgres`). Kontrak antar lapisan dilakukan lewat interface `Executor`, `BlockStore`, dan `PeerClient`.

Format kriptografi deterministik:
- `tx.Hash = SHA256(chain_id "\n" type "\n" signer "\n" actor "\n" actor_role "\n" nonce "\n" timestamp_ms "\n" payload)`
- `tx.Signature = base64std(Ed25519.Sign(priv_signer, raw(tx.Hash)))`
- `TxRoot = SHA256(raw(tx_0.Hash) || raw(tx_1.Hash) || ...)` (untuk block kosong: `SHA256("")`)
- `ReceiptRoot = SHA256(json.Marshal(block.Receipts))`
- `block.Hash = SHA256(chain_id "|" height "|" prev_hash "|" timestamp_ms "|" tx_root "|" receipt_root "|" proposer)`
- `vote.Signature = base64std(Ed25519.Sign(priv_validator, raw(block.Hash)))`

Canonical payload dijamin dengan menolak transaksi apabila `!json.Valid(payload)` atau `json.Marshal(json.RawMessage(payload))` tidak byte-identik dengan `payload`.

### 3.2 Smart Contract Engine (`internal/smartcontract`)
- Fungsi murni atas `(WorldState, Transaction, blockTimeMs)` tanpa `time.Now()`, randomness, I/O, float, atau iterasi map non-deterministik.
- Selalu dieksekusi di atas hasil `WorldState.Clone()`; state committed hanya diganti setelah `BlockStore.Append` dengan tanda tangan kuorum berhasil.
- Seluruh nominal uang disimpan sebagai `int64` Rupiah dengan invariant terjaga di setiap block:
  - `0 <= Paid <= Committed <= BudgetCeiling`
  - Setiap milestone maksimal memiliki 1 payment aktif (non-`FAILED`).

### 3.3 Penyimpanan Append-Only (`internal/storage/postgres`)
- Tabel `blocks` menyimpan hasil `json.Marshal(Block)` secara mentah pada kolom `raw BYTEA` (bukan `JSONB`) agar urutan key, escaping `&<>`, dan byte unicode tidak pernah berubah saat roundtrip.
- Trigger `blocks_append_only` dan `blocks_no_truncate` menolak `UPDATE`, `DELETE`, dan `TRUNCATE` di level PostgreSQL.
- `Append` dijalankan di dalam transaksi dengan `LOCK TABLE blocks IN SHARE ROW EXCLUSIVE MODE` untuk memastikan `height == max_height + 1`.
- Saat startup, node memverifikasi block 0 terhadap `genesis.json` lalu melakukan replay penuh seluruh block; node menolak berjalan bila ditemukan block korup.
