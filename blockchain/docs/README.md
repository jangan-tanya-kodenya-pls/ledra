# Dokumentasi Integrasi & Referensi API — Golang Blockchain

Peta navigasi utama untuk AI agent dan developer frontend yang membangun integrasi ke REST API Gateway (`:8080`). Seluruh dokumen di folder ini disinkronkan langsung dengan source code aktual di `internal/`.

---

## Quick Facts (Untuk AI Frontend)

| Aspek | Nilai / Aturan Aktual |
|---|---|
| **Base URL** | `http://localhost:8080` (prefix API: `/api/v1`; health probe di root `/healthz`, `/readyz`) |
| **Jenis Blockchain** | **Custom Go Permissioned Blockchain** (PoA rotating-proposer, Ed25519, smart contract native Go). **Bukan EVM/Solidity** — tidak ada MetaMask, SIWE, wallet provider, ABI, atau RPC JSON-RPC |
| **Autentikasi** | `Authorization: Bearer <JWT>` (HS256 dari `POST /api/v1/auth/login`). Backend `api-gateway` menandatangani seluruh transaksi on-chain atas nama user |
| **Role** | `PUBLIC` (tanpa token), `ADMIN`, `AUDITOR` |
| **Format Envelope** | JSON konsisten: `{"data": <T>, "error": null}` atau `{"data": null, "error": {"code": "...", "message": "...", "details": ...}}` (kecuali download file & QR PNG) |
| **CORS** | Aktif di `api-gateway` melalui `CORS_ALLOWED_ORIGINS` (default: `http://localhost:3000`). Mendukung `GET, POST, PUT, PATCH, DELETE, OPTIONS` dan header `Authorization, Content-Type, Idempotency-Key, X-Request-ID` |
| **Nominal Uang** | Integer Rupiah (`int64` / `number`), tanpa float atau desimal |
| **Commit Mode (`?wait=true`)** | Endpoint mutasi on-chain mendukung `?wait=true` (polling 200 ms, maks `TX_WAIT_TIMEOUT_MS` = 10000 ms). Tanpa `?wait=true` atau timeout → `202 Accepted` (`status: "SUBMITTED"`). **Pengecualian:** `POST /api/v1/reports` selalu mengembalikan `201 Created` |
| **Penolakan Smart Contract** | Bukan HTTP error. Tetap mengembalikan `200 OK` (atau `201 Created` pada `/reports`) dengan `status: "REJECTED"` dan `reasons: string[]` |
| **Masking Publik** | Tanpa JWT valid, field `account_number` otomatis dimasking menjadi `******7000` di endpoint project, payment, dan explorer (`OptionalAuth`), serta selalu dimasking pada `/api/v1/public/projects/:id` |

---

## Peta File di `docs/`

| File | Kapan AI Frontend Harus Membaca | Ringkasan Isi |
|---|---|---|
| [setup-and-auth.md](setup-and-auth.md) | **Pertama kali** sebelum setup client HTTP / auth | Base URL, port service, env variables, konfigurasi CORS, header standar, format envelope, JWT HS256, masking publik, dan katalog HTTP error codes |
| [api.md](api.md) | Saat mengimplementasikan endpoint / service layer | Referensi lengkap **29 endpoint REST API** (params, request/response JSON valid untuk sukses & semua error) + ringkasan endpoint internal node & mock bank |
| [types.ts](types.ts) | Saat membuat TypeScript API client & state types | Definisi `interface` & `type` siap salin yang 100% cocok dengan struct Go request/response |
| [blockchain.md](blockchain.md) | Saat menangani status tx, receipt codes, atau testing bank | Identitas genesis, 11 tipe transaksi, aturan validasi smart contract (`R00–R13`), state machine payment, dan suffix rekening mock bank (`...111`–`...444`) |
| [flows.md](flows.md) | Saat merangkai UI flow & error/edge-case handling | Urutan pemanggilan API E2E (Auth, Pencairan, Audit & Freeze, QR & Laporan Warga, Verifikasi Dokumen, Explorer) + daftar edge cases & `[TODO/INCOMPLETE]` |
| [UI_UX_WEBSITE.md](UI_UX_WEBSITE.md) | Saat merancang atau me-remake UI/UX frontend | Prompt siap eksekusi anti-AI-slop, design system (`Lexend`/`Source Sans 3`/`IBM Plex Mono`), visualisasi live block ala `mempool.space`, kamus bahasa awam warga, dan pemetaan 29 endpoint |
| [architecture.md](architecture.md) | Jika butuh konteks arsitektur backend | Topologi runtime, diagram sequence pencairan, PoA rotating-proposer, dan storage append-only |
| [deploy-production.md](deploy-production.md) | Saat men-deploy stack ke server produksi | Panduan Docker production (`Dockerfile.prod`, `docker-compose.prod.yml`), Nginx HTTPS (`80`/`443`) + Certbot, serta `scripts/init-prod.sh` & `scripts/init-certbot.sh` |
| [security.md](security.md) | Jika butuh batas kepercayaan & security model | Trust boundaries, validasi upload, rate limiting, privasi PII, dan known limitations |
| [join-network.md](join-network.md) | Hanya untuk operator node (bukan frontend) | Panduan menjalankan node observer / mendaftar sebagai validator baru |

---

## Indeks Endpoint REST API (29 Endpoint)

| Modul | Method | Path | Auth / Role | Ringkasan |
|---|---|---|---|---|
| **Health** | `GET` | `/healthz` | Public | Liveness check (`{"status": "ok"}`) |
| **Health** | `GET` | `/readyz` | Public | Readiness check DB API & min. 1 node blockchain |
| **Auth** | `POST` | `/api/v1/auth/login` | Public | Login username/password, hasilkan HS256 JWT |
| **Projects** | `POST` | `/api/v1/projects` | `ADMIN` | Buat proyek & milestone baru (`PROJECT_CREATED`) |
| **Projects** | `GET` | `/api/v1/projects` | Public (Optional Auth) | Daftar proyek berpaginasi (`?limit=&offset=`) |
| **Projects** | `GET` | `/api/v1/projects/:id` | Public (Optional Auth) | Detail proyek, pagu, committed, paid, remaining, milestone |
| **Projects** | `POST` | `/api/v1/projects/:id/milestones/:mid/progress` | `ADMIN` | Update progress fisik milestone (`MILESTONE_PROGRESS_UPDATED`) |
| **Projects** | `POST` | `/api/v1/projects/:id/freeze` | `AUDITOR` | Bekukan proyek (`PROJECT_FROZEN`) |
| **Projects** | `POST` | `/api/v1/projects/:id/unfreeze` | `AUDITOR` | Buka pembekuan proyek (`PROJECT_UNFROZEN`) |
| **Projects** | `GET` | `/api/v1/projects/:id/qr.png` | Public | Render QR code PNG (`image/png`) menuju ringkasan publik |
| **Projects** | `GET` | `/api/v1/public/projects/:id` | Public (Masked) | Ringkasan proyek publik + max 10 laporan warga terbaru |
| **Documents** | `POST` | `/api/v1/projects/:id/documents` | `ADMIN` | Upload PDF/JPEG/PNG (multipart) & registrasi SHA-256 on-chain |
| **Documents** | `GET` | `/api/v1/projects/:id/documents` | Public | Daftar metadata dokumen terdaftar milik proyek |
| **Documents** | `GET` | `/api/v1/documents/:sha256` | `ADMIN`, `AUDITOR` | Unduh file dokumen asli (binary + `Content-Disposition`) |
| **Documents** | `POST` | `/api/v1/documents/verify` | Public | Verifikasi integritas file terhadap hash on-chain |
| **Disbursements** | `POST` | `/api/v1/projects/:id/disbursements` | `ADMIN` | Ajukan pencairan termin (wajib header `Idempotency-Key`) |
| **Disbursements** | `POST` | `/api/v1/projects/:id/disbursements/simulate` | `ADMIN` | Dry-run validasi smart contract tanpa membuat transaksi |
| **Disbursements** | `GET` | `/api/v1/projects/:id/payments` | Public (Optional Auth) | Daftar pembayaran proyek (filter opsional `?status=`) |
| **Disbursements** | `GET` | `/api/v1/payments/:payment_id` | Public (Optional Auth) | Detail & riwayat transisi pembayaran (atau status `SUBMITTED`/`REJECTED`) |
| **Reports** | `POST` | `/api/v1/reports` | Public (Rate-limited) | Kirim laporan warga (multipart + foto JPEG/PNG opsional) |
| **Reports** | `GET` | `/api/v1/projects/:id/reports` | Public | Daftar laporan warga proyek tanpa PII `contact` (`?limit=&offset=`) |
| **Explorer** | `GET` | `/api/v1/explorer/blocks` | Public (Optional Auth) | Daftar block terbaru-dulu (`?limit=&offset=`) |
| **Explorer** | `GET` | `/api/v1/explorer/blocks/:height` | Public (Optional Auth) | Detail block, transaksi, receipt, dan vote signatures |
| **Explorer** | `GET` | `/api/v1/explorer/tx/:hash` | Public (Optional Auth) | Detail transaksi (`PENDING` atau `COMMITTED`) beserta receipt |
| **Explorer** | `GET` | `/api/v1/explorer/verify` | Public | Verifikasi kriptografi penuh dari BlockStore (`?node=`) |
| **Explorer** | `GET` | `/api/v1/explorer/nodes` | Public | Status online, height, head hash, leader, fork tiap node |
| **Explorer** | `GET` | `/api/v1/explorer/validators` | Public | Validator set on-chain, quorum, applications, votes, `slot_leader` |
| **Audit** | `GET` | `/api/v1/audit/projects/:id/trail` | `ADMIN`, `AUDITOR` | Seluruh transaksi proyek (termasuk `REJECTED`), unmasked |
| **Audit** | `GET` | `/api/v1/audit/rejections` | `ADMIN`, `AUDITOR` | Daftar seluruh transaksi `REJECTED` (opsional `?project_id=`), unmasked |
