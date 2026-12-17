import type { ApiErrorBody, Envelope } from "./types";

export const TOKEN_STORAGE_KEY = "ja.auth";
export const AUTH_CHANGE_EVENT = "ja-auth-change";

export const API_URL = (process.env.NEXT_PUBLIC_API_URL || "http://localhost:8080").replace(/\/+$/, "");
export const API_BASE_URL = API_URL;
export const API_PREFIX = `${API_URL}/api/v1`;

/** Error thrown for non-2xx responses or envelopes carrying an error. */
export class ApiError extends Error {
  readonly status: number;
  readonly code: string;
  readonly details?: unknown;
  readonly requestId?: string;

  constructor(status: number, body: ApiErrorBody, requestId?: string) {
    super(body.message || body.code);
    this.name = "ApiError";
    this.status = status;
    this.code = body.code;
    this.details = body.details;
    this.requestId = requestId;
  }
}

/** Clears the stored JWT session and notifies AuthProvider subscribers. */
export function clearStoredSession(): void {
  if (typeof window === "undefined") return;
  try {
    window.localStorage.removeItem(TOKEN_STORAGE_KEY);
    window.dispatchEvent(new Event(AUTH_CHANGE_EVENT));
  } catch {
    // Ignore storage errors (e.g. private browsing restrictions).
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

export type QueryParams = Record<string, string | number | boolean | undefined | null>;

export interface RequestOptions {
  method?: "GET" | "POST";
  query?: QueryParams;
  /** Plain object is sent as JSON; FormData is sent as multipart. */
  body?: unknown;
  headers?: Record<string, string>;
  signal?: AbortSignal;
  /** Skip the Authorization header even when logged in. */
  anonymous?: boolean;
  /** Request root path directly (e.g. /healthz, /readyz) without the /api/v1 prefix. */
  rawPath?: boolean;
}

function buildUrl(path: string, query?: QueryParams, rawPath?: boolean): string {
  const normalized = path.startsWith("/") ? path : `/${path}`;
  const url = rawPath ? `${API_URL}${normalized}` : `${API_PREFIX}${normalized}`;
  if (!query) return url;
  const params = new URLSearchParams();
  for (const [k, v] of Object.entries(query)) {
    if (v !== undefined && v !== null && v !== "") params.set(k, String(v));
  }
  const qs = params.toString();
  return qs ? `${url}?${qs}` : url;
}

/** Calls the API gateway directly at API_URL and unwraps the {data, error} envelope. */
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
    res = await fetch(buildUrl(path, opts.query, opts.rawPath), {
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

  const requestId = res.headers.get("X-Request-ID") ?? undefined;

  if (res.status === 401 && token) {
    clearStoredSession();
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
      requestId,
    );
  }
  return envelope?.data as T;
}

/** Downloads a binary endpoint (e.g. original document) with auth and triggers a save. */
export async function downloadFile(path: string, fallbackName: string): Promise<void> {
  const headers: Record<string, string> = {};
  const token = readStoredToken();
  if (token) headers.Authorization = `Bearer ${token}`;

  const normalized = path.startsWith("/") ? path : `/${path}`;
  let res: Response;
  try {
    res = await fetch(`${API_PREFIX}${normalized}`, { headers, cache: "no-store" });
  } catch (err) {
    if ((err as Error).name === "AbortError") throw err;
    throw new ApiError(0, {
      code: "ERR_NETWORK",
      message: "Tidak dapat terhubung ke API gateway. Pastikan backend berjalan.",
    });
  }

  const requestId = res.headers.get("X-Request-ID") ?? undefined;

  if (res.status === 401 && token) {
    clearStoredSession();
  }

  if (!res.ok) {
    let body: ApiErrorBody = { code: "ERR_HTTP", message: `Unduhan gagal (HTTP ${res.status})` };
    try {
      const env = (await res.json()) as Envelope<unknown>;
      if (env.error) body = env.error;
    } catch {
      // Non-JSON error body.
    }
    throw new ApiError(res.status, body, requestId);
  }

  const disposition = res.headers.get("Content-Disposition") ?? "";
  const quoted = /filename="([^"]+)"/.exec(disposition);
  const unquoted = !quoted ? /filename=([^;\s]+)/.exec(disposition) : null;
  const filename = quoted?.[1] ?? unquoted?.[1] ?? fallbackName;

  const blob = await res.blob();
  const href = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = href;
  a.download = filename;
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

export * from "./endpoints";
