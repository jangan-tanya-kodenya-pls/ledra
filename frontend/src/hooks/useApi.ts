"use client";

import { useCallback, useEffect, useState } from "react";
import { api, ApiError, sha256File, type RequestOptions } from "@/lib/api";
import { useAuth } from "@/components/providers/AuthProvider";

export interface ApiState<T> {
  data: T | undefined;
  error: ApiError | undefined;
  /** True until the first response for the current path/query/session arrives. */
  loading: boolean;
  /** Epoch ms of the last successful response. */
  updatedAt?: number;
  /** Re-fetch in the background, keeping the current data. */
  refresh: () => void;
}

interface UseApiOptions extends Omit<RequestOptions, "signal" | "method" | "body"> {
  /** Poll interval in ms; skipped while the tab is hidden. */
  refreshInterval?: number;
  /** Skip fetching while false (e.g. waiting for a param). */
  enabled?: boolean;
}

interface Slot<T> {
  key: string | null;
  data?: T;
  error?: ApiError;
  updatedAt?: number;
}

/**
 * Minimal client-side GET hook (stale-while-revalidate). The request key includes the auth
 * token, because the gateway masks account numbers for anonymous callers.
 */
export function useApi<T>(path: string | null, options: UseApiOptions = {}): ApiState<T> {
  const { token, ready } = useAuth();
  const { refreshInterval, enabled = true, query, anonymous, headers } = options;

  const queryKey = JSON.stringify(query ?? {});
  const headersKey = JSON.stringify(headers ?? {});
  const key =
    path && enabled && ready ? `${path}|${queryKey}|${headersKey}|${anonymous ? "anon" : (token ?? "anon")}` : null;

  const [slot, setSlot] = useState<Slot<T>>({ key: null });
  const [tick, setTick] = useState(0);

  const fetcher = useCallback(
    async (signal?: AbortSignal): Promise<{ data?: T; error?: ApiError; aborted?: boolean }> => {
      try {
        const data = await api<T>(path as string, {
          query: JSON.parse(queryKey),
          headers: JSON.parse(headersKey),
          anonymous,
          signal,
        });
        return { data };
      } catch (err) {
        if (err instanceof Error && err.name === "AbortError") return { aborted: true };
        if (err instanceof ApiError) return { error: err };
        return { error: new ApiError(0, { code: "ERR_INTERNAL", message: String(err) }) };
      }
    },
    [path, queryKey, headersKey, anonymous],
  );

  useEffect(() => {
    if (!key) return;
    let cancelled = false;
    const controller = new AbortController();
    const load = async () => {
      const res = await fetcher(controller.signal);
      if (cancelled || res.aborted) return;
      setSlot((prev) => ({
        key,
        data: res.error ? prev.data : res.data,
        error: res.error,
        updatedAt: res.error ? prev.updatedAt : Date.now(),
      }));
    };
    void load();
    const timer = refreshInterval
      ? window.setInterval(() => {
          if (document.visibilityState === "visible") void load();
        }, refreshInterval)
      : undefined;
    return () => {
      cancelled = true;
      controller.abort();
      if (timer) window.clearInterval(timer);
    };
  }, [key, fetcher, refreshInterval, tick]);

  const refresh = useCallback(() => setTick((t) => t + 1), []);

  return {
    data: slot.data,
    error: slot.error,
    // Before the session is readable (prerender/hydration) there is no key yet: still loading.
    loading: Boolean(path) && enabled && (key === null || slot.key !== key),
    updatedAt: slot.updatedAt,
    refresh,
  };
}

/** Current timestamp that ticks every `intervalMs`; 0 until mounted on the client. */
export function useNow(intervalMs = 1000): number {
  const [now, setNow] = useState(0);
  useEffect(() => {
    const first = window.setTimeout(() => setNow(Date.now()), 0);
    const t = window.setInterval(() => setNow(Date.now()), intervalMs);
    return () => {
      window.clearTimeout(first);
      window.clearInterval(t);
    };
  }, [intervalMs]);
  return now;
}

/** Selected file plus its SHA-256, computed in the browser right after selection. */
export function useHashedFile() {
  const [state, setState] = useState<{ file: File | null; hash: string | null }>({ file: null, hash: null });
  const setFile = useCallback((file: File | null) => {
    setState({ file, hash: null });
    if (file) {
      void sha256File(file).then((hash) => setState((s) => (s.file === file ? { file, hash } : s)));
    }
  }, []);
  return { file: state.file, hash: state.hash, setFile };
}
