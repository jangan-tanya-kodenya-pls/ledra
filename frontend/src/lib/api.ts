import type { ApiErrorBody, Envelope } from "./types";

export const TOKEN_STORAGE_KEY = "ja.auth";

/** Error thrown for non-2xx responses or envelopes carrying an error. */
export class ApiError extends Error {
  readonly status: number;
  readonly code: string;
  readonly details?: unknown;

  constructor(status: number, body: ApiErrorBody) {
    super(body.message || body.code);
    this.name = "ApiError";
    this.status = status;
    this.code = body.code;
    this.details = body.details;
  }
}

/** Returns the stored bearer token, or null when anonymous or expired. */
export function readStoredToken(): string | null {
  if (typeof window === "undefined") return null;
  try {
    const raw = window.localStorage.getItem(TOKEN_STORAGE_KEY);
    if (!raw) return null;
    const parsed = JSON.parse(raw) as { token?: string; expires_at?: string };
    if (!parsed.token) return null;
    if (parsed.expires_at && new Date(parsed.expires_at).getTime() <= Date.now()) return null;
    return parsed.token;
  } catch {
    return null;
  }
}

type Query = Record<string, string | number | boolean | undefined | null>;

export interface RequestOptions {
  method?: "GET" | "POST";
  query?: Query;
  /** Plain object is sent as JSON; FormData is sent as multipart. */
  body?: unknown;
  headers?: Record<string, string>;
  signal?: AbortSignal;
  /** Skip the Authorization header even when logged in. */
  anonymous?: boolean;
}

function buildUrl(path: string, query?: Query): string {
  const url = path.startsWith("/") ? `/api/v1${path}` : `/api/v1/${path}`;
  if (!query) return url;
  const params = new URLSearchParams();
  for (const [k, v] of Object.entries(query)) {
    if (v !== undefined && v !== null && v !== "") params.set(k, String(v));
  }
  const qs = params.toString();
  return qs ? `${url}?${qs}` : url;
}

/** Calls the API gateway through the Next.js rewrite and unwraps the {data, error} envelope. */
export async function api<T>(path: string, opts: RequestOptions = {}): Promise<T> {
  const headers: Record<string, string> = { Accept: "application/json", ...opts.headers };
  const token = opts.anonymous ? null : readStoredToken();
  if (token) headers.Authorization = `Bearer ${token}`;

  let body: BodyInit | undefined;
  if (opts.body instanceof FormData) {
    body = opts.body;
  } else if (opts.body !== undefined) {
    headers["Content-Type"] = "application/json";
    body = JSON.stringify(opts.body);
  }

  let res: Response;
  try {
    res = await fetch(buildUrl(path, opts.query), {
      method: opts.method ?? (body ? "POST" : "GET"),
      headers,
      body,
      signal: opts.signal,
      cache: "no-store",
    });
  } catch (err) {
    if ((err as Error).name === "AbortError") throw err;
    throw new ApiError(0, {
      code: "ERR_NETWORK",
      message: "Tidak dapat terhubung ke API gateway. Pastikan backend berjalan.",
    });
  }

  let envelope: Envelope<T> | null = null;
  try {
    envelope = (await res.json()) as Envelope<T>;
  } catch {
    // Non-JSON body (e.g. proxy error page).
  }

  if (!res.ok || envelope?.error) {
    throw new ApiError(
      res.status,
      envelope?.error ?? {
        code: res.status === 404 ? "ERR_NOT_FOUND" : "ERR_HTTP",
        message: `Permintaan gagal (HTTP ${res.status})`,
      },
    );
  }
  return envelope?.data as T;
}

/** Downloads a binary endpoint (e.g. original document) with auth and triggers a save. */
export async function downloadFile(path: string, fallbackName: string): Promise<void> {
  const headers: Record<string, string> = {};
  const token = readStoredToken();
  if (token) headers.Authorization = `Bearer ${token}`;
  const res = await fetch(`/api/v1${path}`, { headers, cache: "no-store" });
  if (!res.ok) {
    let body: ApiErrorBody = { code: "ERR_HTTP", message: `Unduhan gagal (HTTP ${res.status})` };
    try {
      const env = (await res.json()) as Envelope<unknown>;
      if (env.error) body = env.error;
    } catch {}
    throw new ApiError(res.status, body);
  }
  const disposition = res.headers.get("Content-Disposition") ?? "";
  const match = /filename="([^"]+)"/.exec(disposition);
  const blob = await res.blob();
  const href = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = href;
  a.download = match?.[1] ?? fallbackName;
  document.body.appendChild(a);
  a.click();
  a.remove();
  URL.revokeObjectURL(href);
}

export function newIdempotencyKey(): string {
  if (typeof crypto !== "undefined" && "randomUUID" in crypto) return crypto.randomUUID();
  return `${Date.now().toString(16)}-${Math.random().toString(16).slice(2)}`;
}

/** SHA-256 of a file computed in the browser, hex-encoded (matches blockchain.HashBytes). */
export async function sha256File(file: File): Promise<string> {
  const buf = await file.arrayBuffer();
  const digest = await crypto.subtle.digest("SHA-256", buf);
  return Array.from(new Uint8Array(digest))
    .map((b) => b.toString(16).padStart(2, "0"))
    .join("");
}
