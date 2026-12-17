# Alur Integrasi End-to-End Frontend

Urutan pemanggilan REST API untuk seluruh skenario utama aplikasi frontend, lengkap dengan penanganan `SUBMITTED`/`REJECTED`, polling pembayaran, edge cases, dan item `[TODO/INCOMPLETE]`.

---

## Flow 1: Autentikasi & Role Routing (`PUBLIC` / `ADMIN` / `AUDITOR`)

1. Saat app bootstrap, cek token JWT yang tersimpan beserta `expires_at` (atau decode claim `exp`). Jika belum ada atau sudah expired, perlakukan sesi sebagai `PUBLIC`.
2. Jika user masuk ke halaman login, panggil `POST /api/v1/auth/login` dengan `{username, password}`.
3. Simpan `data.token`, `data.role`, dan `data.expires_at`.
4. Pasang header `Authorization: Bearer <token>` pada setiap request.
5. **Re-fetch data setelah login:** Endpoint dengan `OptionalAuth` (`GET /projects`, `/projects/:id`, `/projects/:id/payments`, `/payments/:payment_id`, `/explorer/*`) mengembalikan `account_number` unmasked hanya jika request membawa JWT valid. Setelah login/logout, invalidate cache query frontend agar data ter-refresh.
6. **Penanganan Error Auth:**
   - `401 ERR_UNAUTHORIZED` → hapus token lokal dan arahkan ke halaman login.
   - `403 ERR_FORBIDDEN` → tampilkan halaman/pesan akses ditolak (mis. `AUDITOR` mencoba membuka form buat proyek atau pencairan; `ADMIN` mencoba freeze proyek).

---

## Flow 2: Siklus Hidup Proyek & Pencairan Dana (`ADMIN`)

Urutan wajib dari pembuatan proyek hingga transfer bank selesai (`PAID`):

1. **Buat Proyek:**
   - Panggil `POST /api/v1/projects?wait=true` dengan data proyek, `contractor`, dan `milestones` (`seq: 1..N`).
   - Pastikan `sum(milestones.amount) <= budget_ceiling` dan `required_progress` naik/sama secara monoton (`0..100`).
   - Simpan `data.project_id` dari respons.
   - Jika `data.status === "SUBMITTED"`, poll `GET /api/v1/explorer/tx/{tx_hash}` setiap 500–1000 ms hingga `status === "COMMITTED"` (lalu periksa `receipt.status`).
   - Jika `data.status === "REJECTED"`, tampilkan `data.reasons` ke user.

2. **Upload Dokumen Persyaratan Termin:**
   - Untuk setiap `doc_type` di `milestone.required_doc_types` (default `INVOICE`, `PROGRESS_REPORT`, `PROGRESS_PHOTO`, plus `BAST` pada termin terakhir), panggil `POST /api/v1/projects/{id}/documents?wait=true` (`multipart/form-data`).
   - Simpan setiap `data.sha256` yang dikembalikan (atau ambil ulang lewat `GET /api/v1/projects/{id}/documents`).
   - Validasi client-side sebelum upload: hanya PDF/JPEG/PNG dan ukuran `<= MAX_UPLOAD_MB` (10 MB).

3. **Update Progress Fisik Milestone:**
   - Panggil `POST /api/v1/projects/{id}/milestones/{mid}/progress?wait=true` dengan `progress >= milestone.required_progress`.
   - Ingat: `progress` tidak boleh lebih kecil dari nilai saat ini (`ERR_PROGRESS_REGRESSION`).

4. **Dry-Run Simulasi Pencairan (Disarankan sebelum Submit):**
   - Panggil `POST /api/v1/projects/{id}/disbursements/simulate` dengan payload pencairan (`milestone_id`, `amount`, `invoice_number`, `beneficiary`, `document_hashes`).
   - Jika `data.would_accept === false`, tampilkan daftar `data.reasons` (`R00–R13`) dan blokir tombol submit agar user tidak mengirim transaksi yang pasti ditolak on-chain.

5. **Ajukan Pencairan (`Idempotency-Key` Wajib):**
   - Generate UUID unik (mis. `crypto.randomUUID()`) **sekali per niat pengajuan** di form state.
   - Panggil `POST /api/v1/projects/{id}/disbursements?wait=true` dengan header `Idempotency-Key: <uuid>`.
   - **Aturan Retry:** Jika terjadi timeout jaringan atau `5xx`, ulangi request menggunakan **`Idempotency-Key` dan body yang identik**. Jangan pernah mengganti body sambil memakai key yang sama (`409 ERR_IDEMPOTENCY_CONFLICT`).
   - Periksa `data.status`:
     - `"REJECTED"` → tampilkan `data.reasons`. Pengajuan baru wajib menggunakan `Idempotency-Key` baru.
     - `"SUBMITTED"` → simpan `data.payment_id` dan lanjut ke langkah 6.
     - `"AUTHORIZED"` → lanjut ke langkah 6.

6. **Polling Status Pembayaran hingga Terminal (`PAID` / `FAILED`):**
   - Poll `GET /api/v1/payments/{payment_id}` setiap 1–2 detik selama `status` masih `"SUBMITTED"`, `"AUTHORIZED"`, `"PENDING"`, atau `"UNKNOWN"`.
   - Hentikan polling saat:
     - `status === "PAID"` → tampilkan `bank_reference`, `bank_message`, dan timeline `history`.
     - `status === "FAILED"` → `project.committed` otomatis dikembalikan dan `milestone.active_payment_id` kembali `""`; user dapat mengajukan ulang pencairan dengan `Idempotency-Key` baru.
     - `status === "REJECTED"` → transaksi ditolak smart contract; tampilkan `reasons`.

---

## Flow 3: Audit Trail & Pembekuan Proyek (`AUDITOR`)

1. **Tinjau Riwayat & Penolakan:**
   - Panggil `GET /api/v1/audit/projects/{id}/trail` untuk melihat seluruh transaksi proyek (termasuk yang `REJECTED` dan seluruh `PAYMENT_STATUS_RECORDED`), **unmasked**.
   - Panggil `GET /api/v1/audit/rejections?project_id={id}` (atau tanpa `project_id` untuk global) untuk dashboard anomali/penolakan.
2. **Unduh Dokumen Asli:**
   - Panggil `GET /api/v1/documents/{sha256}` dengan header `Authorization: Bearer <token>` sebagai `responseType: "blob"` / `arrayBuffer()`, lalu trigger download sesuai filename di header `Content-Disposition`.
3. **Freeze / Unfreeze Proyek:**
   - Panggil `POST /api/v1/projects/{id}/freeze?wait=true` dengan `{"reason": "..."}`.
   - Dampak saat `frozen === true`: pengajuan disbursement baru ditolak (`ERR_PROJECT_FROZEN`), update progress ditolak (`ERR_PROJECT_FROZEN`), dan payment yang sudah `AUTHORIZED` ditahan worker (tidak dikirim ke bank) sampai `POST /api/v1/projects/{id}/unfreeze?wait=true` dijalankan.

---

## Flow 4: Transparansi Publik, QR Code & Laporan Warga (`PUBLIC`)

1. **QR Code Proyek:**
   - Tampilkan QR via `<img src="/api/v1/projects/{id}/qr.png" />`. QR tersebut berisi URL `<PUBLIC_BASE_URL>/api/v1/public/projects/{id}`.
2. **Halaman Publik Proyek (Target QR):**
   - Panggil `GET /api/v1/public/projects/{id}` (rekening contractor selalu dimasking).
   - Endpoint ini mengembalikan `project`, `total_reports`, dan max 10 `recent_reports`.
   - Untuk melihat seluruh laporan berpaginasi, panggil `GET /api/v1/projects/{id}/reports?limit=20&offset=0`.
3. **Kirim Laporan Warga:**
   - Kumpulkan `FormData`: `project_id`, `category` (`QUALITY|DELAY|FRAUD|OTHER`), `description`, `contact` (opsional), dan `photo` (opsional, **hanya JPEG/PNG**, maks 10 MB).
   - Kirim ke `POST /api/v1/reports?wait=true`.
   - **Perhatian Status HTTP:** Sukses mengembalikan **`201 Created`** (bukan `200`/`202`), dengan `data.status` bernilai `"ACCEPTED"`, `"REJECTED"`, atau `"SUBMITTED"`.
   - Tangani `429 ERR_RATE_LIMITED` dengan pesan cooldown yang jelas (batas default 5 laporan/menit per IP).
   - Jangan menampilkan/menyimpan `contact` di state publik; backend juga tidak pernah mengembalikannya.

---

## Flow 5: Verifikasi Keaslian Dokumen Publik (`PUBLIC`)

1. User memilih atau drag-and-drop file ke form verifikasi.
2. Kirim `FormData` (`file`) ke `POST /api/v1/documents/verify`.
3. Jika `200 OK`:
   - `data.registered === true` → tampilkan tanda terverifikasi beserta `sha256`, `project_id`, `milestone_id`, `doc_type`, `block_height`, dan link ke detail transaksi `/api/v1/explorer/tx/{tx_hash}`.
   - `data.registered === false` → tampilkan `sha256` yang dihitung server dan status bahwa dokumen tidak terdaftar on-chain.

---

## Flow 6: Blockchain Explorer & Verifikasi Integritas (`PUBLIC`)

1. **Monitor Kesehatan Jaringan:**
   - Panggil `GET /api/v1/explorer/nodes` untuk status tiap node (`online`, `height`, `head_hash`, `leader`, `fork_detected`).
   - Panggil `GET /api/v1/explorer/validators` untuk menampilkan daftar validator aktif, `quorum`, `slot_leader`, serta antrean `applications` & `votes`.
2. **Telusuri Block & Transaksi:**
   - Panggil `GET /api/v1/explorer/blocks?limit=20&offset=0` (terbaru-dulu).
   - Klik block → `GET /api/v1/explorer/blocks/{height}`.
   - Klik tx → `GET /api/v1/explorer/tx/{hash}`.
3. **Audit Verifikasi Kriptografi Langsung dari Store:**
   - Panggil `GET /api/v1/explorer/verify?node={node_id}` (mis. `node1`, `node2`, `node3`).
   - Jika `data.valid === false`, sorot `data.first_invalid_height` dan `data.error`.

---

## 7. Ringkasan Edge Cases, Batasan Validasi & `[TODO/INCOMPLETE]`

- **CORS Origin Allowlist:** `api-gateway` secara default hanya mengizinkan `Origin: http://localhost:3000` (`CORS_ALLOWED_ORIGINS`). Jika frontend berjalan di origin/port lain, tambahkan ke `CORS_ALLOWED_ORIGINS` atau gunakan proxy same-origin.
- **Tidak ada Endpoint Register / Refresh / Logout / Me `[TODO/INCOMPLETE]`:** Manajemen user hanya via `SEED_USERS` saat startup `api`. Jika `expires_at` terlewati atau muncul `401`, paksa login ulang.
- **Tidak ada Endpoint Mutasi Validator di REST API Gateway `[TODO/INCOMPLETE]`:** `GET /api/v1/explorer/validators` bersifat read-only. Pendaftaran (`apply`) dan voting (`vote`) validator hanya tersedia di API internal node (`/internal/validators/*`).
- **Parsial Failure pada `POST /api/v1/reports` `[TODO/INCOMPLETE]`:** Handler menyimpan baris ke tabel `citizen_reports` PostgreSQL *sebelum* mengirim tx ke node. Jika pengiriman tx gagal (mis. `503 ERR_LEADER_UNAVAILABLE`), baris tetap tersimpan di DB off-chain dengan `tx_hash = null` dan muncul pada `GET /projects/:id/reports` maupun `recent_reports` tanpa bukti on-chain.
- **Perbedaan Bentuk Objek Laporan Publik:**
  - `GET /api/v1/public/projects/:id` → `recent_reports[]` memakai field `id`, serta `photo_sha256: string | null` dan `tx_hash: string | null`.
  - `GET /api/v1/projects/:id/reports` → `items[]` memakai field `report_id`, serta `photo_sha256` & `tx_hash` dihilangkan jika kosong (`omitempty`), dan **tidak** memiliki field `total`.
- **Dokumen dengan `sha256` Identik di Proyek Sama:** Tidak bisa didaftarkan dua kali di proyek yang sama (`ERR_DUPLICATE_DOCUMENT`). Namun `POST /projects/:id/documents` menulis file & upsert DB *sebelum* submit tx; penolakan on-chain tetap terjadi sebagai `200 OK` `status: "REJECTED"`.
- **Urutan Termin Ketat (`R08`):** Termin `seq: 2` tidak dapat dicairkan sebelum termin `seq: 1` berstatus **`PAID`** (status `AUTHORIZED` atau `PENDING` pada termin 1 belum cukup).
- **Keterkaitan Dokumen & Milestone (`R11`):** Dokumen yang diupload dengan `milestone_id: "M1"` tidak dapat dipakai untuk memenuhi syarat dokumen pencairan `milestone_id: "M2"` (`ERR_DOCUMENT_UNKNOWN`).
- **Non-JSON Responses:** Jangan mem-parse `GET /projects/:id/qr.png` atau `GET /documents/:sha256` sebagai JSON saat status `200 OK`; hanya parse JSON jika `status >= 400`.
