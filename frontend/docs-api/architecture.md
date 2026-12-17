# Arsitektur Sistem Golang Blockchain

> Kembali ke [Index Dokumentasi](README.md).

Dokumen ini menjelaskan topologi runtime, alur transaksi & pencairan dana, desain blockchain inti, smart contract deterministik, serta penyimpanan append-only.

---

## 1. Topologi Runtime

Seluruh layanan dikemas dalam satu Docker image multi-stage (`golang:1.27-alpine` → `alpine:3.22` non-root) dan memilih binary lewat `command`.

```mermaid
flowchart TD
    Admin["Admin / Auditor (JWT)"] --> API["api :8080\n(REST Gateway, Auth, Upload, QR, Masking)"]
    Citizen["Warga (Publik)"] --> API

    API -->|"/internal/* (X-Node-Key)"| N1["node1 :9001\n(Validator PoA)"]
    API -->|"/internal/* (X-Node-Key)"| N2["node2 :9002\n(Validator PoA)"]
    API -->|"/internal/* (X-Node-Key)"| N3["node3 :9003\n(Validator PoA)"]

    N1 <-->|"propose / vote / commit / sync"| N2
    N1 <-->|"propose / vote / commit / sync"| N3
    N2 <-->|"sync / propose / vote"| N3

    Worker["worker :8081\n(Payment Orchestrator)"] -->|"Baca state committed &\nkirim PAYMENT_STATUS_RECORDED"| N1
    Worker -->|"POST /v1/transfers (Idempotency-Key)\nGET /v1/transfers/{id}"| Bank["mockbank :8090\n(Bank Sandbox)"]

    API --> PGAPI[("PostgreSQL :5432\nDB: api")]
    N1 --> FSN1[("filestore nc*.dat\n(atau PG node1)")]
    N2 --> FSN2[("filestore nc*.dat\n(atau PG node2)")]
    N3 --> FSN3[("filestore nc*.dat\n(atau PG node3)")]
```

---

## 2. Sequence Diagram Alur Pencairan Anggaran

```mermaid
sequenceDiagram
    actor Admin
    participant API as api (:8080)
    participant DB as Postgres (api)
    participant N1 as Validator giliran (leader slot)
    participant N2 as Validator lain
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
        N1->>N2: POST /p2p/consensus/propose (candidate block + tanda tangan proposer)
        N2->>N2: Validasi block + re-execute smart contract + cocokkan receipt_root
        N2->>N2: Lock: hanya vote 1 blok per height
        N2-->>N1: 200 Vote (tanda tangan Ed25519 atas block.Hash)
        N1->>N1: Kuorum mayoritas tercapai -> Append BYTEA ke DB -> Commit WorldState
        N1->>N2: POST /p2p/consensus/commit (block + signatures kuorum)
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

### 3.3 Penyimpanan Append-Only (`filestore` & `postgres`)
Node mendukung dua implementasi `BlockStore` (`internal/app/node.go`):
- **Default Compose (`filestore`, `BLOCKS_DIR=/data/blocks`):** menyimpan block secara append-only ke flat file `nc00000.dat`, `nc00001.dat`, ... (maks 128 MiB per file) dengan framing `[4-byte magic "NCHN"][4-byte little-endian length][JSON block]`. Lock konsensus disimpan di `BLOCKS_DIR/consensus-lock.json`.
- **Alternatif PostgreSQL (`DATABASE_URL`, bila `BLOCKS_DIR` kosong):** tabel `blocks` menyimpan hasil `json.Marshal(Block)` secara mentah pada kolom `raw BYTEA` (bukan `JSONB`) agar urutan key, escaping `&<>`, dan byte unicode tidak berubah saat roundtrip. Trigger `blocks_append_only` dan `blocks_no_truncate` menolak `UPDATE`, `DELETE`, dan `TRUNCATE` di level PostgreSQL, dengan `LOCK TABLE blocks IN SHARE ROW EXCLUSIVE MODE` saat `Append`.
- Saat startup, node memverifikasi block 0 terhadap `genesis.json` lalu melakukan replay penuh seluruh block; node menolak berjalan bila ditemukan block korup.

## Jaringan Node Multi-Lembaga & Peer Discovery

Jaringan dibuka seperti Bitcoin, tetapi tetap sesuai kebutuhan audit anggaran pemerintah: **siapa pun boleh menjalankan node dan memverifikasi chain, tetapi hanya validator yang terdaftar di genesis yang boleh membuat dan menandatangani blok.**

| Peran | Syarat | Yang dilakukan |
|---|---|---|
| **Validator** | `NODE_ID` ada di validator set on-chain + `NODE_PRIVATE_KEY` yang cocok | Membuat blok saat gilirannya, vote/tanda tangan blok (kuorum mayoritas), sinkronisasi, relay |
| **Observer (full node)** | `NODE_ID` bebas (private key opsional) | Unduh semua blok, verifikasi hash + tanda tangan kuorum sendiri dari genesis, sajikan blok ke node lain. Tidak pernah vote |

### Menjadi validator (siapa pun, dengan persetujuan)

Validator set dimulai dari `genesis.validators`, lalu berubah lewat transaksi on-chain. Siapa pun boleh mendaftar tanpa izin, seperti Bitcoin. Bedanya, kursi validator baru diberikan setelah mayoritas validator aktif menyetujui. Tanpa persetujuan, penyerang cukup menjalankan banyak node untuk menguasai mayoritas lalu mengotorisasi pencairan anggaran palsu, padahal transfer bank tidak bisa dibatalkan.

| Transaksi | Ditandatangani oleh | Efek |
|---|---|---|
| `VALIDATOR_JOIN_REQUESTED` `{validator_id, public_key, url, organization}` | key calon sendiri (self-signed) | Masuk daftar `applications` |
| `VALIDATOR_VOTE` `{candidate_id, action: ADD}` | validator aktif | Saat suara ≥ mayoritas → calon menjadi validator |
| `VALIDATOR_VOTE` `{candidate_id, action: REJECT}` | validator aktif | Saat suara ≥ mayoritas → pendaftaran dihapus |
| `VALIDATOR_VOTE` `{candidate_id, action: REMOVE}` | validator aktif | Saat suara ≥ mayoritas → validator dikeluarkan (minimal 1 tersisa) |

Perubahan di blok H berlaku mulai blok H+1, dan kuorum dihitung ulang (`⌊N/2⌋+1`). Semua node, termasuk observer, membangun validator set yang sama dengan me-replay chain. Satu id hanya bisa dipakai oleh satu public key.

Langkah untuk lembaga baru:

```bash
go run ./cmd/keygen -node lembaga-x          # NODE_ID + NODE_PRIVATE_KEY baru (simpan rahasia)
# jalankan node dengan env tsb (alamatnya harus bisa dijangkau validator), tunggu sinkron, lalu:
curl -H 'X-Node-Key: <key node sendiri>' -H 'Content-Type: application/json' \
  -X POST http://localhost:9000/internal/validators/apply \
  -d '{"url":"https://node.lembaga-x.example","organization":"Lembaga X"}'
```

Setiap operator validator yang setuju menjalankan perintah berikut di node masing-masing:

```bash
curl -H 'X-Node-Key: <key>' -H 'Content-Type: application/json' -X POST http://<node>/internal/validators/vote \
  -d '{"candidate_id":"lembaga-x","action":"ADD"}'
curl -H 'X-Node-Key: <key>' http://<node>/p2p/validators     # validator, pendaftar, suara, slot_leader
```

Node calon otomatis mulai vote dan membuat blok begitu ia melihat dirinya di validator set. Tidak perlu restart. Demo lokal: `docker compose --profile outsider up -d lembaga-x` (`deployments/env/lembaga-x.env`).

### Leader bergiliran & keamanan konsensus

- **Giliran:** `validators_terurut[(height + round) % N]`, dengan `round = (now − timestamp_head) / ROUND_TIMEOUT_MS` (default 3 dtk). Jika validator yang mendapat giliran mati, giliran berpindah ke validator berikutnya setelah satu slot.
- **Lock satu-vote-per-height:** validator hanya menandatangani satu blok per height. Dua mayoritas pasti beririsan, jadi dua blok berbeda tidak mungkin sama-sama final. Lock disimpan ke `BLOCKS_DIR/consensus-lock.json` (`LOCK_FILE`) sebelum vote dikirim, sehingga tetap berlaku setelah restart.
- **Re-propose:** sebelum membuat blok baru, leader menanyakan `GET /p2p/consensus/lock?height=` ke validator lain. Jika ada yang sudah terkunci pada suatu blok, blok itulah yang diajukan ulang, sehingga chain tetap berjalan setelah ronde yang gagal.
- **Proposal ditandatangani:** proposal wajib membawa vote proposer. Karena itu RPC konsensus aman berada di `/p2p/*` tanpa API key bersama, dan validator dari lembaga lain tidak perlu mengetahui `NODE_API_KEY` lembaga lain.
- **Transaksi:** node yang menerima tx meneruskannya ke semua validator (`POST /p2p/tx`, tanpa diteruskan ulang), sehingga validator mana pun yang mendapat giliran bisa memasukkannya ke blok.
- **Batas:** protokol ini crash-fault tolerant, bukan BFT (lihat `docs/security.md`).

### Menemukan peer: DNS seed saja

Seperti kontak pertama node Bitcoin, satu-satunya sumber peer adalah **DNS seed** (domain bawaan `seed.lokal.test`, diubah lewat `DNS_SEEDS`). Tidak ada daftar peer di konfigurasi, tidak ada `peers.json`, dan tidak ada gossip antar-node. `[TODO/INCOMPLETE]` Source code service `dnsseed/` berada di luar repository ini (tidak disertakan di root repo).

1. Node meminta record **A** domain seed. Seed menjawab hingga 10 IP node yang aktif (crawler seed memeriksa TCP ke port node).
2. Record A tidak membawa port dan id, jadi node mencoba tiap `IP:port` dari `DNS_SEED_PORTS` lewat `GET /p2p/head` dan membaca `node_id`.
3. Node yang menjawab masuk ke buku alamat (`GET /internal/peers` menampilkannya). Seed ditanya ulang tiap `DISCOVERY_INTERVAL_MS` (dan tiap 2 detik selama belum ada peer), sehingga node yang start belakangan atau yang baru terlihat crawler tetap ditemukan.
4. `DNS_RESOLVER=host:port` mengirim query ke server DNS pada port nonstandar; kosong berarti DNS sistem.

Konsekuensi yang disengaja:
- **Seed harus memuat semua validator.** Validator genesis tidak punya URL di chain, jadi node hanya mengenal validator yang dikembalikan seed. Validator yang bergabung lewat chain membawa URL on-chain, sehingga tetap dikenal.
- **Seed adalah titik kepercayaan dan titik gagal untuk penemuan.** Seed mati berarti node baru tidak menemukan siapa pun; node yang sudah berjalan memakai buku alamat di memori sampai restart. Jalankan lebih dari satu seed dengan `DNS_SEEDS=a,b`.
- Crawler seed hanya memeriksa IP yang didaftarkan operator; IP baru harus ditambahkan manual.
- Blok dari peer mana pun tetap diverifikasi kuorum tanda tangan validator. Peer non-validator yang menyajikan chain berbeda hanya diblokir dari sinkronisasi, tidak menyalakan status `fork_detected` global. Propose/commit hanya dikirim ke validator.

### Endpoint P2P

| Endpoint | Fungsi |
|---|---|
| `GET /p2p/head` | head chain |
| `GET /p2p/blocks?from=&limit=` | unduh blok (maks 100) |
| `GET /p2p/validators` | validator set, pendaftar, suara, slot leader |
| `POST /p2p/tx` | relay tx bertanda tangan ke mempool |
| `POST /p2p/consensus/propose`, `/commit`, `GET /p2p/consensus/lock` | konsensus (diautentikasi tanda tangan) |

**Mode konsorsium (default, `P2P_PUBLIC=false`)**: `/p2p/*` butuh header `X-Node-Key`, sehingga hanya lembaga yang diberi kunci yang bisa menjalankan observer.
**Mode publik (`P2P_PUBLIC=true`)**: siapa pun bisa sinkron, mengirim tx yang sudah ditandatangani, dan (setelah disetujui) menjadi validator tanpa kunci bersama. Ini diperlukan bila validator berasal dari lembaga yang tidak berbagi `NODE_API_KEY`. ⚠️ Payload blok berisi nomor rekening kontraktor **tanpa masking**; aktifkan hanya bila data tersebut memang boleh dibuka ke publik.

### Menjalankan observer (contoh)

```bash
docker compose --profile observer up -d observer1   # lihat deployments/env/observer1.env
curl -H 'X-Node-Key: dev-node-key' localhost:9010/internal/chain/verify
```

Observer hanya butuh `genesis.json`, `CHAIN_ID`, `NODE_ID`, dan penyimpanan blok. Ia menemukan validator lewat DNS seed (jalankan `dnsseed/` di host; compose mengarahkan node ke sana lewat `host.docker.internal`, lihat `deployments/env/common.env`).
