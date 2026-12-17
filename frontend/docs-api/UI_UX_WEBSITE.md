# Prompt Remake UI/UX Website — Portal Transparansi Anggaran Publik Berbasis Blockchain

> **Cara Menggunakan Dokumen Ini:** Salin seluruh instruksi di bawah ini (atau arahkan AI coding agent untuk membaca file ini bersama `docs/README.md`, `docs/api.md`, `docs/types.ts`, `docs/blockchain.md`, `docs/flows.md`, dan `docs/setup-and-auth.md`) sebelum menulis atau merombak kode frontend.

---

## Bagian 1: Peran AI, Konteks Proyek & Dokumen Wajib

Anda adalah **Principal Civic-Tech Product Designer & Frontend Engineer**. Tugas Anda adalah membangun ulang (remake) tampilan dan arsitektur UI/UX aplikasi web untuk **Portal Pencatatan & Pencairan Anggaran Pemerintah Berbasis Permissioned Blockchain**.

### Konteks Teknis Aktual Proyek
- **Backend API Gateway:** Berjalan di `http://localhost:8080` dengan prefix `/api/v1` (plus `/healthz` dan `/readyz`).
- **CORS:** Aktif melalui `CORS_ALLOWED_ORIGINS` (default mengizinkan `http://localhost:3000`). Jika frontend berjalan di port lain, gunakan dev proxy atau tambahkan origin ke env backend.
- **Model Blockchain (WAJIB DIPAHAMI):** Sistem ini adalah **custom Go permissioned blockchain** (Proof-of-Authority *rotating-proposer* + kuorum mayoritas `⌊N/2⌋ + 1` + smart contract native Go). **Bukan jaringan EVM/Solidity** — tidak ada MetaMask, WalletConnect, SIWE, ABI, gas fee, atau JSON-RPC di browser.
- **Autentikasi & Role:**
  - `PUBLIC` (tanpa login): melihat transparansi proyek (nomor rekening kontraktor dimasking `******7000`), verifikasi dokumen publik, QR proyek, kirim & baca laporan warga, dan live blockchain explorer.
  - `ADMIN` (JWT HS256 via `POST /api/v1/auth/login`): membuat proyek, unggah dokumen persyaratan, memperbarui progress fisik termin, simulasi & mengajukan pencairan dana (`Idempotency-Key`).
  - `AUDITOR` (JWT HS256): memeriksa audit trail penuh (unmasked), daftar penolakan smart contract, mengunduh dokumen asli, serta membekukan (`freeze`) / membuka pembekuan (`unfreeze`) proyek.

### File Referensi Kontrak (Baca Sebelum Mengkode)
1. `docs/README.md` — Peta navigasi & quick facts.
2. `docs/setup-and-auth.md` — Base URL, header standar, envelope `{"data", "error"}`, CORS, JWT, masking publik, dan katalog HTTP error.
3. `docs/api.md` — Referensi lengkap **29 endpoint REST API**.
4. `docs/types.ts` — Definisi TypeScript `interface` & `type` 100% cocok dengan struct backend.
5. `docs/blockchain.md` — Identitas genesis, 11 tipe transaksi, aturan `R00–R13`, state machine pembayaran, dan suffix rekening `mockbank` (`...111`–`...444`).
6. `docs/flows.md` — Urutan alur E2E dan edge cases penting.

---

## Bagian 2: Aturan Anti-AI-Slop & Prinsip UX Ramah Masyarakat Luas

Website harus terlihat seperti **layanan publik digital modern kelas editorial/institusional** (terinspirasi dari standar keterbukaan **GOV.UK Design System**, jurnalisme data sipil, dan kejelasan spasial **mempool.space**) — **BUKAN** template SaaS generik buatan AI.

### 2.1 Larangan Keras Anti-AI-Slop
1. **Dilarang Font Default AI:** Jangan gunakan `Inter`, `Roboto`, `Arial`, atau `Geist` sebagai font utama. Gunakan font pairings pada Bagian 3.
2. **Dilarang "Purple/Neon Slop":** Jangan gunakan gradien ungu-ke-biru, pink neon, glow shadow berlebihan, atau tema dark-mode cyberpunk penuh kilau pada tampilan utama.
3. **Dilarang Layout Template Generik:** Jangan buat hero rata-tengah dengan badge pill bertuliskan emoji/sparkle (`✨ New`), diikuti tepat 3 kartu fitur simetris berikon bulat yang identik. Gunakan layout asimetris, rata kiri, berdensitas data terstruktur, dan langsung ke tugas pengguna (*task-first*).
4. **Dilarang Emoji sebagai Ikon UI:** Dilarang keras memakai emoji (`🎨`, `🚀`, `👋`, `✅`, `⚠️`, `🔒`) di tombol, header, navigasi, atau status badge. Gunakan ikon SVG konsisten (`Lucide` atau `Heroicons`, stroke seragam, viewBox 24x24).
5. **Dilarang Sapaan Basa-Basi & Copy Kosong:** Jangan tulis `"Welcome back, Admin! 👋"` atau badge dekoratif `"POWERED BY WEB3"`.
6. **Dilarang Animasi Dekoratif Tak Henti:** Jangan gunakan `animate-bounce`, `animate-pulse` pada ikon hiasan, atau efek hover `scale` yang menggeser layout (*layout shift*). Gunakan transisi warna/border `150ms–250ms` dan hormati `prefers-reduced-motion`.
7. **Uji Anti-Slop (Logo Removal Test):** Jika logo situs dihapus, pengguna harus tetap langsung mengenali bahwa ini adalah **portal pengawasan anggaran pembangunan publik & buku besar transaksi negara**, bukan dashboard SaaS generik.

### 2.2 Prinsip UX untuk Masyarakat Luas (GOV.UK Transparency Principles)
1. **Aturan Pemahaman 5 Detik:** Warga awam tanpa latar belakang akuntansi atau blockchain harus dapat memahami dalam 5 detik pertama: *proyek apa ini, berapa total pagu, berapa yang sudah dicairkan, berapa progress fisiknya, dan apakah ada masalah/laporan warga*.
2. **Bahasa Awam Indonesia (*Plain Language*):** Ganti seluruh istilah teknis di tampilan utama dengan bahasa sehari-hari (gunakan Kamus pada Bagian 5). Contoh: gunakan **"Pagu Anggaran"**, **"Dana Sudah Cair"**, **"Menunggu Transfer Bank"**, **"Ditolak Sistem Pemeriksa"**, **"Proyek Sedang Diperiksa / Dibekukan"**.
3. **Progressive Disclosure Dua Lapis:**
   - **Lapisan 1 (Warga Umum — Default):** Ringkasan proyek, progress fisik vs penyerapan dana, status pencairan ramah baca, daftar dokumen terverifikasi, dan laporan warga.
   - **Lapisan 2 (Bukti Kriptografi — 1 Klik / Expandable / Tab "Lihat Bukti Blockchain"):** Menampilkan `tx_hash`, `block_height`, `prev_hash`, `tx_root`, `receipt_root`, `proposer`, tanda tangan validator, dan tombol verifikasi integritas.
4. **Warna Bukan Satu-Satunya Indikator:** Setiap badge status wajib menggabungkan **ikon SVG + teks label jelas + warna kontras tinggi** agar ramah buta warna.
5. **Tabel & Alternatif Aksesibel:** Setiap visualisasi atau grafik wajib didampingi angka eksplisit (`tabular-nums`) dan struktur daftar/tabel yang responsif (`overflow-x-auto` atau card stack di mobile).

---

## Bagian 3: Design System Konkret (`Accessible & Ethical Civic Ledger`)

Definisikan token desain ini ke dalam `tailwind.config` / CSS variables **sebelum** membangun komponen:

### 3.1 Palet Warna (Light Mode Utama — High Contrast WCAG AA/AAA)
| Token | Hex | Kegunaan |
|---|---|---|
| `--bg-canvas` | `#F7F6F2` | Latar belakang utama hangat (*warm paper / civic ledger*), jauh lebih nyaman dibaca daripada `#FFFFFF` polos |
| `--bg-surface` | `#FFFFFF` | Permukaan kartu, panel detail, drawer, tabel |
| `--bg-subtle` | `#EEF1F4` | Baris zebra tabel, header kolom, zona antrean mempool |
| `--border-default` | `#CBD5E1` | Garis pemisah tipis tegas (pengganti drop-shadow berat) |
| `--text-primary` | `#0F172A` | Teks utama & judul (rasio kontras > 14:1 terhadap `#F7F6F2`) |
| `--text-secondary` | `#334155` | Label field, deskripsi, subjudul |
| `--text-muted` | `#475569` | Teks sekunder minimum (hindari `#94A3B8` untuk teks kecil) |
| `--accent-primary` | `#0369A1` | Civic Blue untuk tombol aksi utama, link aktif, fokus ring (`focus-visible:ring-2 ring-[#0369A1]`) |
| `--accent-primary-hover` | `#075985` | Hover state tombol utama |
| `--status-paid-bg` / `--status-paid-fg` | `#ECFDF5` / `#065F46` | Dana Cair (`PAID`) / Diterima (`ACCEPTED`) / Chain Valid |
| `--status-pending-bg` / `--status-pending-fg` | `#FFFBEB` / `#92400E` | Diproses (`SUBMITTED`, `AUTHORIZED`, `PENDING`, `UNKNOWN`) |
| `--status-rejected-bg` / `--status-rejected-fg` | `#FEF2F2` / `#991B1B` | Ditolak Aturan (`REJECTED`), Transfer Gagal (`FAILED`), Dibekukan (`frozen`), Tamper Terdeteksi |
| `--status-info-bg` / `--status-info-fg` | `#EFF6FF` / `#1E40AF` | Pembaruan progress, registrasi dokumen, laporan warga |

### 3.2 Tipografi
```css
@import url('https://fonts.googleapis.com/css2?family=IBM+Plex+Mono:wght@400;500;600&family=Lexend:wght@400;500;600;700&family=Source+Sans+3:wght@400;500;600;700&display=swap');
```
- **Heading (`font-heading`):** `'Lexend', sans-serif` — keterbacaan tinggi untuk headline dan judul kartu publik.
- **Body (`font-body`):** `'Source Sans 3', sans-serif` — ukuran dasar minimal `16px` (`text-base`), `line-height: 1.6`.
- **Angka, Hash & Kode (`font-mono`):** `'IBM Plex Mono', monospace` dengan `font-variant-numeric: tabular-nums` pada semua nominal Rupiah (`Rp 1.500.000.000`), persentase, height blok, dan timestamp.

### 3.3 Aturan Interaksi & Aksesibilitas
- Semua elemen interaktif (kartu blok, kotak transaksi, tombol, row tabel yang bisa diklik) wajib memakai `cursor-pointer` dan `min-h-[44px]` pada kontrol sentuh.
- Gunakan garis border `1px` tegas (`border-[#CBD5E1]`) dibanding bayangan besar yang kabur.
- Pastikan responsif di `375px` (mobile), `768px` (tablet), `1024px` (laptop), dan `1440px` (desktop), tanpa horizontal scroll pada viewport utama (kecuali conveyor belt blok yang memang scrollable di dalam kontainer khusus dengan tombol panah kiri/kanan).

---

## Bagian 4: Spesifikasi Visualisasi Live Block 3D & Transaksi (Gaya `mempool.space`)

Karena ini proyek blockchain, halaman **Live Explorer** (`/explorer`) dan **Mini Live Chain Strip** di Beranda (`/`) wajib menghadirkan **Visualisasi Kubus Blok 3D Isometrik & Panel Detail Terhubung** ala `mempool.space` (disesuaikan ke palet *Civic Ledger* kontras tinggi tanpa neon/purple slop) agar masyarakat maupun juri bisa *melihat* langsung bagaimana setiap pengajuan anggaran bergerak dari antrean menjadi blok permanen.

### 4.1 Struktur Visual Conveyor Belt 3D (Kiri ↔ Kanan)
Gunakan panggung horizontal berbingkai tegas dengan latar `#EEF2F6` (`border-[#CBD5E1]`), pemisah vertikal putus-putus di tengah, serta garis horizontal tegas (`border-t-2 border-[#0369A1]`) yang menghubungkan kubus terpilih ke panel detail inline di bawahnya:

1. **Geometri Kubus 3D Isometrik (`BlockCube3D`):**
   - Setiap blok dirender sebagai **kubus 3D perspektif miring ke kiri-atas** (sisi atas & sisi kiri berupa poligon SVG tajam, sisi depan berbentuk persegi `148×148px` di Explorer / `126×126px` di Mini Strip Beranda) agar teks di muka depan tetap tajam tanpa blur transformasi CSS.
   - **Label di Atas Kubus:** Tinggi blok (`#12`, `#11`, `#10`) atau slot antrean (`Berikutnya #13`, `Slot #14`) mengambang rata tengah di atas muka depan (`font-mono font-bold tabular-nums`).
   - **Isi Muka Depan Kubus (terpusat & langsung terpindai dalam 2 detik):**
     1. Baris atas: status kuorum (`2/3 Validator` / `Blok Genesis` / `Kuorum 2/3`).
     2. Baris kedua: **mini mosaic transaksi** (deretan kotak warna semantik kecil per transaksi di dalam blok) atau tag `Antrean Blok`.
     3. **Angka Utama (Hero Center):** total nilai anggaran tercatat secara ringkas (`Rp 450 jt`, `Rp 1,5 M`) jika blok memuat transaksi finansial, atau jumlah catatan (`3 Catatan` / `Blok Kosong`) jika non-finansial; untuk blok antrean menampilkan jumlah transaksi menunggu atau `Siap Disahkan`.
     4. Baris keempat: jumlah transaksi (`3 transaksi`) atau ringkasan tipe utama.
     5. Baris bawah: stempel waktu relatif (`33 menit lalu`, `12 detik lalu`) atau estimasi pengesahan (`Est. ~4 detik`).
     6. Jika blok memuat transaksi `REJECTED`, tampilkan lencana sudut merah tegas (`! N`) + bingkai tipis rose agar langsung terlihat.
   - **Lencana Pencatat di Bawah Kubus:** Pill ikon + nama node pencatat (`node1`, `node2`, `node3`) atau `slot_leader` mengambang rata tengah di bawah kubus (setara label pool penambang pada `mempool.space`).
   - **Segitiga Penunjuk (*Pointer Caret*):** Di bawah kubus yang sedang dipilih, tampilkan segitiga penunjuk menghadap ke atas yang menyatu mulus ke garis batas panel detail di bawahnya.
2. **Sisi Kiri — Zona Antrean Blok Prospektif (Palet Olive-Ochre `#6E7E2B` → `#8E7B21`):**
   - Menampilkan kubus 3D prospektif **Blok Berikutnya (`#head+1`)** dengan `slot_leader` aktif dari `GET /api/v1/explorer/validators` serta opsional **Slot Rotasi Berikutnya (`#head+2`)** bila validator aktif `>= 2`.
   - **Batasan Jujur API Aktual:** Backend **tidak** menyediakan endpoint daftar mempool global maupun WebSocket. Oleh karena itu:
     - Jelaskan dengan jujur di panel detail antrean: *"Daftar transaksi menunggu menampilkan transaksi yang baru Anda kirim di sesi ini atau yang hash-nya Anda pantau di bawah."*
     - Ketika user mengirimkan transaksi (atau menempel `tx_hash` 64 hex di kolom pantau pada panel antrean), simpan `tx_hash` ke `sessionStorage` dan poll `GET /api/v1/explorer/tx/{hash}` sampai status berubah dari `PENDING` ke `COMMITTED`.
3. **Pemisah Vertikal Putus-Putus:** Garis vertikal putus-putus (`border-dashed`) dengan ikon arah di ujung atas dan bawah yang memisahkan zona antrean (kiri) dari rantai blok permanen (kanan).
4. **Sisi Kanan — Rantai Blok Tercatat Permanen (`#head` hingga `#0`, Palet Civic Blue `#0284C7` → `#075985`, Slate `#334155` untuk Genesis `#0`):**
   - Diambil dari `GET /api/v1/explorer/blocks?limit=20&offset=0` (terbaru di sisi paling dekat garis pemisah, makin ke kanan makin lama).
   - Klik kubus mana pun langsung memindahkan segitiga penunjuk dan memperbarui **Panel Detail Inline** di bawahnya (secara default mengikuti blok terbaru `#head`).

### 4.2 Panel Detail Inline Terhubung & Mosaic Transaksi
Tepat di bawah garis pemisah horizontal + segitiga penunjuk, tampilkan **Panel Detail Inline** (terhubung langsung ke kubus terpilih, ditambah opsi buka Drawer / Halaman Penuh):
- **Header Baris Tunggal:** Judul (`Blok #12` / `Transaksi` / `Antrean Blok #13`) + hash monospace dengan tombol salin 1-klik + lencana status kontras tinggi di kanan atas (`Terkonfirmasi · 2/3 Validator`, `Belum Terkonfirmasi`, atau `Ditolak Aturan`).
- **Grid Metadata 2 Kolom:**
  - Kolom Kiri: Waktu pengesahan/pencatatan, Pencatat (`proposer` / `actor`), serta deretan badge kategori transaksi (*feature pills* seperti `Pencairan Dana`, `Dokumen`, `Ditolak`).
  - Kolom Kanan: Total Nilai Anggaran Tercatat (`tabular-nums`), Persetujuan Kuorum / Nomor Blok, dan Ringkasan jumlah catatan (`disetujui` vs `ditolak`).
- **Mosaic / Grid Kartu Transaksi Interaktif:** Setiap transaksi di dalam blok terpilih tampil sebagai kartu/brick berkode warna semantik yang bisa diklik langsung untuk masuk ke mode inspeksi transaksi:
  - Jika `receipt.status === "REJECTED"` → latar `#DC2626` dengan pola strip diagonal tipis (`bg-rejected-stripes`) agar ramah buta warna.
  - Jika `receipt.status === "ACCEPTED"`:
    - `PROJECT_CREATED` → `#0369A1` (Civic Blue)
    - `DISBURSEMENT_REQUESTED` (`PAYMENT_AUTHORIZED`) → `#059669` (Emerald)
    - `PAYMENT_STATUS_RECORDED` → `#0D9488` (Teal)
    - `DOCUMENT_REGISTERED` → `#475569` (Slate)
    - `MILESTONE_PROGRESS_UPDATED` → `#2563EB` (Royal Blue)
    - `PROJECT_FROZEN` / `PROJECT_UNFROZEN` → `#D97706` (Amber)
    - `CITIZEN_REPORT_FILED` → `#0284C7` (Sky)
    - `VALIDATOR_JOIN_REQUESTED` / `VALIDATOR_VOTE` / `GENESIS` → `#334155` (Dark Slate)

### 4.3 Kontrol Live Polling & Aksesibilitas
- Polling otomatis `GET /api/v1/explorer/blocks`, `/nodes`, dan `/validators` setiap **4 detik** (hanya saat tab browser aktif).
- **Wajib sediakan tombol kontrol "Jeda Pembaruan" / "Lanjutkan Live"** + indikator timestamp `"Terakhir diperbarui: 12:30:04"`, serta tombol panah geser kiri/kanan (`min-h-[44px] min-w-[44px]`).
- Sediakan pula toggle **"Visual Blok 3D"** vs **"Tabel Aksesibel"** untuk screen reader dan mobile.

### 4.4 Dual-Layer Block & Transaction Inspector (Inline & Drawer)
Baik pada Panel Detail Inline di bawah kubus 3D maupun pada Drawer/halaman penuh, tampilkan dua tab:
- **Tab 1 — Penjelasan untuk Warga (Default):** Siapa yang mencatat (`actor` & peran bahasa awam), aksi apa yang dilakukan, nominal dana (jika ada), dokumen apa yang dilampirkan, dan jika `REJECTED`, jelaskan **alasan penolakan dalam bahasa awam** (mengacu Bagian 5).
- **Tab 2 — Bukti Kriptografi & JSON:** `hash`, `prev_hash`, `tx_root`, `receipt_root`, `nonce`, `signature`, `votes[]`, dan `payload` JSON asli (dengan catatan jelas bila `account_number` dimasking karena user belum login).

---

## Bagian 5: Kamus Bahasa Awam Indonesia (Wajib Dipakai di UI)

Frontend wajib menerjemahkan seluruh enum & kode error backend menjadi kalimat yang langsung dipahami masyarakat luas (tetap boleh menampilkan kode teknis di teks kecil/`title` atau tab Lapisan 2).

### 5.1 Terjemahan Tipe Transaksi (`TxType`)
| Kode Teknis | Label Ramah Masyarakat |
|---|---|
| `GENESIS` | Blok Pertama Jaringan (Genesis) |
| `PROJECT_CREATED` | Proyek Pembangunan Didaftarkan |
| `MILESTONE_PROGRESS_UPDATED` | Pembaruan Progress Fisik Lapangan |
| `DOCUMENT_REGISTERED` | Pengesahan Sidik Jari Dokumen (SHA-256) |
| `DISBURSEMENT_REQUESTED` | Pengajuan Pencairan Dana Termin |
| `PAYMENT_STATUS_RECORDED` | Pencatatan Hasil Transfer dari Bank |
| `PROJECT_FROZEN` | Proyek Dibekukan Sementara oleh Auditor |
| `PROJECT_UNFROZEN` | Pembekuan Proyek Dibuka Kembali |
| `CITIZEN_REPORT_FILED` | Laporan Pengawasan Warga Tercatat |
| `VALIDATOR_JOIN_REQUESTED` | Pendaftaran Node Lembaga Baru |
| `VALIDATOR_VOTE` | Pemungutan Suara Validator Jaringan |

### 5.2 Terjemahan Status Pembayaran (`PaymentDetailResponse.status`)
| Status Backend | Label Masyarakat | Penjelasan Singkat |
|---|---|---|
| `SUBMITTED` | Sedang Masuk Antrean Blok | Pengajuan sedang dicatat oleh jaringan node |
| `AUTHORIZED` | Lolos Pemeriksaan, Menunggu Bank | Syarat lengkap; worker akan mengirim perintah transfer ke bank |
| `PENDING` | Sedang Diproses Bank | Bank sedang memproses transfer antar-rekening |
| `UNKNOWN` | Menunggu Konfirmasi Ulang Bank | Koneksi ke bank sempat terputus; sistem sedang mengecek ulang agar tidak transfer ganda |
| `PAID` | Dana Sudah Ditransfer ke Kontraktor | Transfer berhasil dan tercatat permanen |
| `FAILED` | Transfer Ditolak oleh Bank | Bank menolak transfer; dana dikembalikan ke pagu tersedia dan termin bisa diajukan ulang |
| `REJECTED` | Ditolak Aturan Sistem (On-Chain) | Pengajuan melanggar aturan kontrak pintar sebelum dikirim ke bank |

### 5.3 Terjemahan Aturan Penolakan Smart Contract (`R00–R13` & Lainnya)
| Kode Error (`reasons[]`) | Penjelasan Ramah Masyarakat |
|---|---|
| `ERR_PROJECT_NOT_FOUND` | Proyek tidak ditemukan di catatan jaringan |
| `ERR_PROJECT_FROZEN` | Proyek sedang dibekukan oleh Auditor sehingga pencairan atau pembaruan ditahan |
| `ERR_INVALID_AMOUNT` | Nominal pencairan harus lebih besar dari Rp 0 |
| `ERR_BUDGET_EXCEEDED` | Total pencairan melebihi sisa pagu anggaran proyek |
| `ERR_BENEFICIARY_MISMATCH` | Rekening tujuan tidak cocok dengan rekening kontraktor resmi yang terdaftar di proyek |
| `ERR_DUPLICATE_INVOICE` | Nomor faktur (invoice) sudah pernah dipakai untuk pencairan di proyek ini |
| `ERR_MILESTONE_NOT_FOUND` | Tahapan (termin) yang dipilih tidak ditemukan |
| `ERR_MILESTONE_ORDER` | Tahapan sebelumnya belum selesai dibayar (`PAID`), pencairan harus berurutan |
| `ERR_MILESTONE_AMOUNT_EXCEEDED` | Nominal yang diajukan melebihi batas anggaran untuk tahapan ini |
| `ERR_PROGRESS_NOT_REACHED` | Progress fisik di lapangan belum mencapai syarat minimum tahapan ini |
| `ERR_DOCUMENT_UNKNOWN` | Ada dokumen lampiran yang belum disahkan atau bukan milik tahapan ini |
| `ERR_DOCUMENT_MISSING` | Dokumen syarat wajib tahapan ini (mis. Invoice, Laporan, Foto, atau BAST) belum lengkap |
| `ERR_MILESTONE_ALREADY_DISBURSED` | Tahapan ini sudah memiliki pencairan yang sedang berjalan atau sudah lunas |
| `ERR_PROGRESS_REGRESSION` | Progress fisik tidak boleh lebih rendah daripada progress yang sudah tercatat sebelumnya |
| `ERR_ALREADY_FROZEN` | Proyek memang sudah dalam status dibekukan |
| `ERR_NOT_FROZEN` | Proyek tidak sedang dibekukan |
| `ERR_FORBIDDEN_ROLE` | Aksi ini hanya boleh dilakukan oleh peran yang berwenang |

---

## Bagian 6: Arsitektur Halaman & Pemetaan ke Endpoint Aktual

Rancang navigasi atas yang bersih (maksimal 5 menu utama + tombol Masuk/Status Peran) dan halaman-halaman berikut:

### 6.1 Beranda Transparansi Publik (`/`)
- **Hero Asimetris Rata Kiri (Bukan Centered Slop):**
  - Judul lugas: *"Pantau Anggaran & Pembangunan Publik Secara Terbuka"*.
  - 1 paragraf singkat menjelaskan bahwa setiap rupiah pencairan diperiksa otomatis oleh aturan sistem sebelum bank mentransfer dana, dan seluruh catatan dapat diverifikasi publik.
  - 2 aksi langsung: Cari/Pilih Proyek + CTA sekunder **"Cek Keaslian Dokumen"** (`/verify`).
- **Ringkasan Angka Makro (dari `GET /api/v1/projects` & `GET /api/v1/explorer/nodes`):**
  - Total Proyek Terdaftar, Total Pagu Anggaran, Total Dana Sudah Cair (`paid`), dan Status Kesehatan Jaringan (`X/Y Node Aktif`, Tinggi Blok `#N`).
- **Mini Live Chain Strip:** Menampilkan 4–6 blok terbaru dari `GET /api/v1/explorer/blocks?limit=6&offset=0` dengan tautan `"Buka Live Explorer Lengkap →"` (`/explorer`).
- **Daftar Proyek Publik:** Kartu atau tabel proyek dengan progress bar fisik rata-rata, rasio dana cair terhadap pagu (`paid / budget_ceiling`), lencana status (`Aktif` vs `Dibekukan`), jumlah laporan warga, dan pagination (`limit`/`offset`).

### 6.2 Detail Proyek & Halaman QR Warga (`/projects/:id` dan `/public/projects/:id`)
- **Ringkasan Keuangan 5 Detik:** Total Pagu (`budget_ceiling`), Sudah Dialokasikan (`committed`), Sudah Cair ke Kontraktor (`paid`), dan Sisa Pagu (`remaining`), dilengkapi bar proporsional berlabel teks.
- **Informasi Kontraktor:** Tampilkan rekening secara jujur; jika `account_number` mengandung `*` (mis. `******7000`), tampilkan catatan kecil: *"Sebagian nomor rekening disembunyikan untuk privasi publik. Masuk sebagai Admin/Auditor untuk melihat nomor penuh."*
- **Linimasa Termin (Milestones):** Untuk setiap milestone (`seq` berurut), tampilkan nama termin, anggaran termin, **progress fisik saat ini vs syarat minimum** (`progress% / required_progress%`), daftar `required_doc_types` dengan status centang (cocokkan dengan `GET /api/v1/projects/:id/documents`), dan status pencairan termin jika `active_payment_id` terisi (ambil detail via `GET /api/v1/payments/:payment_id`).
- **QR Code Transparansi:** Gambar langsung dari `GET /api/v1/projects/:id/qr.png` beserta tombol unduh PNG dan salin tautan publik.
- **Panel Laporan Warga:**
  - Daftar laporan dari `GET /api/v1/projects/:id/reports` (atau `recent_reports` pada `/public/projects/:id`).
  - Form kirim laporan warga (`POST /api/v1/reports?wait=true`): pilihan kategori (`QUALITY` → Kualitas Pekerjaan, `DELAY` → Keterlambatan, `FRAUD` → Dugaan Penyimpangan, `OTHER` → Lainnya), deskripsi, kontak opsional (berikan keterangan privasi: *"Kontak hanya untuk tindak lanjut petugas, tidak pernah dipublikasikan"*), dan unggah foto opsional (JPEG/PNG maks 10 MB). Tangani error `429 ERR_RATE_LIMITED` dengan pesan ramah.

### 6.3 Live Blockchain Explorer & Pemeriksa Integritas (`/explorer`)
- Menggunakan **Conveyor Belt Block & Transaction Visualizer** (Bagian 4).
- **Bar Status Jaringan & Validator (`GET /api/v1/explorer/nodes` + `GET /api/v1/explorer/validators`):**
  - Kartu per node (`node1`, `node2`, `node3`, dst.) menampilkan Online/Offline, Height, Leader saat ini (`leader: true`), dan status Fork (`fork_detected`).
  - Daftar Validator Aktif, Kuorum (`quorum`), `slot_leader`, serta antrean `applications` & `votes` (hanya ditampilkan jika ada pendaftar).
- **Panel Verifikasi Anti-Manipulasi ("Periksa Keaslian Ledger"):**
  - Dropdown pilih node + tombol **"Verifikasi Seluruh Rantai dari Penyimpanan"** (`GET /api/v1/explorer/verify?node=...`).
  - Tampilkan hasil secara dramatis namun jelas:
    - `valid === true` → Banner hijau tegas: *"Seluruh catatan dari Blok #0 hingga Blok #N terverifikasi utuh dan belum pernah diubah."*
    - `valid === false` → Banner merah tegas: *"Terdeteksi perubahan tidak sah pada Blok #{first_invalid_height} ({error})!"*

### 6.4 Verifikasi Keaslian Dokumen Publik (`/verify`)
- Dropzone bersih bertipe **"Seret berkas PDF, JPG, atau PNG ke sini untuk mencocokkan sidik jari digitalnya dengan catatan resmi"** (`POST /api/v1/documents/verify`).
- Hasil:
  - `registered === true` → Kartu hijau terverifikasi menampilkan `sha256`, ID Proyek, Termin, Jenis Dokumen, Blok `#block_height`, dan tombol menuju detail proyek & transaksi di Explorer.
  - `registered === false` → Kartu peringatan netral menampilkan `sha256` hasil hitung server dan penjelasan bahwa file ini **tidak** cocok dengan dokumen resmi yang pernah didaftarkan.

### 6.5 Workspace Admin (`/admin`, hanya untuk `role === "ADMIN"`)
- **Buat Proyek Baru (`POST /api/v1/projects?wait=true`):** Form terstruktur dengan validasi live client-side bahwa total anggaran termin `<= budget_ceiling` dan `required_progress` naik berurutan.
- **Manajemen Proyek Terpilih:**
  - **Upload Dokumen (`POST /api/v1/projects/:id/documents?wait=true`):** Pilih termin & jenis dokumen (`CONTRACT`, `INVOICE`, `PROGRESS_REPORT`, `PROGRESS_PHOTO`, `BAST`, `OTHER`), unggah PDF/JPEG/PNG maks 10 MB.
  - **Update Progress Termin (`POST /api/v1/projects/:id/milestones/:mid/progress?wait=true`):** Slider/input `0..100` dengan batas minimum sama dengan progress saat ini.
  - **Wizard Pengajuan Pencairan (3 Langkah Aman):**
    1. Isi termin, nominal, nomor invoice, rekening penerima (auto-fill dari `project.contractor`), dan pilih `document_hashes` yang sudah terdaftar untuk termin tersebut.
    2. **Simulasi Wajib (`POST /api/v1/projects/:id/disbursements/simulate`):** Tampilkan status prasyarat (`would_accept`). Jika `false`, tampilkan checklist aturan `R00–R13` yang gagal dalam bahasa awam (Bagian 5.3) agar Admin memperbaikinya dulu.
    3. **Ajukan Pencairan (`POST /api/v1/projects/:id/disbursements?wait=true`):** Generate `Idempotency-Key` UUID baru per pengajuan (pertahankan key yang sama bila user menekan "Coba Lagi" setelah timeout jaringan), lalu tampilkan **Pelacak Status Pembayaran Live** yang melakukan polling `GET /api/v1/payments/:payment_id` hingga `PAID` atau `FAILED`.

### 6.6 Workspace Auditor (`/auditor`, hanya untuk `role === "AUDITOR"`)
- **Panel Aksi Pembekuan (`POST /api/v1/projects/:id/freeze?wait=true` & `/unfreeze?wait=true`):** Modal/form alasan pembekuan dengan penjelasan dampak ke pencairan dan worker.
- **Audit Trail Lengkap (`GET /api/v1/audit/projects/:id/trail`):** Tabel riwayat transaksi proyek (unmasked) termasuk transaksi `REJECTED` dan seluruh transisi `PAYMENT_STATUS_RECORDED`, lengkap dengan tombol unduh dokumen asli (`GET /api/v1/documents/:sha256` via fetch + Blob + filename dari `Content-Disposition`).
- **Daftar Anomali / Penolakan (`GET /api/v1/audit/rejections?project_id=`):** Daftar seluruh percobaan transaksi yang ditolak smart contract beserta alasan awam dan kode teknisnya.

### 6.7 Halaman Masuk (`/login`)
- Form minimalis `username` + `password` (`POST /api/v1/auth/login`).
- Untuk mode demo/pengujian, boleh sediakan **1 tombol/helper tersembunyi atau panel kecil berlabel "Akun Pengujian Demo"** (jelas ditandai *Dev Only*) agar juri/penguji cepat mencoba peran `ADMIN` (`admin`/`admin123`) dan `AUDITOR` (`auditor`/`auditor123`).

---

## Bagian 7: Guardrails Teknis Integrasi API & Edge Cases

Pastikan implementasi API client mematuhi seluruh aturan dari kode backend aktual:

1. **Envelope Parser:** Selalu unwrap `res.data` bila `res.error === null`. Jika HTTP `>= 400`, baca `res.error.code` dan `res.error.message` (kecuali endpoint non-JSON).
2. **Penolakan Smart Contract Bukan Error HTTP:** `POST /projects`, `.../progress`, `.../documents`, `.../disbursements`, `.../freeze`, `.../unfreeze` membalas **`200 OK`** ketika `status === "REJECTED"`. Selalu periksa `data.status`!
3. **Pengecualian `POST /api/v1/reports`:** Selalu mengembalikan **`201 Created`** (baik dengan maupun tanpa `?wait=true`), dengan `data.status` bernilai `"ACCEPTED"`, `"REJECTED"`, atau `"SUBMITTED"`.
4. **3 Bentuk `GET /api/v1/payments/:payment_id`:** Type guard berdasarkan `status` (`"SUBMITTED"` → `PaymentPendingDetail`, `"REJECTED"` → `PaymentRejectedDetail`, selain itu → objek `Payment` lengkap dengan `history[]`).
5. **Perbedaan Field Laporan Publik:**
   - `GET /api/v1/public/projects/:id` → `recent_reports[]` memakai `id` dan `photo_sha256: string | null`, `tx_hash: string | null`.
   - `GET /api/v1/projects/:id/reports` → `items[]` memakai `report_id`, tanpa field `total` pada pagination.
6. **Non-JSON Endpoints:**
   - `GET /api/v1/projects/:id/qr.png` → `image/png` (jika `status >= 400`, barulah parse JSON error).
   - `GET /api/v1/documents/:sha256` → binary blob + header `Content-Disposition` (harus dipanggil lewat `fetch` dengan `Authorization: Bearer <token>`, bukan tag `<a href>` polos).
7. **Re-fetch setelah Login/Logout:** Karena masking `account_number` di endpoint `OptionalAuth` bergantung pada header `Authorization`, bersihkan/invalidate seluruh query cache setelah login atau logout.
8. **Token Kedaluwarsa:** Backend tidak memiliki endpoint `refresh` atau `logout`. Pantau `expires_at` dan tangani `401 ERR_UNAUTHORIZED` dengan mengarahkan user kembali ke `/login`.

---

## Bagian 8: Checklist Verifikasi Pra-Rilis

Sebelum menyatakan remake UI/UX selesai, periksa seluruh poin berikut:

- [ ] **Bebas AI Slop:** Tidak memakai `Inter`/`Roboto`/`Geist`, tidak ada gradien ungu/pink neon, tidak ada hero rata tengah dengan 3 kartu fitur simetris, tidak ada emoji sebagai ikon UI.
- [ ] **Ramah Masyarakat Luas:** Semua istilah transaksi, status pembayaran, dan kode `R00–R13` tampil dalam bahasa awam Indonesia; bukti kriptografi berada di lapisan sekunder (progressive disclosure).
- [ ] **Visualisasi Blok 3D ala `mempool.space`:** Conveyor belt menampilkan kubus 3D isometrik (antrean prospektif di kiri vs rantai blok permanen di kanan) dipisahkan garis putus-putus, tinggi blok di atas & lencana proposer di bawah kubus, segitiga penunjuk (*pointer caret*) yang terhubung ke panel detail inline 2-kolom & mosaic transaksi interaktif, tombol Pause/Resume live polling, serta mode tabel aksesibel.
- [ ] **Aksesibilitas & Kontras:** Kontras teks minimal `4.5:1`, fokus ring terlihat saat navigasi keyboard (`Tab`), `cursor-pointer` pada seluruh elemen interaktif, target sentuh minimal `44x44px`, dan menghormati `prefers-reduced-motion`.
- [ ] **Responsif:** Teruji rapi pada lebar `375px`, `768px`, `1024px`, dan `1440px` tanpa overflow horizontal halaman.
- [ ] **Kepatuhan Kontrak API:** Seluruh pemanggilan API cocok 100% dengan `docs/api.md` & `docs/types.ts`, termasuk `Idempotency-Key` pada pencairan dan penanganan `200 REJECTED` / `201 Created` pada laporan warga.
