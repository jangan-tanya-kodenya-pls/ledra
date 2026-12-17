# Setup, Konfigurasi & Autentikasi

Panduan konfigurasi koneksi, format respons global, header standar, autentikasi JWT, masking data publik, dan katalog error kode untuk integrasi frontend.

---

## 1. Base URL & Port Layanan

Frontend **hanya** berinteraksi dengan service `api` (`:8080`). Service lain berjalan di jaringan internal Docker Compose (`docker-compose.yml`):

| Service | Host Port Default | Env Override Port | Akses Frontend | Fungsi |
|---|---|---|---|---|
| `api` | `http://localhost:8080` | `API_PORT` | **Ya (Utama)** | REST API Gateway (`/api/v1/*`, `/healthz`, `/readyz`) |
| `node1`–`node3` | `9001`–`9003` | `NODE1_PORT`–`NODE3_PORT` | Tidak | Validator node internal (`/internal/*`, `/p2p/*`) |
| `observer1` | `9010` | `OBSERVER1_PORT` | Tidak | Observer full node opsional (`--profile observer`) |
| `lembaga-x` | `9020` | `LEMBAGA_X_PORT` | Tidak | Node eksternal opsional (`--profile outsider`) |
| `worker` | `8081` (internal) | – | Tidak | Payment orchestrator (`GET /healthz` saja) |
| `mockbank` | `8090` | `MOCKBANK_PORT` | Tidak (hanya debug/E2E) | Simulator bank (`/v1/transfers`, `/v1/_debug/*`) |
| `postgres` | `5432` | `POSTGRES_PORT` | Tidak | PostgreSQL 17 (DB `api`, `node1`, `node2`, `node3`, `chain_test`) |

- **Base URL API:** `http://localhost:8080/api/v1`
- **Health probes:** `http://localhost:8080/healthz` dan `http://localhost:8080/readyz`

---

## 2. Environment Variables

### 2.1 Yang Dibutuhkan Frontend
Karena blockchain menggunakan model permissioned Go dengan delegated signing di `api-gateway`, frontend **tidak** membutuhkan RPC URL blockchain, contract address, ABI, atau wallet provider.

| Variable Frontend (Disarankan) | Nilai Default Dev | Keterangan |
|---|---|---|
| `VITE_API_BASE_URL` / `NEXT_PUBLIC_API_BASE_URL` | `""` (via proxy) atau `http://localhost:8080` | Gunakan string kosong (`""`) bila memakai dev/reverse proxy agar request ke `/api/v1/...` tetap same-origin |

### 2.2 Konfigurasi Backend `api` yang Memengaruhi Frontend
Sumber: `internal/config/config.go` (`APIConfig`) dan `deployments/env/api.env`.

| Env Backend | Default (`config.go`) | Nilai Dev (`api.env`) | Dampak ke Frontend |
|---|---|---|---|
| `HTTP_ADDR` | `:8080` | `:8080` | Port listen REST API |
| `JWT_TTL` | `8h` | `8h` | Masa berlaku JWT hasil `/api/v1/auth/login` |
| `MAX_UPLOAD_MB` | `10` | `10` | Batas maksimum ukuran file upload dokumen & foto laporan warga (MB) |
| `CITIZEN_RATE_PER_MIN` | `5` | `5` | Batas request `POST /api/v1/reports` per IP per menit (`429 ERR_RATE_LIMITED`) |
| `TX_WAIT_TIMEOUT_MS` | `10000` | `10000` | Timeout polling `?wait=true` (10 detik, interval poll internal 200 ms) |
| `PUBLIC_BASE_URL` | `http://localhost:8080` | `http://localhost:8080` | Prefix URL yang dikodekan ke dalam QR PNG: `<PUBLIC_BASE_URL>/api/v1/public/projects/<id>` |
| `SEED_USERS` | `""` | `admin:admin123:ADMIN,auditor:auditor123:AUDITOR` | Akun awal dev di tabel `users` |

---

## 3. CORS & Konfigurasi Proxy Frontend `[TODO/INCOMPLETE]`

`internal/http/server.go` (`NewEngine`) **belum memasang CORS middleware** (hanya `RequestIDMiddleware`, `AccessLogMiddleware`, dan `RecoveryMiddleware`). Request lintas-origin langsung dari browser (`http://localhost:3000` → `http://localhost:8080`) yang memicu preflight `OPTIONS` (misalnya header `Authorization`, `Content-Type: application/json`, atau `Idempotency-Key`) akan ditolak browser (404/CORS error).

**Solusi wajib di frontend (dev & production reverse proxy):** teruskan path `/api`, `/healthz`, dan `/readyz` ke `http://localhost:8080`.

Contoh Vite (`vite.config.ts`):
```ts
server: {
  proxy: {
    "/api": { target: "http://localhost:8080", changeOrigin: true },
    "/healthz": { target: "http://localhost:8080", changeOrigin: true },
    "/readyz": { target: "http://localhost:8080", changeOrigin: true }
  }
}
```

Contoh Next.js (`next.config.mjs`):
```js
async rewrites() {
  return [
    { source: "/api/:path*", destination: "http://localhost:8080/api/:path*" },
    { source: "/healthz", destination: "http://localhost:8080/healthz" },
    { source: "/readyz", destination: "http://localhost:8080/readyz" }
  ];
}
```

---

## 4. Header Standar

| Header | Arah | Wajib | Keterangan |
|---|---|---|---|
| `Authorization` | Request | Pada endpoint Protected; opsional pada `OptionalAuth` | Format persis `Bearer <token>` (case-insensitive pada kata `Bearer` per `extractBearerToken`) |
| `Content-Type` | Request | Ya untuk body JSON / Multipart | `application/json` untuk JSON; `multipart/form-data` (biarkan browser/fetch mengisi boundary otomatis) untuk upload dokumen, verifikasi dokumen, dan laporan warga |
| `Idempotency-Key` | Request | **Wajib** pada `POST /api/v1/projects/:id/disbursements` | String unik per pengajuan pencairan (disarankan UUID v4/v7). Reuse key yang sama untuk payload sama melakukan replay; payload berbeda menghasilkan `409 ERR_IDEMPOTENCY_CONFLICT` |
| `X-Request-ID` | Request & Response | Opsional | Jika dikirim klien (panjang `1..128` karakter setelah trim), server memakai nilai tersebut; jika kosong atau `> 128`, server membuat UUIDv7. Selalu dikembalikan di response header `X-Request-ID` |

---

## 5. Format Respons Global & Konvensi

### 5.1 Envelope JSON (`internal/http/envelope.go`)
Seluruh endpoint JSON menggunakan struktur `Envelope`:

Sukses:
```json
{
  "data": {
    "status": "ok"
  },
  "error": null
}
```

Error (`details` bersifat `omitempty` — tidak muncul jika `nil`):
```json
{
  "data": null,
  "error": {
    "code": "ERR_VALIDATION",
    "message": "Idempotency-Key header is required"
  }
}
```

### 5.2 Pengecualian Non-JSON
1. `GET /api/v1/projects/:id/qr.png` → `200 OK` dengan `Content-Type: image/png` (raw binary PNG 256x256 px). Jika error (`404`/`500`/`503`), tetap mengembalikan JSON envelope.
2. `GET /api/v1/documents/:sha256` → `200 OK` dengan `Content-Type` sesuai MIME tersimpan (`application/pdf`, `image/jpeg`, atau `image/png`) dan header `Content-Disposition: attachment; filename="<file_name>"`. Jika error (`400`/`401`/`403`/`404`/`500`), mengembalikan JSON envelope.

### 5.3 Semantik `?wait=true` pada Endpoint Transaksi
Endpoint pembuat transaksi (`POST /projects`, `/milestones/:mid/progress`, `/documents`, `/disbursements`, `/freeze`, `/unfreeze`, `/reports`) menerima query opsional `?wait=true` (case-insensitive).

| Kondisi | HTTP Status (umum) | HTTP Status (`POST /api/v1/reports`) | Field `status` pada `data` | Field Tambahan |
|---|---|---|---|---|
| Tanpa `?wait=true` atau timeout (`> TX_WAIT_TIMEOUT_MS`) | `202 Accepted` | `201 Created` | `"SUBMITTED"` | `tx_hash` (dan `payment_id` pada disbursement) |
| Committed & diterima smart contract | `200 OK` | `201 Created` | `"ACCEPTED"` (pada `/disbursements`: `"AUTHORIZED"` + `receipt_status: "ACCEPTED"`) | `tx_hash`, `block_height`, `reasons: []`, `event` (jika ada) |
| Committed & **ditolak** smart contract | `200 OK` | `201 Created` | `"REJECTED"` | `tx_hash`, `block_height`, `reasons: string[]` |

**Penting:** Penolakan smart contract **bukan** HTTP error (`error: null`). Transaksi tetap dicatat permanen on-chain dengan receipt `REJECTED`. Frontend wajib memeriksa `data.status === "REJECTED"` dan menampilkan `data.reasons`.

### 5.4 Konvensi Pagination & Tipe Data
- **Pagination Proyek & Explorer Blocks** (`/projects`, `/explorer/blocks`): query `?limit=20&offset=0` (`limit` default `20`, maks `100` — nilai `<= 0` fallback ke `20`, nilai `> 100` di-clamp ke `100`; `offset` default `0`). Respons: `{"items": [...], "total": <number>, "limit": <number>, "offset": <number>}`.
- **Pagination Citizen Reports** (`/projects/:id/reports`): query `?limit=20&offset=0`. Respons: `{"items": [...], "limit": <number>, "offset": <number>}` (**tidak ada field `total`**).
- **Nominal Uang:** `int64` Rupiah (contoh `1500000000`).
- **Timestamp:**
  - Data on-chain (`created_at_ms`, `updated_at_ms`, `timestamp_ms`, `registered_at_ms`, `filed_at_ms`, `at_ms`): Unix epoch **milidetik** (`int64`).
  - Data off-chain / JWT (`created_at` pada laporan warga, `expires_at` pada login): string **RFC3339** ISO-8601 UTC (contoh `"2026-12-17T04:41:37Z"`).

---

## 6. Autentikasi & Otorisasi

### 6.1 Mekanisme Login JWT (HS256)
- Endpoint: `POST /api/v1/auth/login` dengan `{ "username": "...", "password": "..." }`.
- Password diverifikasi terhadap hash `bcrypt` di tabel `users` (`migrations/api/0001_init.up.sql`).
- Token ditandatangani **HS256** dengan `JWT_SECRET` (minimal 32 karakter) dan claims: `username`, `role`, `sub` (`username`), `iat`, `exp`.
- `[TODO/INCOMPLETE]` Belum ada endpoint `register`, `refresh`, `logout`/revocation, atau `GET /auth/me`. Saat token mendekati `expires_at` atau server merespons `401`, frontend harus mengarahkan user login ulang dan membuang token dari client storage.

### 6.2 Akun Demo Bawaan (`SEED_USERS`, Dev Only)

| Username | Password | Role | Keterangan |
|---|---|---|---|
| `admin` | `admin123` | `ADMIN` | Operator instansi: buat proyek, upload dokumen, update progress, simulasi & ajukan pencairan |
| `auditor` | `auditor123` | `AUDITOR` | Pengawas: freeze/unfreeze proyek, unduh dokumen, lihat audit trail & rejections |
| *(tanpa login)* | – | `PUBLIC` | Publik / warga: lihat ringkasan proyek (masked), verifikasi dokumen, QR, kirim & baca laporan warga, explorer |

### 6.3 Matriks Akses Role & Masking `account_number`

| Kategori Endpoint | `PUBLIC` (Anonim) | `ADMIN` | `AUDITOR` | Perilaku `account_number` |
|---|---|---|---|---|
| `OptionalAuth` (`/projects`, `/projects/:id`, `/projects/:id/payments`, `/payments/:payment_id`, `/explorer/blocks`, `/explorer/blocks/:height`, `/explorer/tx/:hash`) | Boleh (`200`) | Boleh (`200`) | Boleh (`200`) | **Anonim / JWT invalid:** dimasking (`1234567000` → `******7000`, atau `****` jika panjang `<= 4`). **JWT valid (`ADMIN`/`AUDITOR`):** unmasked |
| Publik Murni (`/public/projects/:id`) | Boleh (`200`) | Boleh (`200`) | Boleh (`200`) | **Selalu dimasking** bahkan jika mengirim JWT |
| `ADMIN` Only (`POST /projects`, `.../progress`, `.../documents`, `.../disbursements`, `.../disbursements/simulate`) | `401` | Boleh | `403` | Unmasked |
| `AUDITOR` Only (`POST /projects/:id/freeze`, `.../unfreeze`) | `401` | `403` | Boleh | – |
| `ADMIN` atau `AUDITOR` (`GET /documents/:sha256`, `GET /audit/projects/:id/trail`, `GET /audit/rejections`) | `401` | Boleh | Boleh | Unmasked |
| Publik lainnya (`/healthz`, `/readyz`, `/auth/login`, `/projects/:id/documents`, `/documents/verify`, `/projects/:id/qr.png`, `/reports`, `/projects/:id/reports`, `/explorer/verify`, `/explorer/nodes`, `/explorer/validators`) | Boleh | Boleh | Boleh | Tidak memuat `account_number` |

- **Catatan Masking pada `OptionalAuth`:** Jika header `Authorization` dikirim dengan token yang **expired atau tidak valid**, middleware `OptionalAuth` mengabaikan token dan tetap memproses request sebagai `PUBLIC` (termasuk memasking `account_number`).
- **Perlindungan PII Warga:** Field `contact` pada `POST /api/v1/reports` disimpan hanya di database PostgreSQL `api` (`citizen_reports.contact`), tidak pernah ditulis ke blockchain, tidak dicetak ke log, dan tidak pernah dikembalikan oleh endpoint API mana pun.

---

## 7. Katalog Lengkap Kode Error API

Sumber: `internal/http/envelope.go` (`StatusFromCode`).

| HTTP Status | `error.code` | Penyebab Umum |
|---|---|---|
| `400 Bad Request` | `ERR_VALIDATION` | Field wajib kosong/kurang, JSON malformed, format parameter invalid (`height`, `sha256`), `Idempotency-Key` kosong, `doc_type`/`category` invalid |
| `400 Bad Request` | `ERR_INVALID_PAYLOAD` | Payload transaksi tidak valid menurut validasi stateless node |
| `400 Bad Request` | `ERR_CHAIN_ID_MISMATCH` | `chain_id` transaksi tidak cocok dengan genesis node |
| `400 Bad Request` | `ERR_UNKNOWN_SIGNER` | Signer transaksi tidak terdaftar di genesis / known validators |
| `400 Bad Request` | `ERR_SIGNER_NOT_ALLOWED` | Signer tidak diizinkan menandatangani tipe transaksi tersebut |
| `400 Bad Request` | `ERR_HASH_MISMATCH` | `tx.hash` tidak sesuai dengan hasil hash field transaksi |
| `400 Bad Request` | `ERR_BAD_SIGNATURE` | Tanda tangan Ed25519 transaksi gagal diverifikasi |
| `400 Bad Request` | `ERR_NON_CANONICAL_PAYLOAD` | Payload JSON transaksi tidak canonical |
| `400 Bad Request` | `ERR_TX_EXPIRED` | Timestamp transaksi lebih tua dari 10 menit terhadap jam node |
| `400 Bad Request` | `ERR_TX_FUTURE` | Timestamp transaksi lebih dari 30 detik di masa depan |
| `401 Unauthorized` | `ERR_UNAUTHORIZED` | Kredensial login salah, header `Authorization: Bearer` kosong/invalid/expired, atau `X-Node-Key` salah |
| `403 Forbidden` | `ERR_FORBIDDEN` | JWT valid tetapi `role` tidak diizinkan untuk endpoint ini (mis. `AUDITOR` memanggil endpoint `ADMIN`) |
| `404 Not Found` | `ERR_NOT_FOUND` | Resource (`project`, `payment`, `document`, `block`, `tx`, `node`) tidak ditemukan |
| `409 Conflict` | `ERR_IDEMPOTENCY_CONFLICT` | Header `Idempotency-Key` dipakai ulang dengan body request yang berbeda |
| `409 Conflict` | `ERR_DUPLICATE_TX` | Hash transaksi sudah ada di chain atau mempool |
| `409 Conflict` | `ERR_DUPLICATE_NONCE` | Kombinasi `(signer, nonce)` sudah pernah dipakai |
| `409 Conflict` | `ERR_CONFLICT` | Konflik konsensus internal node |
| `413 Payload Too Large` | `ERR_FILE_TOO_LARGE` | File upload dokumen atau foto laporan melebihi `MAX_UPLOAD_MB` (default 10 MB) |
| `415 Unsupported Media Type` | `ERR_UNSUPPORTED_MEDIA` | MIME sniffing (`http.DetectContentType`) tidak cocok: dokumen hanya `application/pdf`, `image/jpeg`, `image/png`; foto laporan hanya `image/jpeg`, `image/png` |
| `429 Too Many Requests` | `ERR_RATE_LIMITED` | IP klien melebihi batas `CITIZEN_RATE_PER_MIN` (default 5 req/menit) pada `POST /api/v1/reports` |
| `500 Internal Server Error` | `ERR_INTERNAL` | Gagal DB off-chain, gagal baca/tulis file di `UPLOAD_DIR`, gagal generate QR, atau panic recovery |
| `503 Service Unavailable` | `ERR_NODE_UNAVAILABLE` | DB API down (`/readyz`), semua node tidak terjangkau, atau node belum selesai sinkron awal |
| `503 Service Unavailable` | `ERR_LEADER_UNAVAILABLE` | Tidak ada satu pun node yang menerima submit transaksi |
| `503 Service Unavailable` | `ERR_MEMPOOL_FULL` | Mempool node penuh (kapasitas default 10.000 transaksi) |

Untuk daftar kode penolakan **smart contract** (`status: "REJECTED"`, HTTP `200`/`201`) dan **governance** (`GOV_*`), lihat [blockchain.md](blockchain.md#3-aturan-validasi-smart-contract--governance).
