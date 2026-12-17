# Golang Blockchain — Pencatatan & Pencairan Anggaran Pemerintah

Prototype **permissioned blockchain** berbasis Go (`1.27`) untuk mencatat, memvalidasi, dan mengaudit pencairan anggaran pemerintah secara transparan. Setiap pengajuan pencairan divalidasi secara deterministik oleh **smart contract** sebelum diotorisasi (`PAYMENT_AUTHORIZED`) dan dikirim ke **bank adapter** oleh payment orchestrator. Penolakan smart contract tetap tercatat on-chain sebagai audit trail yang tidak dapat diubah.

## Fitur Utama

- **Validator Terbuka (PoA dinamis):** awalnya 3 validator dari genesis. Lembaga lain dapat langsung bergabung menjadi validator lewat transaksi on-chain (`VALIDATOR_JOIN_REQUESTED`), dan validator dapat dikeluarkan lewat voting mayoritas (`REMOVE`). Leader bergiliran (round-robin) sehingga matinya satu node tidak menghentikan chain. Vote mayoritas, SHA-256, Ed25519, sinkronisasi otomatis, dan deteksi fork.
- **Jaringan Multi-Lembaga ala Bitcoin:** validator dikelola lembaga berbeda (terdaftar di genesis), siapa pun bisa menjalankan **observer full node** yang memverifikasi seluruh chain. Peer discovery hanya lewat DNS seed `dnsseed.ledra.web.id` (service `dnsseed/`, tanpa daftar peer manual atau gossip). Lihat [docs/architecture.md](docs/architecture.md#jaringan-node-multi-lembaga--peer-discovery).
- **Ledger Append-Only:** raw block disimpan sebagai `BYTEA` di PostgreSQL 17 dengan trigger `BEFORE UPDATE OR DELETE` dan `BEFORE TRUNCATE` yang menolak mutasi data.
- **Smart Contract Deterministik (Go Native):** 14 aturan validasi pencairan (`R00–R13`) meliputi cek pagu, batas termin, urutan termin, progress fisik, kelengkapan dokumen, kesesuaian rekening kontraktor, anti-duplikasi invoice & termin, serta status freeze proyek.
- **Payment Orchestration Idempotent:** worker stateless membaca state committed, mengirim transfer dengan `Idempotency-Key = payment_id`, menangani retry eksponensial (5xx/timeout tidak pernah dianggap `FAILED`), dan rekonsiliasi status `PENDING`/`UNKNOWN` via inquiry bank.
- **REST API Lengkap (29 Endpoint):** autentikasi JWT HS256 (`ADMIN`, `AUDITOR`), upload & verifikasi SHA-256 dokumen, idempotency API, laporan warga dengan rate-limit per IP, QR code proyek, masking nomor rekening publik, serta Explorer & Audit Trail.

---

## Quickstart (≤ 3 Perintah)

Prasyarat: **Docker & Docker Compose**, `curl`, `jq` (untuk `make demo`), dan **Go 1.27+** (bila ingin menjalankan test dari host).

```bash
# 1. Jalankan seluruh 7 service (postgres, node1..3, mockbank, api, worker)
docker compose up -d --build

# 2. Tunggu seluruh service sehat dan jalankan skenario demo untuk juri
make demo
```

Untuk menjalankan seluruh **17 skenario Acceptance E2E (A–Q)** dari state bersih:

```bash
make reset && make e2e
```

> **Catatan konflik port lokal:** bila port host default (`5432` atau `9001`) sudah dipakai aplikasi lain di mesin pengembangan, override lewat environment variable tanpa mengubah konfigurasi internal container:
> ```bash
> POSTGRES_PORT=5433 NODE1_PORT=19001 NODE2_PORT=19002 NODE3_PORT=19003 docker compose up -d --build
> ```

---

## Akun Demo & Perilaku Mock Bank (DEV ONLY)

Key kriptografi pengembangan di `deployments/genesis.json` dan `deployments/env/*.env` dibuat secara deterministik lewat `make keygen` (**khusus pengembangan**, jangan dipakai di produksi).

| Username | Password | Role | Akses Utama |
|---|---|---|---|
| `admin` | `admin123` | `ADMIN` | Buat proyek, update progress, upload dokumen, ajukan & simulasi pencairan |
| `auditor` | `auditor123` | `AUDITOR` | Freeze/unfreeze proyek, unduh dokumen, lihat audit trail & payload penuh |
| _(tanpa login)_ | – | Publik | Daftar/detail proyek (rekening dimasking), verifikasi dokumen, QR, laporan warga, explorer |

Perilaku **Mock Bank** (`:8090`) ditentukan dari 3 digit terakhir `account_number`:

| Suffix Rekening | Perilaku Mock Bank | Transisi Status On-Chain |
|---|---|---|
| `...111` | `FAILED` (`REKENING_TIDAK_VALID`) | `AUTHORIZED` → `FAILED` (`Committed` kembali 0, boleh ajukan ulang) |
| `...222` | `PENDING`, lalu `PAID` setelah `PENDING_DELAY_MS` (5 dtk) | `AUTHORIZED` → `PENDING` → `PAID` |
| `...333` | Dicatat `PAID`, tetapi POST tertunda > timeout worker; GET cepat | `AUTHORIZED` → `UNKNOWN` → `PAID` (via inquiry, tepat 1 transfer) |
| `...444` | 2 POST pertama HTTP 503, POST ke-3 `PAID` | Retry otomatis → `PAID` (`attempts = 3`) |
| Lainnya | Langsung `PAID` | `AUTHORIZED` → `PAID` |

---

## Arsitektur & Alur Pencairan

```text
Admin / Auditor / Warga
          │
          ▼
   api (:8080)  ───────▶  postgres (:5432) [DB: api, node1, node2, node3, chain_test]
          │  /internal/* (X-Node-Key)
   ┌──────┼──────┐
   ▼      ▼      ▼
node1   node2   node3   (+ validator baru yang disetujui; leader bergiliran, kuorum mayoritas)
   ▲
   │ state committed & tx PAYMENT_STATUS_RECORDED
worker (:8081) ───────▶ mockbank (:8090)
```

Alur pencairan end-to-end:
1. Admin membuat proyek (`PROJECT_CREATED`), mengunggah dokumen persyaratan (`DOCUMENT_REGISTERED`), dan memperbarui progress fisik (`MILESTONE_PROGRESS_UPDATED`).
2. Admin mengajukan pencairan (`POST /api/v1/projects/{id}/disbursements` dengan header `Idempotency-Key`).
3. Validator mengeksekusi smart contract (`R00–R13`) secara identik:
   - Jika melanggar aturan: transaksi tetap masuk block dengan receipt `REJECTED` + daftar kode pelanggaran (tidak ada panggilan bank).
   - Jika valid: receipt `ACCEPTED` dengan event `PAYMENT_AUTHORIZED`, `Committed += amount`, status payment `AUTHORIZED`.
4. Setelah block mencapai kuorum (mayoritas validator aktif) dan tersimpan di PostgreSQL, `worker` membaca payment `AUTHORIZED`, mengecek proyek tidak frozen, lalu memanggil `BankAdapter.Transfer` dengan `Idempotency-Key = payment_id`.
5. Hasil bank dicatat kembali ke blockchain sebagai transaksi `PAYMENT_STATUS_RECORDED` (`PENDING` / `UNKNOWN` / `PAID` / `FAILED`).

---

## Demo Deteksi Tamper

Trigger PostgreSQL secara default menolak perubahan tabel `blocks`. Untuk mendemonstrasikan bagaimana verifikasi kriptografi mendeteksi modifikasi paksa (misal oleh DBA/attacker yang mematikan trigger):

```bash
# Ubah 1 nilai pada raw block height 1 di database node2
./scripts/tamper.sh node2 1

# Verifikasi node2 -> valid=false, first_invalid_height=1
curl -s "http://localhost:8080/api/v1/explorer/verify?node=node2" | jq

# node1 tetap valid=true
curl -s "http://localhost:8080/api/v1/explorer/verify?node=node1" | jq
```

---

## Perintah Makefile

| Perintah | Deskripsi |
|---|---|
| `make fmt vet test` | Format kode, `go vet`, dan jalankan seluruh unit test dengan `-race` |
| `make test-integration` | Jalankan integration test PostgreSQL (`//go:build integration`, DB `chain_test`) |
| `make cover` | Hitung coverage unit test ke `coverage.out` |
| `make build` | Kompilasi seluruh binary (`api`, `node`, `worker`, `mockbank`, `keygen`, `migrate`) ke `bin/` |
| `make keygen` | Regenerasi key deterministik dev (`deployments/genesis.json` & `deployments/env/*.env`) |
| `make up` / `make down` | Jalankan / hentikan Docker Compose |
| `make reset` | Hentikan stack dan hapus seluruh volume (`docker compose down -v`) |
| `make e2e` | Bangun stack, tunggu healthy, dan jalankan 17 skenario acceptance (`//go:build e2e`) |
| `make demo` | Jalankan skrip demo berurutan untuk presentasi juri |
| `make lint` | Jalankan `golangci-lint` (dilewati dengan peringatan bila belum terpasang) |

---

## Dokumentasi Lanjutan

- [Arsitektur & Diagram Sequence](docs/architecture.md)
- [Referensi REST API & Contoh cURL](docs/api.md)
- [Panduan Bergabung sebagai Node Baru](docs/join-network.md)
- [Model Keamanan & Batas Kepercayaan](docs/security.md)

---

## Known Limitations

- **Ketersediaan:** leader bergiliran, jadi validator mana pun boleh mati selama mayoritas validator aktif masih online. Menambah validator yang sering offline justru menurunkan ketersediaan, karena kuorum ikut naik.
- **Crash-Fault Tolerant (CFT):** protokol PoA sederhana ini dirancang tahan crash, bukan Byzantine-Fault Tolerant (PBFT berada di luar scope MVP).
- **Batas kepercayaan penandatanganan:** `api-gateway` menandatangani transaksi atas nama user yang lolos autentikasi JWT; identitas user dicatat di field `actor`, namun tanda tangan per-user berada di daftar Stretch.
- **Mock bank:** integrasi bank menggunakan simulator lokal; integrasi bank nyata (mis. SNAP BI) dapat dipasang di belakang interface `payment.BankAdapter`.
- **World state in-memory:** state domain dibangun ulang lewat replay block saat startup (`O(n)` terhadap jumlah block).
- **Fork & recovery node korup:** fork dideteksi dan menghentikan sync dari peer terkait tanpa auto-resolve; node dengan DB ter-tamper akan menolak startup (pemulihan otomatis dari peer masuk Stretch).
- **Verifikasi publik vs auditor:** response publik memasking `account_number` menjadi `******7000`, sehingga verifikasi hash publik dilakukan lewat `GET /api/v1/explorer/verify`, sedangkan auditor terautentikasi memperoleh payload utuh.
