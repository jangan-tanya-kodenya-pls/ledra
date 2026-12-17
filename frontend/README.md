# Frontend: Jejak Anggaran

Antarmuka web untuk blockchain pencatatan & pencairan anggaran (`../blockchain`).
Stack: **Next.js 16 (App Router, Cache Components)**, **Tailwind CSS v4**, **Font Awesome**.

## Menjalankan

```bash
# 1. Jalankan backend (dari folder blockchain/)
docker compose up -d --build

# 2. Jalankan frontend
cd frontend
cp .env.example .env.local   # API_URL=http://localhost:8080
npm install
npm run dev                  # http://localhost:3000
```

`API_URL` dibaca oleh `next.config.ts` dan diteruskan ke client sebagai `NEXT_PUBLIC_API_URL`.
Browser memanggil endpoint REST API langsung ke `API_URL` (tanpa proxy/rewrite di server Next.js).
Untuk `next build` / `next start`, set `API_URL` **saat build** agar nilainya ikut dibundel.

### Produksi (Docker Compose + HTTPS Let's Encrypt)

Stack Docker production menjalankan Next.js (`frontend`), reverse proxy `nginx` (HTTP-01 challenge + terminasi TLS), dan daemon auto-renewal `certbot`.

1. Pastikan DNS `A`/`AAAA` record untuk `DOMAIN` sudah mengarah ke IP publik server dan port `80`/`443` terbuka di firewall.
2. Salin env dan sesuaikan variabel produksi:

```bash
cd frontend
cp .env.example .env         # isi DOMAIN, CERTBOT_EMAIL, dan API_URL (https://...)
```

3. Terbitkan sertifikat Let's Encrypt pertama kali dan jalankan seluruh stack:

```bash
./scripts/init-letsencrypt.sh
```

- Skrip di atas otomatis menyalakan `frontend` + `nginx` dalam mode HTTP sementara, meminta sertifikat via webroot (`/.well-known/acme-challenge/`), beralih ke konfigurasi HTTPS (redirect HTTP → HTTPS `301`), lalu menyalakan container `certbot` yang memeriksa perpanjangan sertifikat setiap 12 jam (`nginx` me-reload setiap 6 jam).
- Untuk uji coba tanpa terkena rate limit Let's Encrypt, set `CERTBOT_STAGING=1` di `.env` terlebih dahulu.
- Untuk update build aplikasi setelah sertifikat aktif, jalankan `docker compose up -d --build`.
- `API_URL` harus berupa URL yang **dapat diakses langsung oleh browser pengguna** (gunakan `https://...` saat frontend berjalan di HTTPS agar tidak terblokir *mixed content*), bukan hostname internal jaringan Docker seperti `http://api:8080`. Setiap perubahan `API_URL` memerlukan rebuild (`docker compose up -d --build`).
- Pastikan `CORS_ALLOWED_ORIGINS` pada backend Go mencakup `https://<DOMAIN>`.

### QR code proyek

QR dari backend berisi `PUBLIC_BASE_URL/api/v1/public/projects/{id}`. Set `PUBLIC_BASE_URL` di
`blockchain/deployments/env/api.env` ke URL frontend (mis. `http://<ip-lan>:3000`). Saat QR dipindai
dari ponsel (header `Accept: text/html`), frontend mengalihkannya ke halaman warga `/p/{id}`.
Panggilan API biasa tetap menerima JSON.

## Halaman

| Route | Akses | Isi |
|---|---|---|
| `/` | Publik | Ringkasan, ledger live, proyek terbaru, status validator |
| `/projects` | Publik | Daftar proyek (cari, filter, kartu/tabel) |
| `/projects/new` | ADMIN | Form proyek + termin + kontraktor |
| `/projects/[id]` | Publik / petugas | Pagu & serapan, termin, dokumen, pembayaran, laporan warga, audit trail. ADMIN: progres, unggah dokumen, simulasi & ajukan pencairan (checklist R00–R13). AUDITOR: bekukan/buka |
| `/payments/[id]` | Publik | Pipeline status & riwayat `PAYMENT_STATUS_RECORDED` (polling otomatis) |
| `/explorer` | Publik | Cari block/tx, status node + verifikasi chain, validator set, daftar block live |
| `/explorer/blocks/[height]`, `/explorer/tx/[hash]` | Publik | Detail block, tanda tangan, transaksi & receipt |
| `/verify` | Publik | Verifikasi dokumen (SHA-256 dihitung di browser + dicocokkan on-chain) |
| `/report` | Publik | Laporan warga (multipart, foto opsional) |
| `/p/[id]` | Publik | Halaman warga mobile-first (target QR) |
| `/audit` | ADMIN, AUDITOR | Penolakan smart contract + statistik kode pelanggaran |
| `/login` | — | Login petugas (akun demo `admin/admin123`, `auditor/auditor123`) |

Request tanpa login otomatis menerima nomor rekening yang dimasking. Setelah login, token JWT
disimpan di `localStorage` dan data di-fetch ulang tanpa masking.

## Struktur

```
src/
  app/                 route (page.tsx tipis + komponen view client)
  components/
    ui/                primitives (Button, Card, Badge, Field…), Modal, FileDrop, StatusBadge
    project/           ProjectCard, panel tab, modal aksi (progres, dokumen, pencairan, freeze, QR)
    explorer/          NodeGrid, BlockRow, TxTimeline
    providers/         AuthProvider (JWT), ToastProvider
  hooks/useApi.ts      fetch + polling (stale-while-revalidate), useNow, useHashedFile
  lib/                 api client, tipe respons, label & kode error (ID), formatter
```
