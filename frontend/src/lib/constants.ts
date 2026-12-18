export const APP_NAME = "Jejak Anggaran";
export const APP_TAGLINE = "Portal transparansi pencatatan dan pencairan anggaran publik berbasis jaringan node terverifikasi";

/** Backend operational limits matching deployments/env/api.env and internal/config/config.go. */
export const MAX_UPLOAD_MB = 10;
export const MAX_UPLOAD_BYTES = MAX_UPLOAD_MB * 1024 * 1024;
export const CITIZEN_RATE_PER_MIN = 5;
export const TX_WAIT_TIMEOUT_MS = 10_000;
export const ALLOWED_DOCUMENT_MIMES = ["application/pdf", "image/jpeg", "image/png"] as const;
export const ALLOWED_REPORT_PHOTO_MIMES = ["image/jpeg", "image/png"] as const;

export const DOC_TYPES = [
  "CONTRACT",
  "INVOICE",
  "PROGRESS_REPORT",
  "PROGRESS_PHOTO",
  "BAST",
  "OTHER",
] as const;

export const DOC_TYPE_LABEL: Record<string, string> = {
  CONTRACT: "Kontrak",
  INVOICE: "Faktur / Tagihan (Invoice)",
  PROGRESS_REPORT: "Laporan Kemajuan Fisik",
  PROGRESS_PHOTO: "Foto Kemajuan Lapangan",
  BAST: "BAST (Berita Acara Serah Terima)",
  OTHER: "Dokumen Lainnya",
};

export const REPORT_CATEGORIES = ["QUALITY", "DELAY", "FRAUD", "OTHER"] as const;

export const REPORT_CATEGORY_LABEL: Record<string, string> = {
  QUALITY: "Kualitas Pekerjaan",
  DELAY: "Keterlambatan",
  FRAUD: "Dugaan Penyimpangan",
  OTHER: "Lainnya",
};

export const REPORT_CATEGORY_HINT: Record<string, string> = {
  QUALITY: "Mutu material, hasil konstruksi, atau kesesuaian di lapangan",
  DELAY: "Pekerjaan terhenti atau tertinggal dari jadwal yang direncanakan",
  FRAUD: "Indikasi penggelembungan dana, pekerjaan fiktif, atau penyalahgunaan",
  OTHER: "Masukan atau temuan pengawasan lain dari masyarakat",
};

export const ACTOR_ROLE_LABEL: Record<string, string> = {
  ADMIN: "Petugas Instansi (Admin)",
  AUDITOR: "Auditor Pengawas",
  PUBLIC: "Masyarakat Umum",
  SYSTEM: "Sistem Otomatis",
};

/** Plain-language labels for all 11 transaction types (Bagian 5.1). */
export const TX_TYPE_LABEL: Record<string, string> = {
  GENESIS: "Blok Pertama Jaringan (Genesis)",
  PROJECT_CREATED: "Proyek Pembangunan Didaftarkan",
  MILESTONE_PROGRESS_UPDATED: "Pembaruan Progress Fisik Lapangan",
  DOCUMENT_REGISTERED: "Pengesahan Sidik Jari Dokumen (SHA-256)",
  DISBURSEMENT_REQUESTED: "Pengajuan Pencairan Dana Termin",
  PAYMENT_STATUS_RECORDED: "Pencatatan Hasil Transfer dari Bank",
  PROJECT_FROZEN: "Proyek Dibekukan Sementara oleh Auditor",
  PROJECT_UNFROZEN: "Pembekuan Proyek Dibuka Kembali",
  CITIZEN_REPORT_FILED: "Laporan Pengawasan Warga Tercatat",
  VALIDATOR_JOIN_REQUESTED: "Pendaftaran Node Lembaga Baru",
  VALIDATOR_VOTE: "Pemungutan Suara Validator Jaringan",
};

/** Semantic brick metadata for the mempool-style Conveyor Belt (Bagian 4.2). */
export const TX_BRICK_META: Record<
  string,
  { color: string; wide?: boolean; shortLabel: string }
> = {
  PROJECT_CREATED: { color: "#0F766E", wide: true, shortLabel: "Proyek Baru" },
  DISBURSEMENT_REQUESTED: { color: "#059669", wide: true, shortLabel: "Pencairan Dana" },
  PAYMENT_STATUS_RECORDED: { color: "#0D9488", shortLabel: "Hasil Bank" },
  DOCUMENT_REGISTERED: { color: "#475569", shortLabel: "Dokumen" },
  MILESTONE_PROGRESS_UPDATED: { color: "#2563EB", shortLabel: "Progress Fisik" },
  PROJECT_FROZEN: { color: "#D97706", shortLabel: "Dibekukan" },
  PROJECT_UNFROZEN: { color: "#D97706", shortLabel: "Dibuka" },
  CITIZEN_REPORT_FILED: { color: "#0D9488", shortLabel: "Laporan Warga" },
  VALIDATOR_JOIN_REQUESTED: { color: "#334155", shortLabel: "Daftar Validator" },
  VALIDATOR_VOTE: { color: "#334155", shortLabel: "Suara Validator" },
  GENESIS: { color: "#334155", shortLabel: "Genesis" },
};

/** Plain-language payment statuses (Bagian 5.2). */
export const PAYMENT_STATUS_LABEL: Record<string, string> = {
  SUBMITTED: "Sedang Masuk Antrean Blok",
  AUTHORIZED: "Lolos Pemeriksaan, Menunggu Bank",
  PENDING: "Sedang Diproses Bank",
  UNKNOWN: "Menunggu Konfirmasi Ulang Bank",
  PAID: "Dana Sudah Ditransfer ke Kontraktor",
  FAILED: "Transfer Ditolak oleh Bank",
  REJECTED: "Ditolak Aturan Sistem (On-Chain)",
};

export const PAYMENT_STATUS_HINT: Record<string, string> = {
  SUBMITTED: "Pengajuan sedang dicatat oleh jaringan node sebelum disahkan menjadi blok permanen.",
  AUTHORIZED: "Syarat lengkap; worker akan mengirim perintah transfer ke bank.",
  PENDING: "Bank menerima perintah dan sedang memproses transfer antar-rekening.",
  UNKNOWN: "Koneksi ke bank sempat terputus; sistem sedang mengecek ulang agar tidak terjadi transfer ganda.",
  PAID: "Dana sudah ditransfer ke rekening kontraktor dan tercatat permanen.",
  FAILED: "Bank menolak transfer; dana dikembalikan ke pagu tersedia dan termin bisa diajukan ulang.",
  REJECTED: "Pengajuan melanggar aturan kontrak pintar sebelum dikirim ke bank dan tercatat sebagai jejak audit.",
};

export const FINAL_PAYMENT_STATUSES = new Set(["PAID", "FAILED", "REJECTED"]);

/** Smart contract rule catalogue for DISBURSEMENT_REQUESTED (R00–R13). */
export const DISBURSEMENT_RULES: Array<{ rule: string; code: string; title: string }> = [
  { rule: "R00", code: "ERR_INVALID_PAYLOAD", title: "Data pengajuan lengkap dan format valid" },
  { rule: "R01", code: "ERR_PROJECT_NOT_FOUND", title: "Proyek terdaftar di jaringan" },
  { rule: "R02", code: "ERR_PROJECT_FROZEN", title: "Proyek tidak sedang dibekukan Auditor" },
  { rule: "R03", code: "ERR_INVALID_AMOUNT", title: "Nominal pencairan lebih dari Rp 0" },
  { rule: "R04", code: "ERR_BUDGET_EXCEEDED", title: "Tidak melebihi sisa pagu anggaran proyek" },
  { rule: "R05", code: "ERR_BENEFICIARY_MISMATCH", title: "Rekening tujuan cocok dengan kontraktor resmi" },
  { rule: "R06", code: "ERR_DUPLICATE_INVOICE", title: "Nomor faktur (invoice) belum pernah dipakai" },
  { rule: "R07", code: "ERR_MILESTONE_NOT_FOUND", title: "Tahapan (termin) terdaftar di proyek" },
  { rule: "R08", code: "ERR_MILESTONE_ORDER", title: "Tahapan sebelumnya sudah selesai dibayar" },
  { rule: "R09", code: "ERR_MILESTONE_AMOUNT_EXCEEDED", title: "Nominal tidak melebihi anggaran tahapan" },
  { rule: "R10", code: "ERR_PROGRESS_NOT_REACHED", title: "Progress fisik lapangan mencapai syarat minimum" },
  { rule: "R11", code: "ERR_DOCUMENT_UNKNOWN", title: "Dokumen lampiran terdaftar di tahapan ini" },
  { rule: "R12", code: "ERR_DOCUMENT_MISSING", title: "Dokumen syarat wajib tahapan sudah lengkap" },
  { rule: "R13", code: "ERR_MILESTONE_ALREADY_DISBURSED", title: "Tahapan belum memiliki pencairan aktif" },
];

/** Human-readable Indonesian explanations for smart contract, HTTP, and governance codes (Bagian 5.3). */
export const ERROR_LABEL: Record<string, string> = {
  // Smart contract (disbursement & project rules — plain language)
  ERR_INVALID_PAYLOAD: "Data pengajuan tidak lengkap atau formatnya tidak valid.",
  ERR_PROJECT_NOT_FOUND: "Proyek tidak ditemukan di catatan jaringan.",
  ERR_PROJECT_FROZEN: "Proyek sedang dibekukan oleh Auditor sehingga pencairan atau pembaruan ditahan.",
  ERR_INVALID_AMOUNT: "Nominal pencairan harus lebih besar dari Rp 0.",
  ERR_BUDGET_EXCEEDED: "Total pencairan melebihi sisa pagu anggaran proyek.",
  ERR_BENEFICIARY_MISMATCH: "Rekening tujuan tidak cocok dengan rekening kontraktor resmi yang terdaftar di proyek.",
  ERR_DUPLICATE_INVOICE: "Nomor faktur (invoice) sudah pernah dipakai untuk pencairan di proyek ini.",
  ERR_MILESTONE_NOT_FOUND: "Tahapan (termin) yang dipilih tidak ditemukan.",
  ERR_MILESTONE_ORDER: "Tahapan sebelumnya belum selesai dibayar (PAID), pencairan harus berurutan.",
  ERR_MILESTONE_AMOUNT_EXCEEDED: "Nominal yang diajukan melebihi batas anggaran untuk tahapan ini.",
  ERR_PROGRESS_NOT_REACHED: "Progress fisik di lapangan belum mencapai syarat minimum tahapan ini.",
  ERR_DOCUMENT_UNKNOWN: "Ada dokumen lampiran yang belum disahkan atau bukan milik tahapan ini.",
  ERR_DOCUMENT_MISSING: "Dokumen syarat wajib tahapan ini (mis. Invoice, Laporan, Foto, atau BAST) belum lengkap.",
  ERR_MILESTONE_ALREADY_DISBURSED: "Tahapan ini sudah memiliki pencairan yang sedang berjalan atau sudah lunas.",
  // Smart contract (other tx types)
  ERR_PROJECT_EXISTS: "Proyek dengan identitas yang sama sudah terdaftar.",
  ERR_INVALID_BUDGET: "Pagu anggaran tidak valid.",
  ERR_MILESTONES_EXCEED_BUDGET: "Total anggaran seluruh tahapan melebihi pagu anggaran proyek.",
  ERR_INVALID_MILESTONE: "Konfigurasi tahapan tidak valid (urutan, nilai, atau syarat progres).",
  ERR_INVALID_CONTRACTOR: "Data kontraktor atau rekening tujuan belum lengkap.",
  ERR_INVALID_PROGRESS: "Progress fisik harus berada di rentang 0%–100%.",
  ERR_PROGRESS_REGRESSION: "Progress fisik tidak boleh lebih rendah daripada progress yang sudah tercatat sebelumnya.",
  ERR_INVALID_DOC_TYPE: "Jenis dokumen tidak dikenali oleh sistem.",
  ERR_INVALID_HASH: "Format sidik jari dokumen (SHA-256) tidak valid.",
  ERR_DUPLICATE_DOCUMENT: "Dokumen dengan sidik jari SHA-256 ini sudah pernah didaftarkan di proyek.",
  ERR_FORBIDDEN_ROLE: "Aksi ini hanya boleh dilakukan oleh peran yang berwenang.",
  ERR_ALREADY_FROZEN: "Proyek memang sudah dalam status dibekukan.",
  ERR_NOT_FROZEN: "Proyek tidak sedang dibekukan.",
  ERR_PAYMENT_NOT_FOUND: "Data pembayaran tidak ditemukan.",
  ERR_INVALID_STATUS: "Status pembayaran tidak valid.",
  ERR_INVALID_TRANSITION: "Perpindahan status pembayaran tidak diizinkan.",
  ERR_INVALID_CATEGORY: "Kategori laporan warga tidak valid.",
  ERR_DUPLICATE_REPORT: "Laporan yang identik sudah pernah tercatat.",
  // HTTP / gateway
  ERR_VALIDATION: "Isian belum lengkap atau format masukan tidak valid.",
  ERR_UNAUTHORIZED: "Sesi masuk berakhir atau username/password salah. Silakan masuk kembali.",
  ERR_FORBIDDEN: "Peran akun Anda tidak berwenang melakukan tindakan ini.",
  ERR_NOT_FOUND: "Data yang dicari tidak ditemukan.",
  ERR_IDEMPOTENCY_CONFLICT: "Kunci pengajuan (Idempotency-Key) sudah dipakai untuk data pencairan yang berbeda.",
  ERR_DUPLICATE_TX: "Catatan transaksi yang sama sudah pernah dikirim.",
  ERR_DUPLICATE_NONCE: "Nomor urut transaksi duplikat, silakan kirim ulang.",
  ERR_CONFLICT: "Terjadi konflik konsensus sementara pada jaringan node.",
  ERR_CHAIN_ID_MISMATCH: "Identitas jaringan transaksi tidak cocok dengan jaringan aktif.",
  ERR_UNKNOWN_SIGNER: "Penanda tangan transaksi tidak terdaftar di jaringan.",
  ERR_SIGNER_NOT_ALLOWED: "Penanda tangan tidak memiliki izin untuk jenis transaksi ini.",
  ERR_HASH_MISMATCH: "Sidik jari transaksi tidak cocok dengan isi transaksi.",
  ERR_BAD_SIGNATURE: "Tanda tangan kriptografi transaksi tidak valid.",
  ERR_NON_CANONICAL_PAYLOAD: "Format payload transaksi tidak standar.",
  ERR_TX_EXPIRED: "Waktu pengiriman transaksi sudah kedaluwarsa.",
  ERR_TX_FUTURE: "Waktu pengiriman transaksi tidak sinkron dengan jam node.",
  ERR_FILE_TOO_LARGE: `Ukuran berkas melebihi batas maksimal ${MAX_UPLOAD_MB} MB.`,
  ERR_UNSUPPORTED_MEDIA: "Format berkas tidak didukung. Gunakan PDF, JPEG, atau PNG.",
  ERR_RATE_LIMITED: `Batas pengiriman tercapai (maksimal ${CITIZEN_RATE_PER_MIN} laporan per menit). Mohon tunggu 1 menit lalu coba lagi.`,
  ERR_LEADER_UNAVAILABLE: "Tidak ada node validator yang siap menerima transaksi saat ini.",
  ERR_NODE_UNAVAILABLE: "Jaringan node blockchain sedang tidak dapat dihubungi.",
  ERR_MEMPOOL_FULL: "Antrean transaksi jaringan sedang penuh. Coba lagi sebentar.",
  ERR_NETWORK: "Tidak dapat terhubung ke server API gateway. Pastikan backend berjalan.",
  ERR_INTERNAL: "Terjadi gangguan pada server. Silakan coba lagi.",
  // Governance
  GOV_INVALID_PAYLOAD: "Data tata kelola validator tidak valid.",
  GOV_ALREADY_MEMBER: "Lembaga kandidat sudah menjadi validator aktif.",
  GOV_ALREADY_APPLIED: "Lembaga kandidat sudah mengirim pendaftaran.",
  GOV_ID_TAKEN: "ID validator sudah digunakan lembaga lain.",
  GOV_SIGNER_NOT_VALIDATOR: "Penanda tangan bukan validator aktif.",
  GOV_NO_APPLICATION: "Tidak ada pendaftaran validator untuk kandidat ini.",
  GOV_NOT_MEMBER: "Kandidat bukan anggota validator aktif.",
  GOV_LAST_VALIDATOR: "Validator terakhir jaringan tidak dapat dikeluarkan.",
  GOV_DUPLICATE_VOTE: "Validator ini sudah memberikan suara sebelumnya.",
};

export function describeCode(code: string): string {
  return ERROR_LABEL[code] ?? code;
}

export function ruleForCode(code: string): string | undefined {
  return DISBURSEMENT_RULES.find((r) => r.code === code)?.rule;
}
