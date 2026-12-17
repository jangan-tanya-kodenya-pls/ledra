const rupiah = new Intl.NumberFormat("id-ID", {
  style: "currency",
  currency: "IDR",
  maximumFractionDigits: 0,
});

const compactNumber = new Intl.NumberFormat("id-ID", {
  notation: "compact",
  maximumFractionDigits: 1,
});

export function formatRupiah(value: number | undefined | null): string {
  return rupiah.format(value ?? 0);
}

/** Short form for stat tiles, e.g. "Rp 1,5 M". */
export function formatRupiahCompact(value: number | undefined | null): string {
  const v = value ?? 0;
  if (Math.abs(v) >= 1e12) return `Rp ${(v / 1e12).toLocaleString("id-ID", { maximumFractionDigits: 2 })} T`;
  if (Math.abs(v) >= 1e9) return `Rp ${(v / 1e9).toLocaleString("id-ID", { maximumFractionDigits: 2 })} M`;
  if (Math.abs(v) >= 1e6) return `Rp ${(v / 1e6).toLocaleString("id-ID", { maximumFractionDigits: 1 })} jt`;
  return formatRupiah(v);
}

export function formatNumber(value: number): string {
  return value.toLocaleString("id-ID");
}

export function formatCompact(value: number): string {
  return compactNumber.format(value);
}

export function shortHash(hash: string | undefined | null, head = 8, tail = 6): string {
  if (!hash) return "-";
  if (hash.length <= head + tail + 1) return hash;
  return `${hash.slice(0, head)}…${hash.slice(-tail)}`;
}

const dateTime = new Intl.DateTimeFormat("id-ID", {
  day: "2-digit",
  month: "short",
  year: "numeric",
  hour: "2-digit",
  minute: "2-digit",
  second: "2-digit",
});

const dateOnly = new Intl.DateTimeFormat("id-ID", {
  day: "2-digit",
  month: "long",
  year: "numeric",
});

export function formatDateTime(value: number | string | undefined | null): string {
  if (value === undefined || value === null || value === 0 || value === "") return "-";
  const d = typeof value === "number" ? new Date(value) : new Date(value);
  if (Number.isNaN(d.getTime())) return "-";
  return dateTime.format(d);
}

export function formatDate(value: number | string | undefined | null): string {
  if (value === undefined || value === null || value === 0 || value === "") return "-";
  const d = new Date(value);
  if (Number.isNaN(d.getTime())) return "-";
  return dateOnly.format(d);
}

/** Relative time ("5 detik lalu"). Only call from effects/handlers or post-mount renders. */
export function timeAgo(value: number | string | undefined | null, now: number): string {
  if (!value) return "-";
  const t = typeof value === "number" ? value : new Date(value).getTime();
  const diff = Math.max(0, Math.round((now - t) / 1000));
  if (diff < 5) return "baru saja";
  if (diff < 60) return `${diff} detik lalu`;
  const m = Math.round(diff / 60);
  if (m < 60) return `${m} menit lalu`;
  const h = Math.round(m / 60);
  if (h < 24) return `${h} jam lalu`;
  const d = Math.round(h / 24);
  return `${d} hari lalu`;
}

export function formatBytes(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  return `${(bytes / 1024 / 1024).toFixed(2)} MB`;
}

export function percent(part: number, total: number): number {
  if (!total || total <= 0) return 0;
  return Math.min(100, Math.max(0, (part / total) * 100));
}

export function cn(...classes: Array<string | false | null | undefined>): string {
  return classes.filter(Boolean).join(" ");
}

export function isHex64(value: string): boolean {
  return /^[0-9a-fA-F]{64}$/.test(value.trim());
}
