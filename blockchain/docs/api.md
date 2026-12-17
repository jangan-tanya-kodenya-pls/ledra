# Referensi REST API Lengkap

Referensi seluruh **29 endpoint** REST API Gateway (`http://localhost:8080`) berdasarkan source code aktual di `internal/app/api.go`, `internal/auth/auth.go`, `internal/http/server.go`, dan `internal/{project,document,disbursement,report,explorer}/handler.go`.

> Baca [setup-and-auth.md](setup-and-auth.md) untuk konfigurasi proxy CORS, header standar, format envelope global, dan mekanisme masking publik, serta [types.ts](types.ts) untuk definisi TypeScript.

---

## Daftar Modul
1. [Health & Readiness](#1-health--readiness)
2. [Autentikasi](#2-autentikasi)
3. [Proyek & Milestone](#3-proyek--milestone)
4. [Dokumen](#4-dokumen)
5. [Pencairan & Pembayaran](#5-pencairan--pembayaran)
6. [Laporan Warga](#6-laporan-warga)
7. [Blockchain Explorer](#7-blockchain-explorer)
8. [Audit](#8-audit)
9. [Lampiran: API Internal Node & Mock Bank](#9-lampiran-api-internal-node--mock-bank-bukan-untuk-frontend)

---

## 1. Health & Readiness

### 1.1 `GET /healthz`
- **Auth / Role:** Public
- **Deskripsi:** Liveness probe server HTTP API.
- **Parameters:** Tidak ada.

**Response Sukses (`200 OK`):**
```json
{
  "data": {
    "status": "ok"
  },
  "error": null
}
```

**Kemungkinan Error:** Tidak ada (selama proses HTTP hidup; panic ditangani `RecoveryMiddleware` menjadi `500 ERR_INTERNAL`).

---

### 1.2 `GET /readyz`
- **Auth / Role:** Public
- **Deskripsi:** Readiness probe; memverifikasi koneksi PostgreSQL `api` dan minimal 1 node blockchain menjawab `GET /healthz` dalam 3 detik.
- **Parameters:** Tidak ada.

**Response Sukses (`200 OK`):**
```json
{
  "data": {
    "status": "ready"
  },
  "error": null
}
```

**Kemungkinan Error:**
| HTTP | `error.code` | Kondisi |
|---|---|---|
| `503` | `ERR_NODE_UNAVAILABLE` | `database unavailable` atau `no blockchain node reachable` |

```json
{
  "data": null,
  "error": {
    "code": "ERR_NODE_UNAVAILABLE",
    "message": "no blockchain node reachable"
  }
}
```

---

## 2. Autentikasi

### 2.1 `POST /api/v1/auth/login`
- **Auth / Role:** Public
- **Deskripsi:** Memverifikasi username & password terhadap tabel `users` (`bcrypt`) dan mengembalikan JWT HS256.

**Parameters (Request Body JSON):**
| Nama | Tipe | Wajib | Keterangan |
|---|---|---|---|
| `username` | `string` | Ya | Username (di-trim backend; contoh dev: `admin`, `auditor`) |
| `password` | `string` | Ya | Password plain-text |

**Contoh Request:**
```json
{
  "username": "admin",
  "password": "admin123"
}
```

**Response Sukses (`200 OK`):**
```json
{
  "data": {
    "token": "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJ1c2VybmFtZSI6ImFkbWluIiwicm9sZSI6IkFETUlOIn0.signature",
    "role": "ADMIN",
    "expires_at": "2026-12-17T12:41:37Z"
  },
  "error": null
}
```

**Kemungkinan Error:**
| HTTP | `error.code` | Kondisi |
|---|---|---|
| `400` | `ERR_VALIDATION` | Body bukan JSON valid |
| `401` | `ERR_UNAUTHORIZED` | `username`/`password` kosong, user tidak ditemukan, atau password salah |
| `500` | `ERR_INTERNAL` | Gagal query DB atau sign JWT |

```json
{
  "data": null,
  "error": {
    "code": "ERR_UNAUTHORIZED",
    "message": "invalid credentials"
  }
}
```

---

## 3. Proyek & Milestone

### 3.1 `POST /api/v1/projects`
- **Auth / Role:** Protected (`ADMIN`)
- **Deskripsi:** Membuat proyek baru beserta daftar milestone (`PROJECT_CREATED`). Backend men-generate UUIDv7 untuk `project_id` dan mengisi default `required_doc_types` jika kosong pada suatu milestone: `["INVOICE","PROGRESS_REPORT","PROGRESS_PHOTO"]`, atau ditambah `"BAST"` untuk milestone terakhir pada array input.

**Parameters:**
| Nama | Lokasi | Tipe | Wajib | Keterangan |
|---|---|---|---|---|
| `wait` | Query | `boolean` | Tidak | `true` = tunggu commit hingga `TX_WAIT_TIMEOUT_MS` |
| `code` | Body | `string` | Ya | Kode proyek, tidak boleh kosong/spasi |
| `name` | Body | `string` | Ya | Nama proyek, tidak boleh kosong/spasi |
| `agency` | Body | `string` | Ya | Nama dinas/instansi, tidak boleh kosong/spasi |
| `location` | Body | `string` | Ya | Lokasi proyek, tidak boleh kosong/spasi |
| `fiscal_year` | Body | `number` | Ya | Tahun anggaran (`> 0`) |
| `budget_ceiling` | Body | `number` | Ya | Pagu anggaran (`int64 > 0`, Rupiah) |
| `contractor` | Body | `Contractor` | Ya | `{name, bank_code, account_number, account_name}` (semua non-kosong) |
| `milestones` | Body | `MilestoneInput[]` | Ya | Minimal 1 milestone; `seq` wajib `1..N`, `amount > 0`, `required_progress` `0..100` non-decreasing |

**Field `MilestoneInput`:**
| Nama | Tipe | Wajib | Keterangan |
|---|---|---|---|
| `milestone_id` | `string` | Ya | ID milestone unik dalam proyek (mis. `"M1"`) |
| `seq` | `number` | Ya | Urutan termin `1..N` tanpa lompatan |
| `name` | `string` | Ya | Nama termin |
| `amount` | `number` | Ya | Nominal termin (`int64 > 0`) |
| `required_progress` | `number` | Ya | Target progress fisik (`0..100`, `>=` termin sebelumnya) |
| `required_doc_types` | `string[]` | Tidak | Enum `DocType`; jika kosong/dihilangkan diisi otomatis oleh API |

**Contoh Request:**
```json
{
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
    {
      "milestone_id": "M1",
      "seq": 1,
      "name": "Pondasi",
      "amount": 450000000,
      "required_progress": 30
    },
    {
      "milestone_id": "M2",
      "seq": 2,
      "name": "Struktur",
      "amount": 600000000,
      "required_progress": 70
    },
    {
      "milestone_id": "M3",
      "seq": 3,
      "name": "Finishing & serah terima",
      "amount": 450000000,
      "required_progress": 100
    }
  ]
}
```

**Response Sukses (`200 OK` dengan `?wait=true`, diterima):**
```json
{
  "data": {
    "project_id": "019b0000-1111-7000-8000-000000000001",
    "tx_hash": "a3f1e2d4c5b6a7f8e9d0c1b2a3f4e5d6c7b8a9f0e1d2c3b4a5f6e7d8c9b0a1b2",
    "status": "ACCEPTED",
    "block_height": 1,
    "reasons": []
  },
  "error": null
}
```

**Response Sukses (`200 OK` dengan `?wait=true`, ditolak smart contract):**
```json
{
  "data": {
    "project_id": "019b0000-1111-7000-8000-000000000001",
    "tx_hash": "b4f1e2d4c5b6a7f8e9d0c1b2a3f4e5d6c7b8a9f0e1d2c3b4a5f6e7d8c9b0a1b2",
    "status": "REJECTED",
    "block_height": 2,
    "reasons": [
      "ERR_MILESTONES_EXCEED_BUDGET"
    ]
  },
  "error": null
}
```

**Response Sukses (`202 Accepted`, tanpa `?wait=true` atau timeout):**
```json
{
  "data": {
    "project_id": "019b0000-1111-7000-8000-000000000001",
    "tx_hash": "a3f1e2d4c5b6a7f8e9d0c1b2a3f4e5d6c7b8a9f0e1d2c3b4a5f6e7d8c9b0a1b2",
    "status": "SUBMITTED"
  },
  "error": null
}
```

**Kemungkinan Error:**
| HTTP | `error.code` | Kondisi |
|---|---|---|
| `400` | `ERR_VALIDATION` | JSON invalid atau field wajib (`code`, `name`, `agency`, `location`, `fiscal_year`, `budget_ceiling`, `milestones`) kosong/invalid |
| `400` | `ERR_CHAIN_ID_MISMATCH`, `ERR_UNKNOWN_SIGNER`, `ERR_SIGNER_NOT_ALLOWED`, `ERR_HASH_MISMATCH`, `ERR_BAD_SIGNATURE`, `ERR_NON_CANONICAL_PAYLOAD`, `ERR_TX_EXPIRED`, `ERR_TX_FUTURE`, `ERR_INVALID_PAYLOAD` | Gagal validasi stateless di node |
| `401` | `ERR_UNAUTHORIZED` | Token tidak ada / invalid / expired |
| `403` | `ERR_FORBIDDEN` | Role bukan `ADMIN` (mis. `AUDITOR`) |
| `409` | `ERR_DUPLICATE_TX`, `ERR_DUPLICATE_NONCE` | Duplikasi hash/nonce di chain atau mempool |
| `503` | `ERR_LEADER_UNAVAILABLE`, `ERR_MEMPOOL_FULL` | Tidak ada node penerima tx atau mempool penuh |

```json
{
  "data": null,
  "error": {
    "code": "ERR_FORBIDDEN",
    "message": "insufficient role permissions"
  }
}
```

---

### 3.2 `GET /api/v1/projects`
- **Auth / Role:** Public (`OptionalAuth` — `contractor.account_number` dimasking jika tanpa JWT valid)
- **Deskripsi:** Mengambil daftar proyek dari state committed node, diurutkan terbaru (`created_at_ms` descending).

**Parameters (Query):**
| Nama | Tipe | Wajib | Keterangan |
|---|---|---|---|
| `limit` | `number` | Tidak | Default `20`, maks `100` |
| `offset` | `number` | Tidak | Default `0` |

**Response Sukses (`200 OK`, unauthenticated / masked):**
```json
{
  "data": {
    "items": [
      {
        "project_id": "019b0000-1111-7000-8000-000000000001",
        "code": "PRJ-001",
        "name": "Pembangunan Jembatan Desa Sukamaju",
        "agency": "Dinas PUPR Kabupaten Contoh",
        "location": "Desa Sukamaju",
        "fiscal_year": 2026,
        "budget_ceiling": 1500000000,
        "committed": 450000000,
        "paid": 0,
        "remaining": 1050000000,
        "contractor": {
          "name": "CV Maju Jaya",
          "bank_code": "002",
          "account_number": "******7000",
          "account_name": "CV MAJU JAYA"
        },
        "milestones": [
          {
            "milestone_id": "M1",
            "seq": 1,
            "name": "Pondasi",
            "amount": 450000000,
            "required_progress": 30,
            "required_doc_types": [
              "INVOICE",
              "PROGRESS_REPORT",
              "PROGRESS_PHOTO"
            ],
            "progress": 30,
            "active_payment_id": "c1d2e3f4a5b6c7d8e9f0a1b2c3d4e5f6a7b8c9d0e1f2a3b4c5d6e7f8a9b0c1d2"
          }
        ],
        "frozen": false,
        "freeze_reason": "",
        "report_count": {
          "QUALITY": 1
        },
        "created_at_ms": 1795540700000
      }
    ],
    "total": 1,
    "limit": 20,
    "offset": 0
  },
  "error": null
}
```

**Kemungkinan Error:**
| HTTP | `error.code` | Kondisi |
|---|---|---|
| `503` | `ERR_NODE_UNAVAILABLE` | Semua node blockchain tidak dapat dijangkau |

---

### 3.3 `GET /api/v1/projects/:id`
- **Auth / Role:** Public (`OptionalAuth` — `contractor.account_number` dimasking jika tanpa JWT valid)
- **Deskripsi:** Mengambil detail satu proyek beserta pagu, `committed`, `paid`, `remaining` (`budget_ceiling - committed`), `milestones`, dan `report_count`.

**Parameters (Path):**
| Nama | Tipe | Wajib | Keterangan |
|---|---|---|---|
| `id` | `string` | Ya | `project_id` (UUIDv7) |

**Response Sukses (`200 OK`, authenticated / unmasked):**
```json
{
  "data": {
    "project_id": "019b0000-1111-7000-8000-000000000001",
    "code": "PRJ-001",
    "name": "Pembangunan Jembatan Desa Sukamaju",
    "agency": "Dinas PUPR Kabupaten Contoh",
    "location": "Desa Sukamaju",
    "fiscal_year": 2026,
    "budget_ceiling": 1500000000,
    "committed": 0,
    "paid": 0,
    "remaining": 1500000000,
    "contractor": {
      "name": "CV Maju Jaya",
      "bank_code": "002",
      "account_number": "1234567000",
      "account_name": "CV MAJU JAYA"
    },
    "milestones": [
      {
        "milestone_id": "M1",
        "seq": 1,
        "name": "Pondasi",
        "amount": 450000000,
        "required_progress": 30,
        "required_doc_types": [
          "INVOICE",
          "PROGRESS_REPORT",
          "PROGRESS_PHOTO"
        ],
        "progress": 0,
        "active_payment_id": ""
      }
    ],
    "frozen": false,
    "freeze_reason": "",
    "report_count": {},
    "created_at_ms": 1795540700000
  },
  "error": null
}
```

**Kemungkinan Error:**
| HTTP | `error.code` | Kondisi |
|---|---|---|
| `404` | `ERR_NOT_FOUND` | Proyek tidak ditemukan |
| `503` | `ERR_NODE_UNAVAILABLE` | Semua node tidak terjangkau |

```json
{
  "data": null,
  "error": {
    "code": "ERR_NOT_FOUND",
    "message": "project not found"
  }
}
```

---

### 3.4 `POST /api/v1/projects/:id/milestones/:mid/progress`
- **Auth / Role:** Protected (`ADMIN`)
- **Deskripsi:** Memperbarui progress fisik milestone (`MILESTONE_PROGRESS_UPDATED`). Progress harus berada di `0..100`, tidak boleh mundur dari nilai sebelumnya (`ERR_PROGRESS_REGRESSION`), dan proyek tidak boleh frozen (`ERR_PROJECT_FROZEN`).

**Parameters:**
| Nama | Lokasi | Tipe | Wajib | Keterangan |
|---|---|---|---|---|
| `id` | Path | `string` | Ya | `project_id` |
| `mid` | Path | `string` | Ya | `milestone_id` (mis. `M1`) |
| `wait` | Query | `boolean` | Tidak | `true` = tunggu commit |
| `progress` | Body | `number` | Ya | Persentase progress (`0..100`) |
| `note` | Body | `string` | Tidak | Catatan progress |
| `evidence_hashes` | Body | `string[]` | Tidak | Array SHA-256 bukti (default `[]`) |

**Contoh Request:**
```json
{
  "progress": 30,
  "note": "Pondasi selesai 30%",
  "evidence_hashes": []
}
```

**Response Sukses (`200 OK` dengan `?wait=true`):**
```json
{
  "data": {
    "project_id": "019b0000-1111-7000-8000-000000000001",
    "milestone_id": "M1",
    "tx_hash": "d1e2f3a4b5c6d7e8f9a0b1c2d3e4f5a6b7c8d9e0f1a2b3c4d5e6f7a8b9c0d1e2",
    "status": "ACCEPTED",
    "block_height": 5,
    "reasons": []
  },
  "error": null
}
```

**Response Sukses (`202 Accepted`, tanpa `?wait=true` atau timeout):**
```json
{
  "data": {
    "project_id": "019b0000-1111-7000-8000-000000000001",
    "milestone_id": "M1",
    "tx_hash": "d1e2f3a4b5c6d7e8f9a0b1c2d3e4f5a6b7c8d9e0f1a2b3c4d5e6f7a8b9c0d1e2",
    "status": "SUBMITTED"
  },
  "error": null
}
```

**Kemungkinan Error:**
| HTTP | `error.code` | Kondisi |
|---|---|---|
| `400` | `ERR_VALIDATION` | JSON invalid |
| `400` | Stateless validation codes (`ERR_INVALID_PAYLOAD`, dll.) | Validasi tx node gagal |
| `401` | `ERR_UNAUTHORIZED` | Token kosong / invalid / expired |
| `403` | `ERR_FORBIDDEN` | Role bukan `ADMIN` |
| `409` | `ERR_DUPLICATE_TX`, `ERR_DUPLICATE_NONCE` | Duplikasi tx/nonce |
| `503` | `ERR_LEADER_UNAVAILABLE`, `ERR_MEMPOOL_FULL` | Node/mempool gagal menerima tx |

*(Penolakan bisnis seperti `ERR_PROJECT_NOT_FOUND`, `ERR_PROJECT_FROZEN`, `ERR_MILESTONE_NOT_FOUND`, `ERR_INVALID_PROGRESS`, `ERR_PROGRESS_REGRESSION` dikembalikan sebagai `200 OK` dengan `status: "REJECTED"` dan daftar `reasons`.)*

---

### 3.5 `POST /api/v1/projects/:id/freeze`
- **Auth / Role:** Protected (`AUDITOR`)
- **Deskripsi:** Membekukan proyek (`PROJECT_FROZEN`). Saat frozen, pengajuan pencairan dan update progress ditolak smart contract, dan payment `AUTHORIZED` ditahan oleh worker.

**Parameters:**
| Nama | Lokasi | Tipe | Wajib | Keterangan |
|---|---|---|---|---|
| `id` | Path | `string` | Ya | `project_id` |
| `wait` | Query | `boolean` | Tidak | `true` = tunggu commit |
| `reason` | Body | `string` | Ya | Alasan pembekuan (non-kosong setelah trim) |

**Contoh Request:**
```json
{
  "reason": "Investigasi audit lapangan"
}
```

**Response Sukses (`200 OK` dengan `?wait=true`):**
```json
{
  "data": {
    "project_id": "019b0000-1111-7000-8000-000000000001",
    "tx_hash": "e2f3a4b5c6d7e8f9a0b1c2d3e4f5a6b7c8d9e0f1a2b3c4d5e6f7a8b9c0d1e2f3",
    "status": "ACCEPTED",
    "block_height": 9,
    "reasons": []
  },
  "error": null
}
```

**Kemungkinan Error:**
| HTTP | `error.code` | Kondisi |
|---|---|---|
| `400` | `ERR_VALIDATION` | `reason` kosong atau JSON invalid |
| `401` | `ERR_UNAUTHORIZED` | Token kosong / invalid / expired |
| `403` | `ERR_FORBIDDEN` | Role bukan `AUDITOR` (mis. `ADMIN`) |
| `409` | `ERR_DUPLICATE_TX`, `ERR_DUPLICATE_NONCE` | Duplikasi tx/nonce |
| `503` | `ERR_LEADER_UNAVAILABLE`, `ERR_MEMPOOL_FULL` | Node/mempool gagal menerima tx |

*(Jika proyek sudah frozen atau tidak ditemukan, smart contract membalas `200 OK` `status: "REJECTED"` dengan `ERR_ALREADY_FROZEN` / `ERR_PROJECT_NOT_FOUND`.)*

---

### 3.6 `POST /api/v1/projects/:id/unfreeze`
- **Auth / Role:** Protected (`AUDITOR`)
- **Deskripsi:** Membuka pembekuan proyek (`PROJECT_UNFROZEN`).

**Parameters:**
| Nama | Lokasi | Tipe | Wajib | Keterangan |
|---|---|---|---|---|
| `id` | Path | `string` | Ya | `project_id` |
| `wait` | Query | `boolean` | Tidak | `true` = tunggu commit |
| `reason` | Body | `string` | Ya | Alasan pembukaan freeze (non-kosong setelah trim) |

**Contoh Request:**
```json
{
  "reason": "Klarifikasi dokumen lapangan selesai"
}
```

**Response Sukses (`200 OK` dengan `?wait=true`, atau `202 Accepted` jika `SUBMITTED`):** sama persis dengan `/freeze`. Penolakan bisnis: `ERR_NOT_FROZEN` / `ERR_PROJECT_NOT_FOUND`.

**Kemungkinan Error:** Sama dengan [`POST /api/v1/projects/:id/freeze`](#35-post-apiv1projectsidfreeze).

---

### 3.7 `GET /api/v1/projects/:id/qr.png`
- **Auth / Role:** Public
- **Deskripsi:** Menghasilkan gambar QR code PNG (256x256, Error Correction Medium) yang mengarah ke `<PUBLIC_BASE_URL>/api/v1/public/projects/<id>`.

**Parameters (Path):**
| Nama | Tipe | Wajib | Keterangan |
|---|---|---|---|
| `id` | `string` | Ya | `project_id` |

**Response Sukses (`200 OK`):**
- `Content-Type: image/png`
- Body: raw bytes PNG.

**Kemungkinan Error (JSON Envelope):**
| HTTP | `error.code` | Kondisi |
|---|---|---|
| `404` | `ERR_NOT_FOUND` | Proyek tidak ditemukan |
| `500` | `ERR_INTERNAL` | Gagal encode QR PNG |
| `503` | `ERR_NODE_UNAVAILABLE` | Semua node tidak terjangkau |

---

### 3.8 `GET /api/v1/public/projects/:id`
- **Auth / Role:** Public (selalu dimasking, bahkan bila mengirim JWT)
- **Deskripsi:** Ringkasan publik proyek untuk target scan QR Code: detail proyek (rekening contractor dimasking), total laporan warga, dan maksimal 10 laporan warga terbaru (tanpa PII `contact`).

**Parameters (Path):**
| Nama | Tipe | Wajib | Keterangan |
|---|---|---|---|
| `id` | `string` | Ya | `project_id` |

**Response Sukses (`200 OK`):**
```json
{
  "data": {
    "project": {
      "project_id": "019b0000-1111-7000-8000-000000000001",
      "code": "PRJ-001",
      "name": "Pembangunan Jembatan Desa Sukamaju",
      "agency": "Dinas PUPR Kabupaten Contoh",
      "location": "Desa Sukamaju",
      "fiscal_year": 2026,
      "budget_ceiling": 1500000000,
      "committed": 450000000,
      "paid": 450000000,
      "remaining": 1050000000,
      "contractor": {
        "name": "CV Maju Jaya",
        "bank_code": "002",
        "account_number": "******7000",
        "account_name": "CV MAJU JAYA"
      },
      "milestones": [],
      "frozen": false,
      "freeze_reason": "",
      "report_count": {
        "QUALITY": 1
      },
      "created_at_ms": 1795540700000
    },
    "total_reports": 1,
    "recent_reports": [
      {
        "id": "019b0000-2222-7000-8000-000000000001",
        "project_id": "019b0000-1111-7000-8000-000000000001",
        "category": "QUALITY",
        "description": "Pekerjaan pondasi rapi",
        "photo_sha256": "f1e2d3c4b5a6f7e8d9c0b1a2f3e4d5c6b7a8f9e0d1c2b3a4f5e6d7c8b9a0f1e2",
        "content_hash": "0a1b2c3d4e5f6a7b8c9d0e1f2a3b4c5d6e7f8a9b0c1d2e3f4a5b6c7d8e9f0a1b",
        "tx_hash": "11223344556677889900aabbccddeeff11223344556677889900aabbccddeeff",
        "created_at": "2026-12-17T04:10:00Z"
      }
    ]
  },
  "error": null
}
```

> **Perhatian:** Pada `recent_reports` di endpoint ini, field ID bernama `id` (bukan `report_id`), serta `photo_sha256` dan `tx_hash` bernilai `null` jika tidak ada (berbeda dengan `GET /api/v1/projects/:id/reports`).

**Kemungkinan Error:**
| HTTP | `error.code` | Kondisi |
|---|---|---|
| `404` | `ERR_NOT_FOUND` | Proyek tidak ditemukan |
| `503` | `ERR_NODE_UNAVAILABLE` | Semua node tidak terjangkau |

---

## 4. Dokumen

### 4.1 `POST /api/v1/projects/:id/documents`
- **Auth / Role:** Protected (`ADMIN`)
- **Deskripsi:** Mengunggah file PDF/JPEG/PNG (diverifikasi via `http.DetectContentType`, maks `MAX_UPLOAD_MB` default 10 MB), menyimpannya secara content-addressed (`UPLOAD_DIR/<sha256>`), mencatat metadata di DB `files`, dan mengirim transaksi `DOCUMENT_REGISTERED` ke blockchain.

**Parameters (`multipart/form-data` + Path/Query):**
| Nama | Lokasi | Tipe | Wajib | Keterangan |
|---|---|---|---|---|
| `id` | Path | `string` | Ya | `project_id` |
| `wait` | Query | `boolean` | Tidak | `true` = tunggu commit |
| `milestone_id` | Form | `string` | Ya | ID milestone terkait |
| `doc_type` | Form | `string` | Ya | Salah satu: `CONTRACT`, `INVOICE`, `PROGRESS_REPORT`, `PROGRESS_PHOTO`, `BAST`, `OTHER` |
| `file` | Form | `File` | Ya | File biner tidak kosong; tipe byte sniffing wajib `application/pdf`, `image/jpeg`, atau `image/png` |

**Response Sukses (`200 OK` dengan `?wait=true`):**
```json
{
  "data": {
    "sha256": "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08",
    "file_name": "invoice.pdf",
    "mime": "application/pdf",
    "size_bytes": 24510,
    "project_id": "019b0000-1111-7000-8000-000000000001",
    "milestone_id": "M1",
    "doc_type": "INVOICE",
    "tx_hash": "c3d4e5f6a7b8c9d0e1f2a3b4c5d6e7f8a9b0c1d2e3f4a5b6c7d8e9f0a1b2c3d4",
    "status": "ACCEPTED",
    "block_height": 2,
    "reasons": []
  },
  "error": null
}
```

**Response Sukses (`202 Accepted`, tanpa `?wait=true` atau timeout):**
```json
{
  "data": {
    "sha256": "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08",
    "file_name": "invoice.pdf",
    "mime": "application/pdf",
    "size_bytes": 24510,
    "project_id": "019b0000-1111-7000-8000-000000000001",
    "milestone_id": "M1",
    "doc_type": "INVOICE",
    "tx_hash": "c3d4e5f6a7b8c9d0e1f2a3b4c5d6e7f8a9b0c1d2e3f4a5b6c7d8e9f0a1b2c3d4",
    "status": "SUBMITTED"
  },
  "error": null
}
```

**Kemungkinan Error:**
| HTTP | `error.code` | Kondisi |
|---|---|---|
| `400` | `ERR_VALIDATION` | `milestone_id`/`doc_type` kosong, `doc_type` tidak dikenal, file hilang/kosong, gagal baca file |
| `400` | Stateless validation codes | Validasi tx di node gagal |
| `401` | `ERR_UNAUTHORIZED` | Token kosong / invalid / expired |
| `403` | `ERR_FORBIDDEN` | Role bukan `ADMIN` |
| `409` | `ERR_DUPLICATE_TX`, `ERR_DUPLICATE_NONCE` | Duplikasi tx/nonce |
| `413` | `ERR_FILE_TOO_LARGE` | File melebihi `MAX_UPLOAD_MB` |
| `415` | `ERR_UNSUPPORTED_MEDIA` | Konten file bukan PDF, JPEG, atau PNG |
| `500` | `ERR_INTERNAL` | Gagal menyimpan file ke disk atau metadata ke DB |
| `503` | `ERR_LEADER_UNAVAILABLE`, `ERR_MEMPOOL_FULL` | Node/mempool gagal menerima tx |

```json
{
  "data": null,
  "error": {
    "code": "ERR_UNSUPPORTED_MEDIA",
    "message": "only PDF, JPEG, and PNG files are supported"
  }
}
```

---

### 4.2 `GET /api/v1/projects/:id/documents`
- **Auth / Role:** Public
- **Deskripsi:** Mengambil daftar seluruh dokumen terdaftar on-chain untuk proyek `:id`.

**Parameters (Path):**
| Nama | Tipe | Wajib | Keterangan |
|---|---|---|---|
| `id` | `string` | Ya | `project_id` |

**Response Sukses (`200 OK`):**
```json
{
  "data": [
    {
      "sha256": "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08",
      "project_id": "019b0000-1111-7000-8000-000000000001",
      "milestone_id": "M1",
      "doc_type": "INVOICE",
      "file_name": "invoice.pdf",
      "mime": "application/pdf",
      "size_bytes": 24510,
      "tx_hash": "c3d4e5f6a7b8c9d0e1f2a3b4c5d6e7f8a9b0c1d2e3f4a5b6c7d8e9f0a1b2c3d4",
      "block_height": 2,
      "registered_at_ms": 1795540750000
    }
  ],
  "error": null
}
```

**Kemungkinan Error:**
| HTTP | `error.code` | Kondisi |
|---|---|---|
| `404` | `ERR_NOT_FOUND` | Proyek tidak ditemukan |
| `503` | `ERR_NODE_UNAVAILABLE` | Semua node tidak terjangkau |

---

### 4.3 `GET /api/v1/documents/:sha256`
- **Auth / Role:** Protected (`ADMIN`, `AUDITOR`)
- **Deskripsi:** Mengunduh file asli berdasarkan hash SHA-256 (64 karakter hex lowercase).

**Parameters (Path):**
| Nama | Tipe | Wajib | Keterangan |
|---|---|---|---|
| `sha256` | `string` | Ya | Digest SHA-256 64 karakter hex huruf kecil |

**Response Sukses (`200 OK`):**
- `Content-Type`: MIME file (`application/pdf` / `image/jpeg` / `image/png`)
- `Content-Disposition: attachment; filename="<file_name>"`
- Body: raw file bytes.

**Kemungkinan Error (JSON Envelope):**
| HTTP | `error.code` | Kondisi |
|---|---|---|
| `400` | `ERR_VALIDATION` | Format `sha256` bukan 64 hex lowercase |
| `401` | `ERR_UNAUTHORIZED` | Token kosong / invalid / expired |
| `403` | `ERR_FORBIDDEN` | Role bukan `ADMIN` atau `AUDITOR` |
| `404` | `ERR_NOT_FOUND` | Metadata di DB `files` atau blob di `UPLOAD_DIR` tidak ditemukan |
| `500` | `ERR_INTERNAL` | Gagal query DB atau membaca file dari disk |

```json
{
  "data": null,
  "error": {
    "code": "ERR_VALIDATION",
    "message": "invalid sha256 hash"
  }
}
```

---

### 4.4 `POST /api/v1/documents/verify`
- **Auth / Role:** Public
- **Deskripsi:** Menghitung SHA-256 dari file yang diunggah dan memeriksa apakah hash tersebut terdaftar di state committed blockchain (tanpa menyimpan file ke disk dan tanpa mengecek MIME type).

**Parameters (`multipart/form-data`):**
| Nama | Lokasi | Tipe | Wajib | Keterangan |
|---|---|---|---|---|
| `file` | Form | `File` | Ya | File yang ingin diverifikasi (maks `MAX_UPLOAD_MB`) |

**Response Sukses (`200 OK`, terdaftar on-chain):**
```json
{
  "data": {
    "sha256": "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08",
    "registered": true,
    "project_id": "019b0000-1111-7000-8000-000000000001",
    "milestone_id": "M1",
    "doc_type": "INVOICE",
    "tx_hash": "c3d4e5f6a7b8c9d0e1f2a3b4c5d6e7f8a9b0c1d2e3f4a5b6c7d8e9f0a1b2c3d4",
    "block_height": 2
  },
  "error": null
}
```

**Response Sukses (`200 OK`, tidak terdaftar):**
```json
{
  "data": {
    "sha256": "0000000000000000000000000000000000000000000000000000000000000000",
    "registered": false
  },
  "error": null
}
```

**Kemungkinan Error:**
| HTTP | `error.code` | Kondisi |
|---|---|---|
| `400` | `ERR_VALIDATION` | Field `file` tidak ada atau gagal dibaca |
| `413` | `ERR_FILE_TOO_LARGE` | File melebihi `MAX_UPLOAD_MB` |
| `503` | `ERR_NODE_UNAVAILABLE` | Semua node tidak terjangkau |

---

## 5. Pencairan & Pembayaran

### 5.1 `POST /api/v1/projects/:id/disbursements`
- **Auth / Role:** Protected (`ADMIN`)
- **Deskripsi:** Mengajukan pencairan dana termin (`DISBURSEMENT_REQUESTED`). Wajib menyertakan header `Idempotency-Key`. Jika key sudah pernah dipakai oleh `actor` yang sama dengan payload JSON canonical yang sama, API mengembalikan hasil transaksi sebelumnya (replay) tanpa membuat transaksi baru. Jika key sama dengan payload berbeda → `409 ERR_IDEMPOTENCY_CONFLICT`.

**Parameters:**
| Nama | Lokasi | Tipe | Wajib | Keterangan |
|---|---|---|---|---|
| `id` | Path | `string` | Ya | `project_id` |
| `Idempotency-Key` | Header | `string` | **Ya** | Kunci unik per pengajuan (mis. UUID v4/v7) |
| `wait` | Query | `boolean` | Tidak | `true` = tunggu commit |
| `milestone_id` | Body | `string` | Ya | ID milestone target |
| `amount` | Body | `number` | Ya | Nominal pencairan (`int64 > 0`, `<= milestone.amount`, `<= remaining`) |
| `invoice_number` | Body | `string` | Ya | Nomor invoice (unik non-FAILED per proyek, case-insensitive) |
| `beneficiary` | Body | `Beneficiary` | Ya | `{bank_code, account_number, account_name}` (`bank_code` & `account_number` harus sama dengan `project.contractor`) |
| `document_hashes` | Body | `string[]` | Tidak | Daftar SHA-256 dokumen terdaftar untuk milestone ini (default `[]`; smart contract memeriksa kelengkapan `required_doc_types`) |

**Contoh Request:**
```json
{
  "milestone_id": "M1",
  "amount": 450000000,
  "invoice_number": "INV/2026/001",
  "beneficiary": {
    "bank_code": "002",
    "account_number": "1234567000",
    "account_name": "CV MAJU JAYA"
  },
  "document_hashes": [
    "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08",
    "4b227777d4dd1fc61c6f884f48641d02b4d121d3fd328cb08b5531fcacdabf8a",
    "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
  ]
}
```

**Response Sukses (`200 OK` dengan `?wait=true`, disetujui smart contract):**
```json
{
  "data": {
    "payment_id": "c1d2e3f4a5b6c7d8e9f0a1b2c3d4e5f6a7b8c9d0e1f2a3b4c5d6e7f8a9b0c1d2",
    "tx_hash": "c1d2e3f4a5b6c7d8e9f0a1b2c3d4e5f6a7b8c9d0e1f2a3b4c5d6e7f8a9b0c1d2",
    "status": "AUTHORIZED",
    "receipt_status": "ACCEPTED",
    "event": "PAYMENT_AUTHORIZED",
    "block_height": 6,
    "reasons": []
  },
  "error": null
}
```

**Response Sukses (`200 OK` dengan `?wait=true`, ditolak smart contract):**
```json
{
  "data": {
    "payment_id": "f1d2e3f4a5b6c7d8e9f0a1b2c3d4e5f6a7b8c9d0e1f2a3b4c5d6e7f8a9b0c1d2",
    "tx_hash": "f1d2e3f4a5b6c7d8e9f0a1b2c3d4e5f6a7b8c9d0e1f2a3b4c5d6e7f8a9b0c1d2",
    "status": "REJECTED",
    "block_height": 6,
    "reasons": [
      "ERR_PROGRESS_NOT_REACHED",
      "ERR_DOCUMENT_MISSING"
    ]
  },
  "error": null
}
```

**Response Sukses (`202 Accepted`, tanpa `?wait=true` atau timeout):**
```json
{
  "data": {
    "payment_id": "c1d2e3f4a5b6c7d8e9f0a1b2c3d4e5f6a7b8c9d0e1f2a3b4c5d6e7f8a9b0c1d2",
    "tx_hash": "c1d2e3f4a5b6c7d8e9f0a1b2c3d4e5f6a7b8c9d0e1f2a3b4c5d6e7f8a9b0c1d2",
    "status": "SUBMITTED"
  },
  "error": null
}
```

**Kemungkinan Error:**
| HTTP | `error.code` | Kondisi |
|---|---|---|
| `400` | `ERR_VALIDATION` | Header `Idempotency-Key` kosong atau body JSON invalid |
| `400` | Stateless validation codes | Validasi tx di node gagal |
| `401` | `ERR_UNAUTHORIZED` | Token kosong / invalid / expired |
| `403` | `ERR_FORBIDDEN` | Role bukan `ADMIN` |
| `409` | `ERR_IDEMPOTENCY_CONFLICT` | `Idempotency-Key` sudah dipakai dengan payload berbeda |
| `409` | `ERR_DUPLICATE_TX`, `ERR_DUPLICATE_NONCE` | Duplikasi tx/nonce |
| `500` | `ERR_INTERNAL` | Gagal membaca/menyimpan `idempotency_keys` di DB |
| `503` | `ERR_LEADER_UNAVAILABLE`, `ERR_MEMPOOL_FULL` | Node/mempool gagal menerima tx |

```json
{
  "data": null,
  "error": {
    "code": "ERR_IDEMPOTENCY_CONFLICT",
    "message": "Idempotency-Key already used with a different request payload"
  }
}
```

---

### 5.2 `POST /api/v1/projects/:id/disbursements/simulate`
- **Auth / Role:** Protected (`ADMIN`)
- **Deskripsi:** Dry-run validasi smart contract (`R00–R13`) terhadap committed WorldState saat ini tanpa menulis transaksi ke mempool/blockchain. Tidak memerlukan `Idempotency-Key`.

**Parameters:** Sama dengan body & path params pada [`POST /api/v1/projects/:id/disbursements`](#51-post-apiv1projectsiddisbursements) (tanpa `Idempotency-Key` dan `?wait`).

**Response Sukses (`200 OK`, akan diterima):**
```json
{
  "data": {
    "would_accept": true,
    "reasons": []
  },
  "error": null
}
```

**Response Sukses (`200 OK`, akan ditolak):**
```json
{
  "data": {
    "would_accept": false,
    "reasons": [
      "ERR_PROJECT_FROZEN",
      "ERR_BENEFICIARY_MISMATCH"
    ]
  },
  "error": null
}
```

**Kemungkinan Error:**
| HTTP | `error.code` | Kondisi |
|---|---|---|
| `400` | `ERR_VALIDATION` | JSON invalid |
| `401` | `ERR_UNAUTHORIZED` | Token kosong / invalid / expired |
| `403` | `ERR_FORBIDDEN` | Role bukan `ADMIN` |
| `503` | `ERR_NODE_UNAVAILABLE` | Semua node tidak terjangkau |

---

### 5.3 `GET /api/v1/projects/:id/payments`
- **Auth / Role:** Public (`OptionalAuth` — `beneficiary.account_number` dimasking jika tanpa JWT valid)
- **Deskripsi:** Mengambil seluruh pembayaran milik proyek `:id` dari state committed, diurutkan `created_at_ms` ascending.

**Parameters:**
| Nama | Lokasi | Tipe | Wajib | Keterangan |
|---|---|---|---|---|
| `id` | Path | `string` | Ya | `project_id` |
| `status` | Query | `string` | Tidak | Filter status (mendukung CSV, mis. `AUTHORIZED` atau `PENDING,UNKNOWN`) |

**Response Sukses (`200 OK`, unauthenticated / masked):**
```json
{
  "data": [
    {
      "payment_id": "c1d2e3f4a5b6c7d8e9f0a1b2c3d4e5f6a7b8c9d0e1f2a3b4c5d6e7f8a9b0c1d2",
      "project_id": "019b0000-1111-7000-8000-000000000001",
      "milestone_id": "M1",
      "invoice_number": "INV/2026/001",
      "amount": 450000000,
      "beneficiary": {
        "bank_code": "002",
        "account_number": "******7000",
        "account_name": "CV MAJU JAYA"
      },
      "status": "PAID",
      "bank_reference": "MB-1",
      "bank_message": "TRANSFER_SETTLED",
      "authorized_height": 6,
      "history": [
        {
          "status": "AUTHORIZED",
          "tx_hash": "c1d2e3f4a5b6c7d8e9f0a1b2c3d4e5f6a7b8c9d0e1f2a3b4c5d6e7f8a9b0c1d2",
          "at_ms": 1795540800000
        },
        {
          "status": "PAID",
          "tx_hash": "778899aabbccddeeff00112233445566778899aabbccddeeff00112233445566",
          "bank_reference": "MB-1",
          "bank_message": "TRANSFER_SETTLED",
          "attempt": 1,
          "at_ms": 1795540802000
        }
      ],
      "created_at_ms": 1795540800000,
      "updated_at_ms": 1795540802000
    }
  ],
  "error": null
}
```

**Kemungkinan Error:**
| HTTP | `error.code` | Kondisi |
|---|---|---|
| `404` | `ERR_NOT_FOUND` | Proyek tidak ditemukan |
| `503` | `ERR_NODE_UNAVAILABLE` | Semua node tidak terjangkau |

---

### 5.4 `GET /api/v1/payments/:payment_id`
- **Auth / Role:** Public (`OptionalAuth` — `beneficiary.account_number` dimasking jika tanpa JWT valid)
- **Deskripsi:** Mengambil status pembayaran (`payment_id` = `tx_hash` dari `DISBURSEMENT_REQUESTED`). Endpoint ini mengembalikan **3 kemungkinan bentuk `data` pada `200 OK`**:
  1. Jika sudah ada di state `Payments` (`AUTHORIZED`/`PENDING`/`UNKNOWN`/`PAID`/`FAILED`): objek `Payment` lengkap.
  2. Jika transaksi masih di mempool (`PENDING`): ringkasan `status: "SUBMITTED"`.
  3. Jika transaksi committed tapi ditolak smart contract: ringkasan `status: "REJECTED"` + `reasons`.

**Parameters (Path):**
| Nama | Tipe | Wajib | Keterangan |
|---|---|---|---|
| `payment_id` | `string` | Ya | `payment_id` (= `tx_hash` pengajuan disbursement) |

**Response Sukses (`200 OK` — Bentuk 1: Payment Committed):**
```json
{
  "data": {
    "payment_id": "c1d2e3f4a5b6c7d8e9f0a1b2c3d4e5f6a7b8c9d0e1f2a3b4c5d6e7f8a9b0c1d2",
    "project_id": "019b0000-1111-7000-8000-000000000001",
    "milestone_id": "M1",
    "invoice_number": "INV/2026/001",
    "amount": 450000000,
    "beneficiary": {
      "bank_code": "002",
      "account_number": "******7000",
      "account_name": "CV MAJU JAYA"
    },
    "status": "AUTHORIZED",
    "bank_reference": "",
    "authorized_height": 6,
    "history": [
      {
        "status": "AUTHORIZED",
        "tx_hash": "c1d2e3f4a5b6c7d8e9f0a1b2c3d4e5f6a7b8c9d0e1f2a3b4c5d6e7f8a9b0c1d2",
        "at_ms": 1795540800000
      }
    ],
    "created_at_ms": 1795540800000,
    "updated_at_ms": 1795540800000
  },
  "error": null
}
```

**Response Sukses (`200 OK` — Bentuk 2: Masih di Mempool):**
```json
{
  "data": {
    "payment_id": "c1d2e3f4a5b6c7d8e9f0a1b2c3d4e5f6a7b8c9d0e1f2a3b4c5d6e7f8a9b0c1d2",
    "tx_hash": "c1d2e3f4a5b6c7d8e9f0a1b2c3d4e5f6a7b8c9d0e1f2a3b4c5d6e7f8a9b0c1d2",
    "status": "SUBMITTED"
  },
  "error": null
}
```

**Response Sukses (`200 OK` — Bentuk 3: Ditolak Smart Contract):**
```json
{
  "data": {
    "payment_id": "f1d2e3f4a5b6c7d8e9f0a1b2c3d4e5f6a7b8c9d0e1f2a3b4c5d6e7f8a9b0c1d2",
    "tx_hash": "f1d2e3f4a5b6c7d8e9f0a1b2c3d4e5f6a7b8c9d0e1f2a3b4c5d6e7f8a9b0c1d2",
    "status": "REJECTED",
    "block_height": 6,
    "reasons": [
      "ERR_PROJECT_FROZEN"
    ]
  },
  "error": null
}
```

**Kemungkinan Error:**
| HTTP | `error.code` | Kondisi |
|---|---|---|
| `404` | `ERR_NOT_FOUND` | `payment_id` tidak ada di state payments maupun di mempool/chain sebagai disbursement tx |
| `503` | `ERR_NODE_UNAVAILABLE` | Semua node tidak terjangkau |

---

## 6. Laporan Warga

### 6.1 `POST /api/v1/reports`
- **Auth / Role:** Public (Rate-limited per IP: `CITIZEN_RATE_PER_MIN`, default 5 req/menit)
- **Deskripsi:** Mengirim laporan warga untuk proyek yang ada. Data disimpan di PostgreSQL off-chain (`citizen_reports`) dan bukti hash (`content_hash`, `photo_hash`) dicatat on-chain via `CITIZEN_REPORT_FILED` (`actor: "public"`, `actor_role: "PUBLIC"`). **Selalu mengembalikan `201 Created`** saat berhasil, baik dengan maupun tanpa `?wait=true`.

**Parameters (`multipart/form-data` + Query):**
| Nama | Lokasi | Tipe | Wajib | Keterangan |
|---|---|---|---|---|
| `wait` | Query | `boolean` | Tidak | `true` = tunggu commit |
| `project_id` | Form | `string` | Ya | ID proyek (harus sudah ada di chain → `404` jika tidak ada) |
| `category` | Form | `string` | Ya | Salah satu: `QUALITY`, `DELAY`, `FRAUD`, `OTHER` (auto-uppercase di server) |
| `description` | Form | `string` | Ya | Isi laporan (disimpan off-chain; hash masuk `content_hash`) |
| `contact` | Form | `string` | Tidak | Kontak pelapor (PII; disimpan off-chain saja, tidak pernah dikembalikan API/chain) |
| `photo` | Form | `File` | Tidak | Foto bukti; **hanya `image/jpeg` atau `image/png`** (bukan PDF), maks `MAX_UPLOAD_MB` |

**Response Sukses (`201 Created` dengan `?wait=true`):**
```json
{
  "data": {
    "report_id": "019b0000-2222-7000-8000-000000000001",
    "project_id": "019b0000-1111-7000-8000-000000000001",
    "category": "QUALITY",
    "description": "Pekerjaan pondasi rapi",
    "content_hash": "0a1b2c3d4e5f6a7b8c9d0e1f2a3b4c5d6e7f8a9b0c1d2e3f4a5b6c7d8e9f0a1b",
    "photo_sha256": "f1e2d3c4b5a6f7e8d9c0b1a2f3e4d5c6b7a8f9e0d1c2b3a4f5e6d7c8b9a0f1e2",
    "tx_hash": "11223344556677889900aabbccddeeff11223344556677889900aabbccddeeff",
    "status": "ACCEPTED",
    "block_height": 10,
    "reasons": []
  },
  "error": null
}
```

**Response Sukses (`201 Created` tanpa `?wait=true` / timeout / tanpa foto):**
```json
{
  "data": {
    "report_id": "019b0000-2222-7000-8000-000000000002",
    "project_id": "019b0000-1111-7000-8000-000000000001",
    "category": "DELAY",
    "description": "Material belum tiba di lokasi",
    "content_hash": "2a1b2c3d4e5f6a7b8c9d0e1f2a3b4c5d6e7f8a9b0c1d2e3f4a5b6c7d8e9f0a1b",
    "tx_hash": "22334455667788990011aabbccddeeff22334455667788990011aabbccddeeff",
    "status": "SUBMITTED"
  },
  "error": null
}
```

**Kemungkinan Error:**
| HTTP | `error.code` | Kondisi |
|---|---|---|
| `400` | `ERR_VALIDATION` | `project_id`/`category`/`description` kosong, `category` tidak valid, atau gagal baca foto |
| `404` | `ERR_NOT_FOUND` | `project_id` tidak ditemukan di blockchain |
| `409` | `ERR_DUPLICATE_TX`, `ERR_DUPLICATE_NONCE` | Duplikasi tx/nonce |
| `413` | `ERR_FILE_TOO_LARGE` | Ukuran `photo` melebihi `MAX_UPLOAD_MB` |
| `415` | `ERR_UNSUPPORTED_MEDIA` | `photo` bukan `image/jpeg` atau `image/png` |
| `429` | `ERR_RATE_LIMITED` | Melebihi batas `CITIZEN_RATE_PER_MIN` per IP |
| `500` | `ERR_INTERNAL` | Gagal simpan foto/metadata/laporan di DB off-chain |
| `503` | `ERR_NODE_UNAVAILABLE`, `ERR_LEADER_UNAVAILABLE`, `ERR_MEMPOOL_FULL` | Node tidak terjangkau saat cek project atau gagal menerima tx |

```json
{
  "data": null,
  "error": {
    "code": "ERR_RATE_LIMITED",
    "message": "citizen report rate limit exceeded"
  }
}
```

---

### 6.2 `GET /api/v1/projects/:id/reports`
- **Auth / Role:** Public
- **Deskripsi:** Daftar laporan warga untuk proyek `:id` dari DB off-chain (`citizen_reports`), diurutkan terbaru-dulu. Tidak pernah menyertakan `contact`. Tidak mengembalikan field `total`.

**Parameters:**
| Nama | Lokasi | Tipe | Wajib | Keterangan |
|---|---|---|---|---|
| `id` | Path | `string` | Ya | `project_id` |
| `limit` | Query | `number` | Tidak | Default `20`, maks `100` |
| `offset` | Query | `number` | Tidak | Default `0` |

**Response Sukses (`200 OK`):**
```json
{
  "data": {
    "items": [
      {
        "report_id": "019b0000-2222-7000-8000-000000000001",
        "project_id": "019b0000-1111-7000-8000-000000000001",
        "category": "QUALITY",
        "description": "Pekerjaan pondasi rapi",
        "photo_sha256": "f1e2d3c4b5a6f7e8d9c0b1a2f3e4d5c6b7a8f9e0d1c2b3a4f5e6d7c8b9a0f1e2",
        "content_hash": "0a1b2c3d4e5f6a7b8c9d0e1f2a3b4c5d6e7f8a9b0c1d2e3f4a5b6c7d8e9f0a1b",
        "tx_hash": "11223344556677889900aabbccddeeff11223344556677889900aabbccddeeff",
        "created_at": "2026-12-17T04:10:00Z"
      }
    ],
    "limit": 20,
    "offset": 0
  },
  "error": null
}
```

**Kemungkinan Error:**
| HTTP | `error.code` | Kondisi |
|---|---|---|
| `500` | `ERR_INTERNAL` | Gagal query PostgreSQL `api` |

---

## 7. Blockchain Explorer

### 7.1 `GET /api/v1/explorer/blocks`
- **Auth / Role:** Public (`OptionalAuth` — `account_number` di dalam `tx.payload` dimasking jika tanpa JWT valid)
- **Deskripsi:** Daftar block berpaginasi, diurutkan **terbaru-dulu** (`height` descending). `total` bernilai `head.height + 1` (termasuk block genesis height 0).

**Parameters (Query):**
| Nama | Tipe | Wajib | Keterangan |
|---|---|---|---|
| `limit` | `number` | Tidak | Default `20`, maks `100` |
| `offset` | `number` | Tidak | Default `0` |

**Response Sukses (`200 OK`):**
```json
{
  "data": {
    "items": [
      {
        "chain_id": "golang-blockchain-dev",
        "height": 1,
        "prev_hash": "d84391cdad64a1ac2cdc866d1e77630223e5062704dd35a0c71cea9cf559fc1d",
        "timestamp_ms": 1795540700000,
        "tx_root": "99887766554433221100ffeeddccbbaa99887766554433221100ffeeddccbbaa",
        "receipt_root": "11223344556677889900ffeeddccbbaa11223344556677889900ffeeddccbbaa",
        "proposer": "node2",
        "hash": "aa11bb22cc33dd44ee55ff6600112233445566778899aabbccddeeff00112233",
        "transactions": [
          {
            "hash": "a3f1e2d4c5b6a7f8e9d0c1b2a3f4e5d6c7b8a9f0e1d2c3b4a5f6e7d8c9b0a1b2",
            "chain_id": "golang-blockchain-dev",
            "type": "PROJECT_CREATED",
            "signer": "api-gateway",
            "actor": "admin",
            "actor_role": "ADMIN",
            "nonce": "019b0000-0000-7000-8000-000000000001",
            "timestamp_ms": 1795540699500,
            "payload": {
              "project_id": "019b0000-1111-7000-8000-000000000001",
              "code": "PRJ-001"
            },
            "signature": "base64Ed25519Signature=="
          }
        ],
        "receipts": [
          {
            "tx_hash": "a3f1e2d4c5b6a7f8e9d0c1b2a3f4e5d6c7b8a9f0e1d2c3b4a5f6e7d8c9b0a1b2",
            "status": "ACCEPTED",
            "codes": []
          }
        ],
        "signatures": [
          {
            "validator_id": "node1",
            "block_hash": "aa11bb22cc33dd44ee55ff6600112233445566778899aabbccddeeff00112233",
            "signature": "base64VoteSig1=="
          },
          {
            "validator_id": "node2",
            "block_hash": "aa11bb22cc33dd44ee55ff6600112233445566778899aabbccddeeff00112233",
            "signature": "base64VoteSig2=="
          }
        ]
      }
    ],
    "total": 2,
    "limit": 20,
    "offset": 0
  },
  "error": null
}
```

**Kemungkinan Error:**
| HTTP | `error.code` | Kondisi |
|---|---|---|
| `503` | `ERR_NODE_UNAVAILABLE` | Semua node tidak terjangkau |

---

### 7.2 `GET /api/v1/explorer/blocks/:height`
- **Auth / Role:** Public (`OptionalAuth` — `account_number` di dalam `tx.payload` dimasking jika tanpa JWT valid)
- **Deskripsi:** Mengambil detail satu block berdasarkan height (`0` = genesis).

**Parameters (Path):**
| Nama | Tipe | Wajib | Keterangan |
|---|---|---|---|
| `height` | `uint64` | Ya | Non-negative integer (`0, 1, 2, ...`) |

**Response Sukses (`200 OK`):** Mengembalikan satu objek `Block` di `data` (struktur identik dengan item pada `/explorer/blocks`).

**Kemungkinan Error:**
| HTTP | `error.code` | Kondisi |
|---|---|---|
| `400` | `ERR_VALIDATION` | `height` bukan integer non-negatif (`uint64`) |
| `404` | `ERR_NOT_FOUND` | Block dengan `height` tersebut belum ada |
| `503` | `ERR_NODE_UNAVAILABLE` | Semua node tidak terjangkau |

```json
{
  "data": null,
  "error": {
    "code": "ERR_VALIDATION",
    "message": "invalid block height"
  }
}
```

---

### 7.3 `GET /api/v1/explorer/tx/:hash`
- **Auth / Role:** Public (`OptionalAuth` — `account_number` di dalam `tx.payload` dimasking jika tanpa JWT valid)
- **Deskripsi:** Mengambil status transaksi (`PENDING` di mempool atau `COMMITTED` di block) beserta receipt jika sudah committed.

**Parameters (Path):**
| Nama | Tipe | Wajib | Keterangan |
|---|---|---|---|
| `hash` | `string` | Ya | SHA-256 hash transaksi (64 hex) |

**Response Sukses (`200 OK`, `COMMITTED`):**
```json
{
  "data": {
    "status": "COMMITTED",
    "block_height": 6,
    "tx": {
      "hash": "c1d2e3f4a5b6c7d8e9f0a1b2c3d4e5f6a7b8c9d0e1f2a3b4c5d6e7f8a9b0c1d2",
      "chain_id": "golang-blockchain-dev",
      "type": "DISBURSEMENT_REQUESTED",
      "signer": "api-gateway",
      "actor": "admin",
      "actor_role": "ADMIN",
      "nonce": "019b0000-0000-7000-8000-000000000006",
      "timestamp_ms": 1795540799000,
      "payload": {
        "project_id": "019b0000-1111-7000-8000-000000000001",
        "milestone_id": "M1",
        "amount": 450000000,
        "invoice_number": "INV/2026/001",
        "beneficiary": {
          "bank_code": "002",
          "account_number": "******7000",
          "account_name": "CV MAJU JAYA"
        },
        "document_hashes": [
          "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08"
        ]
      },
      "signature": "base64Ed25519Signature=="
    },
    "receipt": {
      "tx_hash": "c1d2e3f4a5b6c7d8e9f0a1b2c3d4e5f6a7b8c9d0e1f2a3b4c5d6e7f8a9b0c1d2",
      "status": "ACCEPTED",
      "codes": [],
      "event": "PAYMENT_AUTHORIZED"
    }
  },
  "error": null
}
```

**Response Sukses (`200 OK`, `PENDING`):**
```json
{
  "data": {
    "status": "PENDING",
    "tx": {
      "hash": "c1d2e3f4a5b6c7d8e9f0a1b2c3d4e5f6a7b8c9d0e1f2a3b4c5d6e7f8a9b0c1d2",
      "chain_id": "golang-blockchain-dev",
      "type": "DISBURSEMENT_REQUESTED",
      "signer": "api-gateway",
      "actor": "admin",
      "actor_role": "ADMIN",
      "nonce": "019b0000-0000-7000-8000-000000000006",
      "timestamp_ms": 1795540799000,
      "payload": {
        "project_id": "019b0000-1111-7000-8000-000000000001",
        "milestone_id": "M1",
        "amount": 450000000,
        "invoice_number": "INV/2026/001",
        "beneficiary": {
          "bank_code": "002",
          "account_number": "******7000",
          "account_name": "CV MAJU JAYA"
        },
        "document_hashes": []
      },
      "signature": "base64Ed25519Signature=="
    }
  },
  "error": null
}
```

**Kemungkinan Error:**
| HTTP | `error.code` | Kondisi |
|---|---|---|
| `404` | `ERR_NOT_FOUND` | Transaksi tidak ditemukan di chain maupun mempool |
| `503` | `ERR_NODE_UNAVAILABLE` | Semua node tidak terjangkau |

---

### 7.4 `GET /api/v1/explorer/verify`
- **Auth / Role:** Public
- **Deskripsi:** Memerintahkan node target membaca seluruh block dari height 0 langsung dari `BlockStore` (`filestore` / PostgreSQL), memverifikasi ulang seluruh hash, signature transaksi & kuorum, serta mengeksekusi ulang smart contract dan governance.

**Parameters (Query):**
| Nama | Tipe | Wajib | Keterangan |
|---|---|---|---|
| `node` | `string` | Tidak | Nama/ID node (mis. `node1`, `node2`, `node3`). Kosong = node pertama di `NODE_URLS` |

**Response Sukses (`200 OK`, chain valid):**
```json
{
  "data": {
    "node": "node1",
    "valid": true,
    "height": 10,
    "first_invalid_height": null,
    "error": ""
  },
  "error": null
}
```

**Response Sukses (`200 OK`, ditemukan tampering):**
```json
{
  "data": {
    "node": "node2",
    "valid": false,
    "height": 10,
    "first_invalid_height": 1,
    "error": "height 1: block hash mismatch at height 1"
  },
  "error": null
}
```

**Kemungkinan Error:**
| HTTP | `error.code` | Kondisi |
|---|---|---|
| `404` | `ERR_NOT_FOUND` | Parameter `node` tidak cocok dengan daftar `NODE_URLS` maupun `NodeID` node yang aktif |
| `503` | `ERR_NODE_UNAVAILABLE` | Node target tidak dapat dijangkau |

---

### 7.5 `GET /api/v1/explorer/nodes`
- **Auth / Role:** Public
- **Deskripsi:** Melakukan query paralel `GET /p2p/head` ke semua URL di `NODE_URLS`. Node yang tidak merespons tetap masuk ke array dengan `online: false`.

**Parameters:** Tidak ada.

**Response Sukses (`200 OK`):**
```json
{
  "data": [
    {
      "node_id": "node1",
      "online": true,
      "height": 10,
      "head_hash": "ee11ff220033445566778899aabbccddeeff00112233445566778899aabbccdd",
      "leader": false,
      "fork_detected": false
    },
    {
      "node_id": "node2",
      "online": true,
      "height": 10,
      "head_hash": "ee11ff220033445566778899aabbccddeeff00112233445566778899aabbccdd",
      "leader": true,
      "fork_detected": false
    },
    {
      "node_id": "node3",
      "online": false,
      "height": 0,
      "head_hash": "",
      "leader": false,
      "fork_detected": false
    }
  ],
  "error": null
}
```

**Kemungkinan Error:** Selalu mengembalikan `200 OK` (array kosong jika `NODE_URLS` kosong).

---

### 7.6 `GET /api/v1/explorer/validators`
- **Auth / Role:** Public
- **Deskripsi:** Mengambil snapshot validator set on-chain: `quorum`, `validators` aktif, pendaftar `applications`, suara `votes` (`"ACTION:candidate_id" -> voter_ids[]`), dan `slot_leader` saat ini.

**Parameters:** Tidak ada.

**Response Sukses (`200 OK`):**
```json
{
  "data": {
    "quorum": 2,
    "validators": [
      {
        "id": "node1",
        "public_key": "iWWGD7+gks1NfUOjZPSI2FH349f38s6beciT9P2Af1g="
      },
      {
        "id": "node2",
        "public_key": "KwhXO5dZmgvK2yOFRrr//k1o0ntPcjGGttYaqr7qYi4="
      },
      {
        "id": "node3",
        "public_key": "U8ZgKvar/v+yTlwqoz0ldRfoIZBywUyis66O0RWVgoo="
      }
    ],
    "applications": [
      {
        "id": "lembaga-x",
        "public_key": "A1B2C3D4E5F6G7H8I9J0K1L2M3N4O5P6Q7R8S9T0U1V=",
        "url": "http://lembaga-x:9000",
        "organization": "Lembaga X"
      }
    ],
    "votes": {
      "ADD:lembaga-x": [
        "node1"
      ]
    },
    "slot_leader": "node2"
  },
  "error": null
}
```

**Kemungkinan Error:**
| HTTP | `error.code` | Kondisi |
|---|---|---|
| `503` | `ERR_NODE_UNAVAILABLE` | Semua node tidak terjangkau |

---

## 8. Audit

### 8.1 `GET /api/v1/audit/projects/:id/trail`
- **Auth / Role:** Protected (`ADMIN`, `AUDITOR`)
- **Deskripsi:** Mengambil seluruh transaksi committed untuk proyek `:id` (termasuk `REJECTED` dan transaksi `PAYMENT_STATUS_RECORDED` yang terkait `payment_id` milik proyek tersebut), lengkap dengan `receipt` dan payload **unmasked**. Mengembalikan `[]` jika belum ada transaksi untuk proyek tersebut.

**Parameters (Path):**
| Nama | Tipe | Wajib | Keterangan |
|---|---|---|---|
| `id` | `string` | Ya | `project_id` |

**Response Sukses (`200 OK`):**
```json
{
  "data": [
    {
      "block_height": 1,
      "tx_index": 0,
      "tx": {
        "hash": "a3f1e2d4c5b6a7f8e9d0c1b2a3f4e5d6c7b8a9f0e1d2c3b4a5f6e7d8c9b0a1b2",
        "chain_id": "golang-blockchain-dev",
        "type": "PROJECT_CREATED",
        "signer": "api-gateway",
        "actor": "admin",
        "actor_role": "ADMIN",
        "nonce": "019b0000-0000-7000-8000-000000000001",
        "timestamp_ms": 1795540699500,
        "payload": {
          "project_id": "019b0000-1111-7000-8000-000000000001",
          "code": "PRJ-001"
        },
        "signature": "base64Ed25519Signature=="
      },
      "receipt": {
        "tx_hash": "a3f1e2d4c5b6a7f8e9d0c1b2a3f4e5d6c7b8a9f0e1d2c3b4a5f6e7d8c9b0a1b2",
        "status": "ACCEPTED",
        "codes": []
      }
    }
  ],
  "error": null
}
```

**Kemungkinan Error:**
| HTTP | `error.code` | Kondisi |
|---|---|---|
| `401` | `ERR_UNAUTHORIZED` | Token kosong / invalid / expired |
| `403` | `ERR_FORBIDDEN` | Role bukan `ADMIN` atau `AUDITOR` |
| `503` | `ERR_NODE_UNAVAILABLE` | Semua node tidak terjangkau |

---

### 8.2 `GET /api/v1/audit/rejections`
- **Auth / Role:** Protected (`ADMIN`, `AUDITOR`)
- **Deskripsi:** Mengambil daftar seluruh transaksi yang menghasilkan receipt `REJECTED`, opsional difilter per `project_id`, **unmasked**.

**Parameters (Query):**
| Nama | Tipe | Wajib | Keterangan |
|---|---|---|---|
| `project_id` | `string` | Tidak | Filter penolakan milik satu proyek tertentu |

**Response Sukses (`200 OK`):**
```json
{
  "data": [
    {
      "block_height": 6,
      "tx_index": 0,
      "tx": {
        "hash": "f1d2e3f4a5b6c7d8e9f0a1b2c3d4e5f6a7b8c9d0e1f2a3b4c5d6e7f8a9b0c1d2",
        "chain_id": "golang-blockchain-dev",
        "type": "DISBURSEMENT_REQUESTED",
        "signer": "api-gateway",
        "actor": "admin",
        "actor_role": "ADMIN",
        "nonce": "019b0000-0000-7000-8000-000000000005",
        "timestamp_ms": 1795540790000,
        "payload": {
          "project_id": "019b0000-1111-7000-8000-000000000001",
          "milestone_id": "M1",
          "amount": 450000000,
          "invoice_number": "INV/2026/001",
          "beneficiary": {
            "bank_code": "002",
            "account_number": "1234567000",
            "account_name": "CV MAJU JAYA"
          },
          "document_hashes": []
        },
        "signature": "base64Ed25519Signature=="
      },
      "receipt": {
        "tx_hash": "f1d2e3f4a5b6c7d8e9f0a1b2c3d4e5f6a7b8c9d0e1f2a3b4c5d6e7f8a9b0c1d2",
        "status": "REJECTED",
        "codes": [
          "ERR_DOCUMENT_MISSING"
        ]
      }
    }
  ],
  "error": null
}
```

**Kemungkinan Error:**
| HTTP | `error.code` | Kondisi |
|---|---|---|
| `401` | `ERR_UNAUTHORIZED` | Token kosong / invalid / expired |
| `403` | `ERR_FORBIDDEN` | Role bukan `ADMIN` atau `AUDITOR` |
| `503` | `ERR_NODE_UNAVAILABLE` | Semua node tidak terjangkau |

---

## 9. Lampiran: API Internal Node & Mock Bank (Bukan untuk Frontend)

### 9.1 Node Internal & P2P (`internal/app/node.go`, port `:9001`–`:9003`)
Seluruh route `/internal/*` wajib header `X-Node-Key: <NODE_API_KEY>`. Route `/p2p/*` juga wajib `X-Node-Key` kecuali `P2P_PUBLIC=true`. Format respons memakai `Envelope` yang sama.

| Group | Method & Path | Fungsi |
|---|---|---|
| Root | `GET /healthz`, `GET /readyz` | Liveness & readiness node (siap setelah initial sync selesai) |
| P2P | `GET /p2p/head` | Head chain (`node_id, leader_id, height, hash, fork_detected`) |
| P2P | `GET /p2p/blocks?from=&limit=` | Unduh range block (`limit` maks 100) |
| P2P | `GET /p2p/validators` | Validator set, applications, votes, `slot_leader` |
| P2P | `POST /p2p/tx` | Relay transaksi bertanda tangan ke mempool (tanpa relay ulang) |
| P2P | `POST /p2p/consensus/propose`, `POST /p2p/consensus/commit`, `GET /p2p/consensus/lock?height=` | Konsensus antar validator (propose vote, commit, cek lock per height) |
| Internal | `POST /internal/tx`, `GET /internal/tx/:hash` | Submit transaksi + relay ke validator; cek status `PENDING`/`COMMITTED` |
| Internal | `GET /internal/chain/head`, `GET /internal/chain/verify`, `GET /internal/peers` | Head chain, verifikasi penuh dari store, buku alamat peer DNS seed |
| Internal | `GET /internal/blocks?from=&limit=`, `GET /internal/blocks/:height` | Baca block dari store |
| Internal | `POST /internal/validators/apply`, `POST /internal/validators/vote` | Kirim tx `VALIDATOR_JOIN_REQUESTED` / `VALIDATOR_VOTE` bertanda tangan `NODE_PRIVATE_KEY` |
| Internal | `POST /internal/contract/simulate` | Simulasi 1 transaksi terhadap clone `WorldState` |
| Internal | `GET /internal/state/projects`, `GET /internal/state/projects/:id`, `GET /internal/state/projects/:id/txs`, `GET /internal/state/projects/:id/documents`, `GET /internal/state/rejections`, `GET /internal/state/payments`, `GET /internal/state/payments/:id`, `GET /internal/state/documents/:sha256` | Query `WorldState` & index `Chain` tanpa masking |

### 9.2 Mock Bank (`internal/payment/mockbank/server.go`, port `:8090`)
Endpoint simulator bank **tidak** memakai `Envelope` (mengembalikan objek datar langsung):

| Method & Path | Auth | Fungsi |
|---|---|---|
| `GET /healthz` | Public | Liveness (memakai `Envelope`: `{"data":{"status":"ok"},"error":null}`) |
| `POST /v1/transfers` | `Authorization: Bearer <BANK_API_KEY>` + `Idempotency-Key` | Buat transfer (`201 Created` / replay `200 OK`; perilaku sesuai suffix rekening `111`/`222`/`333`/`444`) |
| `GET /v1/transfers/:reference_id` | `Authorization: Bearer <BANK_API_KEY>` | Inquiry status transfer (`PENDING` / `PAID` / `FAILED`) |
| `GET /v1/_debug/transfers` | Public | Daftar transfer di memori mockbank (`{transfers, count}`) |
| `POST /v1/_debug/reset` | Public | Reset seluruh state memori mockbank (`{status: "reset"}`) |
