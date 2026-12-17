# Model Keamanan & Batas Kepercayaan

> Kembali ke [Index Dokumentasi](README.md).

## 1. Model Kepercayaan (Trust Boundaries)

Sistem ini adalah **permissioned blockchain** yang beroperasi pada jaringan privat antar instansi / auditor.

1. **Identitas Terdaftar di `genesis.json` & Governance On-Chain:**
   - **Validator (awal: `node1`, `node2`, `node3`):** satu-satunya entitas yang berhak menandatangani vote block (Ed25519). Validator baru dapat langsung bergabung via `VALIDATOR_JOIN_REQUESTED` (berlaku mulai blok berikutnya), dan dapat dikeluarkan oleh mayoritas validator aktif via `VALIDATOR_VOTE` (`REMOVE`). Kuorum mayoritas `⌊N/2⌋ + 1` wajib dipenuhi sebelum block dapat di-commit.
   - **Catatan Risiko Open Validator Join:** Karena pendaftaran validator tidak memerlukan voting persetujuan, pihak yang mengetahui `NODE_API_KEY` (atau siapa pun jika `P2P_PUBLIC=true`) dapat menambahkan validator baru dan memengaruhi kuorum `⌊N/2⌋ + 1`. Pastikan `NODE_API_KEY` dirahasiakan dan `P2P_PUBLIC=false` di produksi kecuali memang diinginkan jaringan terbuka penuh.
   - **Signer Transaksi (`api-gateway`, `payment-orchestrator`):** hanya boleh menandatangani tipe transaksi yang secara eksplisit tercantum pada `allowed_tx_types` masing-masing di `genesis.json`. Upaya lintas-tipe (misal `payment-orchestrator` mengajukan `DISBURSEMENT_REQUESTED` atau `api-gateway` memalsukan `PAYMENT_STATUS_RECORDED`) langsung ditolak pada validasi stateless (`ERR_SIGNER_NOT_ALLOWED`).
2. **Batas Autentikasi Internal vs Eksternal:**
   - **API Publik/Admin/Auditor (`:8080`):** autentikasi menggunakan JWT HS256 (secret minimal 32 karakter) dan password tersimpan dengan hash `bcrypt`. Role `ADMIN` dan `AUDITOR` dipisahkan secara tegas oleh middleware (misal `ADMIN` tidak dapat memanggil `/freeze` → `403`, `AUDITOR` tidak dapat membuat proyek atau mengajukan pencairan → `403`).
   - **API Internal Node (`/internal/*`):** seluruh endpoint selain `/healthz` dan `/readyz` dilindungi header `X-Node-Key` dengan perbandingan waktu konstan (`crypto/subtle.ConstantTimeCompare`).
   - **Mock Bank (`/v1/*`):** dilindungi `Authorization: Bearer <BANK_API_KEY>` dengan perbandingan waktu konstan.

---

## 2. Integritas Ledger & Anti-Tampering

- **Hash & Tanda Tangan Deterministik:** setiap transaksi di-hash atas field terstruktur + canonical JSON payload lalu ditandatangani Ed25519. Block mengikat `prev_hash`, `tx_root`, dan `receipt_root` (hasil eksekusi smart contract).
- **Penyimpanan Append-Only (`filestore` / `postgres`):**
  - Mode `filestore` (`BLOCKS_DIR`, default Compose) menulis frame binary `[NCHN][len][JSON]` secara append-only ke `nc*.dat`.
  - Mode PostgreSQL (`DATABASE_URL`) menyimpan raw block utuh sebagai `BYTEA` agar PostgreSQL tidak mengubah urutan key JSON atau spasi, dengan trigger `BEFORE UPDATE OR DELETE` dan `BEFORE TRUNCATE` yang menolak modifikasi di level database.
- **Verifikasi Langsung dari Store:** endpoint `GET /api/v1/explorer/verify?node=<id>` membaca ulang seluruh block dari height 0 langsung dari `BlockStore` (`filestore` atau PostgreSQL, bukan cache memori), menghitung ulang seluruh hash, memverifikasi tanda tangan transaksi & kuorum, serta mengeksekusi ulang smart contract dan governance dari awal.
- **Fail-Closed saat Startup:** apabila data block sebuah node diubah paksa, node tersebut akan mendeteksi ketidakcocokan saat replay startup dan menolak berjalan dengan menyebutkan height yang rusak.

---

## 3. Proteksi Privasi, Upload, dan Penyalahgunaan

- **Masking Publik:** request tanpa JWT otomatis memasking setiap field `account_number` menjadi `******7000` (termasuk di dalam payload JSON pada endpoint explorer).
- **Perlindungan PII Warga:** field `contact` pada laporan warga hanya disimpan di database off-chain API, tidak pernah ditulis ke payload blockchain, tidak pernah dicetak di log, dan tidak pernah dikembalikan oleh endpoint API mana pun.
- **Kerahasiaan di Log:** private key, JWT secret/token, password, dan kontak pelapor tidak pernah ditulis ke structured JSON log (`log/slog`).
- **Keamanan Upload File:**
  - Ukuran dibatasi ketat dengan `io.LimitReader` (`MAX_UPLOAD_MB` → `413 ERR_FILE_TOO_LARGE`).
  - Tipe konten diverifikasi lewat byte sniffing `http.DetectContentType` (hanya `application/pdf`, `image/jpeg`, `image/png` → selain itu `415 ERR_UNSUPPORTED_MEDIA`).
  - Penyimpanan content-addressed (`UPLOAD_DIR/<sha256>`) menggunakan `os.OpenRoot` dan validasi hash 64 karakter hex untuk mencegah path traversal.
- **Rate Limiting:** endpoint publik `POST /api/v1/reports` dibatasi per IP (`CITIZEN_RATE_PER_MIN`, default 5/menit) menggunakan token bucket `golang.org/x/time/rate` (`429 ERR_RATE_LIMITED`).
- **Idempotency Pembayaran:**
  - Di API: header `Idempotency-Key` wajib pada pengajuan pencairan; key sama + body berbeda mengembalikan `409 ERR_IDEMPOTENCY_CONFLICT`.
  - Di Orchestrator → Bank: `Idempotency-Key` selalu sama dengan `payment_id` (tx hash `DISBURSEMENT_REQUESTED`). Timeout bank dicatat sebagai `UNKNOWN` dan direkonsiliasi lewat `Inquiry`, tidak pernah dianggap `FAILED` dan tidak pernah membuat key baru.

---

## 4. Known Limitations & Hardening Produksi

Keterbatasan prototype MVP saat ini:
- **Key Dev di Repository:** `deployments/genesis.json` dan `deployments/env/*.env` berisi kunci pengembangan deterministik agar `docker compose up` langsung berjalan. Untuk produksi, wajib regenerasi kunci acak (`cmd/keygen` tanpa `-deterministic`) dan simpan di KMS/Vault/Secret Manager.
- **Tanpa TLS/mTLS Antar Node:** komunikasi lokal Docker Compose menggunakan HTTP polos. Di produksi wajib mengaktifkan mTLS antar node, API, worker, dan bank.
- **CFT, bukan BFT:** leader bergiliran dan lock satu-vote-per-height mencegah dua blok final di height yang sama selama validator jujur (crash-fault). Protokol ini belum tahan validator jahat (Byzantine): validator yang sengaja vote ganda bisa memicu fork. Bila voting gagal berulang kali dan setiap lock jatuh ke blok yang berbeda, chain bisa macet di satu height (dibutuhkan protokol penuh seperti Tendermint).
- **Delegated Signing:** `api-gateway` menandatangani transaksi atas nama admin/auditor. Untuk non-repudiation penuh per individu, tanda tangan Ed25519 perlu dipindahkan ke client/HSM masing-masing user.
- **CORS & Manajemen Sesi `[TODO/INCOMPLETE]`:** `api-gateway` mengizinkan CORS berdasarkan allowlist `CORS_ALLOWED_ORIGINS` (default `http://localhost:3000`; pastikan diperketat dengan origin domain produksi saat deploy), dan belum tersedia endpoint registrasi user, refresh token, atau logout/revocation JWT.
- **Fork & Recovery:** fork dideteksi namun memerlukan intervensi operator; pemulihan node korup dari peer belum otomatis.
