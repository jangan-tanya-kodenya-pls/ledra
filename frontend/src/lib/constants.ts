export const APP_NAME = "Jejak Anggaran";
export const APP_TAGLINE = "Transparansi pencairan anggaran pemerintah berbasis blockchain";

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
  INVOICE: "Invoice / Tagihan",
  PROGRESS_REPORT: "Laporan Progres",
  PROGRESS_PHOTO: "Foto Progres",
  BAST: "BAST (Serah Terima)",
  OTHER: "Lainnya",
};

export const REPORT_CATEGORIES = ["QUALITY", "DELAY", "FRAUD", "OTHER"] as const;

export const REPORT_CATEGORY_LABEL: Record<string, string> = {
  QUALITY: "Kualitas Pekerjaan",
  DELAY: "Keterlambatan",
  FRAUD: "Dugaan Penyimpangan",
  OTHER: "Lainnya",
};

export const REPORT_CATEGORY_HINT: Record<string, string> = {
  QUALITY: "Material, hasil, atau mutu pekerjaan di lapangan",
  DELAY: "Pekerjaan berhenti atau tertinggal dari jadwal",
  FRAUD: "Indikasi markup, fiktif, atau penyalahgunaan dana",
  OTHER: "Masukan atau temuan lain",
};

export const TX_TYPE_LABEL: Record<string, string> = {
  GENESIS: "Genesis",
  PROJECT_CREATED: "Proyek Dibuat",
  MILESTONE_PROGRESS_UPDATED: "Progres Diperbarui",
  DOCUMENT_REGISTERED: "Dokumen Terdaftar",
  DISBURSEMENT_REQUESTED: "Pengajuan Pencairan",
  PAYMENT_STATUS_RECORDED: "Status Pembayaran",
  PROJECT_FROZEN: "Proyek Dibekukan",
  PROJECT_UNFROZEN: "Pembekuan Dibuka",
  CITIZEN_REPORT_FILED: "Laporan Warga",
  VALIDATOR_JOIN_REQUESTED: "Pendaftaran Validator",
  VALIDATOR_VOTE: "Suara Validator",
};

export const PAYMENT_STATUS_LABEL: Record<string, string> = {
  SUBMITTED: "Diajukan",
  AUTHORIZED: "Diotorisasi",
  PENDING: "Diproses Bank",
  UNKNOWN: "Menunggu Rekonsiliasi",
  PAID: "Dibayar",
  FAILED: "Gagal",
  REJECTED: "Ditolak",
};

export const PAYMENT_STATUS_HINT: Record<string, string> = {
  SUBMITTED: "Transaksi masuk mempool, menunggu dimasukkan ke block.",
  AUTHORIZED: "Lolos smart contract. Worker akan mengirim transfer ke bank.",
  PENDING: "Bank menerima instruksi dan sedang memproses transfer.",
  UNKNOWN: "Respons bank belum pasti (timeout). Worker akan mengecek ulang via inquiry.",
  PAID: "Dana sudah ditransfer ke rekening kontraktor.",
  FAILED: "Bank menolak transfer. Nilai committed dikembalikan, termin boleh diajukan ulang.",
  REJECTED: "Pengajuan melanggar aturan smart contract dan tercatat sebagai penolakan.",
};

export const FINAL_PAYMENT_STATUSES = new Set(["PAID", "FAILED", "REJECTED"]);

/** Smart contract rule catalogue for DISBURSEMENT_REQUESTED (R00–R13). */
export const DISBURSEMENT_RULES: Array<{ rule: string; code: string; title: string }> = [
  { rule: "R00", code: "ERR_INVALID_PAYLOAD", title: "Payload lengkap & valid" },
  { rule: "R01", code: "ERR_PROJECT_NOT_FOUND", title: "Proyek terdaftar" },
  { rule: "R02", code: "ERR_PROJECT_FROZEN", title: "Proyek tidak dibekukan" },
  { rule: "R03", code: "ERR_INVALID_AMOUNT", title: "Nominal lebih dari nol" },
  { rule: "R04", code: "ERR_BUDGET_EXCEEDED", title: "Tidak melebihi pagu anggaran" },
  { rule: "R05", code: "ERR_BENEFICIARY_MISMATCH", title: "Rekening sesuai kontraktor" },
  { rule: "R06", code: "ERR_DUPLICATE_INVOICE", title: "Nomor invoice belum dipakai" },
  { rule: "R07", code: "ERR_MILESTONE_NOT_FOUND", title: "Termin terdaftar" },
  { rule: "R08", code: "ERR_MILESTONE_ORDER", title: "Termin sebelumnya sudah dibayar" },
  { rule: "R09", code: "ERR_MILESTONE_AMOUNT_EXCEEDED", title: "Tidak melebihi nilai termin" },
  { rule: "R10", code: "ERR_PROGRESS_NOT_REACHED", title: "Progres fisik tercapai" },
  { rule: "R11", code: "ERR_DOCUMENT_UNKNOWN", title: "Dokumen terdaftar di termin ini" },
  { rule: "R12", code: "ERR_DOCUMENT_MISSING", title: "Dokumen wajib lengkap" },
  { rule: "R13", code: "ERR_MILESTONE_ALREADY_DISBURSED", title: "Termin belum dicairkan" },
];

/** Human readable explanations for API and smart contract error codes. */
export const ERROR_LABEL: Record<string, string> = {
  // Smart contract (disbursement)
  ERR_INVALID_PAYLOAD: "Data pengajuan tidak lengkap atau tidak valid.",
  ERR_PROJECT_NOT_FOUND: "Proyek tidak ditemukan di blockchain.",
  ERR_PROJECT_FROZEN: "Proyek sedang dibekukan oleh auditor.",
  ERR_INVALID_AMOUNT: "Nominal harus lebih dari nol.",
  ERR_BUDGET_EXCEEDED: "Total pencairan akan melebihi pagu anggaran proyek.",
  ERR_BENEFICIARY_MISMATCH: "Rekening tujuan tidak sesuai dengan rekening kontraktor terdaftar.",
  ERR_DUPLICATE_INVOICE: "Nomor invoice sudah digunakan pada pembayaran lain di proyek ini.",
  ERR_MILESTONE_NOT_FOUND: "Termin tidak ditemukan.",
  ERR_MILESTONE_ORDER: "Termin sebelumnya belum berstatus dibayar (PAID).",
  ERR_MILESTONE_AMOUNT_EXCEEDED: "Nominal melebihi nilai termin.",
  ERR_PROGRESS_NOT_REACHED: "Progres fisik belum mencapai syarat minimal termin.",
  ERR_DOCUMENT_UNKNOWN: "Ada hash dokumen yang tidak terdaftar pada termin ini.",
  ERR_DOCUMENT_MISSING: "Dokumen wajib untuk termin ini belum lengkap.",
  ERR_MILESTONE_ALREADY_DISBURSED: "Termin ini sudah memiliki pembayaran aktif.",
  // Smart contract (other tx types)
  ERR_PROJECT_EXISTS: "Proyek sudah ada.",
  ERR_INVALID_BUDGET: "Pagu anggaran tidak valid.",
  ERR_MILESTONES_EXCEED_BUDGET: "Total nilai termin melebihi pagu anggaran.",
  ERR_INVALID_MILESTONE: "Konfigurasi termin tidak valid (urutan, nilai, atau syarat progres).",
  ERR_INVALID_CONTRACTOR: "Data kontraktor tidak lengkap.",
  ERR_INVALID_PROGRESS: "Progres harus di antara 0–100.",
  ERR_PROGRESS_REGRESSION: "Progres tidak boleh turun dari nilai sebelumnya.",
  ERR_INVALID_DOC_TYPE: "Jenis dokumen tidak dikenal.",
  ERR_INVALID_HASH: "Hash tidak valid.",
  ERR_DUPLICATE_DOCUMENT: "Dokumen dengan hash ini sudah terdaftar.",
  ERR_FORBIDDEN_ROLE: "Peran pengguna tidak diizinkan untuk aksi ini.",
  ERR_ALREADY_FROZEN: "Proyek sudah dalam status beku.",
  ERR_NOT_FROZEN: "Proyek tidak sedang dibekukan.",
  ERR_PAYMENT_NOT_FOUND: "Pembayaran tidak ditemukan.",
  ERR_INVALID_STATUS: "Status pembayaran tidak valid.",
  ERR_INVALID_TRANSITION: "Transisi status pembayaran tidak diizinkan.",
  ERR_INVALID_CATEGORY: "Kategori laporan tidak valid.",
  ERR_DUPLICATE_REPORT: "Laporan duplikat.",
  // HTTP / gateway
  ERR_VALIDATION: "Input tidak valid.",
  ERR_UNAUTHORIZED: "Sesi tidak valid atau kredensial salah.",
  ERR_FORBIDDEN: "Anda tidak memiliki akses untuk aksi ini.",
  ERR_NOT_FOUND: "Data tidak ditemukan.",
  ERR_IDEMPOTENCY_CONFLICT: "Idempotency-Key sudah dipakai untuk permintaan berbeda.",
  ERR_DUPLICATE_TX: "Transaksi duplikat.",
  ERR_DUPLICATE_NONCE: "Nonce transaksi duplikat.",
  ERR_CONFLICT: "Terjadi konflik konsensus pada node.",
  ERR_CHAIN_ID_MISMATCH: "Chain ID transaksi tidak sesuai dengan genesis node.",
  ERR_UNKNOWN_SIGNER: "Penanda tangan transaksi tidak terdaftar.",
  ERR_SIGNER_NOT_ALLOWED: "Penanda tangan tidak diizinkan untuk tipe transaksi ini.",
  ERR_HASH_MISMATCH: "Hash transaksi tidak cocok dengan isi transaksi.",
  ERR_BAD_SIGNATURE: "Tanda tangan Ed25519 transaksi tidak valid.",
  ERR_NON_CANONICAL_PAYLOAD: "Payload transaksi tidak canonical.",
  ERR_TX_EXPIRED: "Timestamp transaksi sudah kedaluwarsa.",
  ERR_TX_FUTURE: "Timestamp transaksi terlalu jauh di masa depan.",
  ERR_FILE_TOO_LARGE: "Ukuran file melebihi batas.",
  ERR_UNSUPPORTED_MEDIA: "Format file tidak didukung (hanya PDF, JPEG, PNG).",
  ERR_RATE_LIMITED: "Terlalu banyak permintaan. Coba lagi dalam satu menit.",
  ERR_LEADER_UNAVAILABLE: "Tidak ada node yang menerima transaksi.",
  ERR_NODE_UNAVAILABLE: "Node blockchain tidak dapat dihubungi.",
  ERR_MEMPOOL_FULL: "Mempool penuh, coba lagi sebentar.",
  ERR_NETWORK: "Tidak dapat terhubung ke API gateway.",
  ERR_INTERNAL: "Terjadi kesalahan pada server.",
  // Governance
  GOV_INVALID_PAYLOAD: "Payload governance tidak valid.",
  GOV_ALREADY_MEMBER: "Kandidat sudah menjadi validator.",
  GOV_ALREADY_APPLIED: "Kandidat sudah mendaftar.",
  GOV_ID_TAKEN: "ID validator sudah dipakai.",
  GOV_SIGNER_NOT_VALIDATOR: "Penanda tangan bukan validator aktif.",
  GOV_NO_APPLICATION: "Tidak ada pendaftaran untuk kandidat ini.",
  GOV_NOT_MEMBER: "Kandidat bukan anggota validator.",
  GOV_LAST_VALIDATOR: "Validator terakhir tidak dapat dihapus.",
  GOV_DUPLICATE_VOTE: "Suara duplikat.",
};

export function describeCode(code: string): string {
  return ERROR_LABEL[code] ?? code;
}

export function ruleForCode(code: string): string | undefined {
  return DISBURSEMENT_RULES.find((r) => r.code === code)?.rule;
}
