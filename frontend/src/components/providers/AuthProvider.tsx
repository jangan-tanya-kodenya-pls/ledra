"use client";

import { createContext, useCallback, useContext, useEffect, useMemo, useSyncExternalStore } from "react";
import { AUTH_CHANGE_EVENT, authApi, clearStoredSession, TOKEN_STORAGE_KEY } from "@/lib/api";
import type { LoginResponse, Role } from "@/lib/types";

interface Session {
  token: string;
  role: Role;
  username: string;
  expires_at: string;
}

interface AuthContextValue {
  /** False during prerender/hydration, before localStorage can be read. */
  ready: boolean;
  token: string | null;
  role: Role | null;
  username: string | null;
  isAdmin: boolean;
  isAuditor: boolean;
  login: (username: string, password: string) => Promise<Session>;
  logout: () => void;
}

const AuthContext = createContext<AuthContextValue | null>(null);

/* localStorage-backed session store (shared across tabs via the "storage" event). */
function subscribe(onChange: () => void) {
  const onStorage = (e: StorageEvent) => {
    if (e.key === TOKEN_STORAGE_KEY) onChange();
  };
  window.addEventListener("storage", onStorage);
  window.addEventListener(AUTH_CHANGE_EVENT, onChange);
  return () => {
    window.removeEventListener("storage", onStorage);
    window.removeEventListener(AUTH_CHANGE_EVENT, onChange);
  };
}

const readRaw = () => {
  const raw = window.localStorage.getItem(TOKEN_STORAGE_KEY);
  if (!raw) return null;
  try {
    const s = JSON.parse(raw) as Partial<Session>;
    if (!s.token) return null;
    if (s.expires_at && new Date(s.expires_at).getTime() <= Date.now()) return null;
    return raw;
  } catch {
    return null;
  }
};
const readRawServer = () => null;

function writeSession(s: Session | null) {
  if (s) {
    window.localStorage.setItem(TOKEN_STORAGE_KEY, JSON.stringify(s));
    window.dispatchEvent(new Event(AUTH_CHANGE_EVENT));
  } else {
    clearStoredSession();
  }
}

const noopSubscribe = () => () => {};

export function AuthProvider({ children }: { children: React.ReactNode }) {
  const raw = useSyncExternalStore(subscribe, readRaw, readRawServer);
  const ready = useSyncExternalStore(noopSubscribe, () => true, () => false);

  const session = useMemo<Session | null>(() => {
    if (!raw) return null;
    try {
      const s = JSON.parse(raw) as Session;
      return s.token ? s : null;
    } catch {
      return null;
    }
  }, [raw]);

  // Drop the session when the JWT expires (immediately if it already has).
  useEffect(() => {
    if (!session) return;
    const ms = new Date(session.expires_at).getTime() - Date.now();
    const t = window.setTimeout(() => writeSession(null), Math.max(0, Math.min(ms, 2_147_000_000)));
    return () => window.clearTimeout(t);
  }, [session]);

  const login = useCallback(async (username: string, password: string) => {
    const res: LoginResponse = await authApi.login({ username, password });
    const s: Session = { token: res.token, role: res.role, expires_at: res.expires_at, username };
    writeSession(s);
    return s;
  }, []);

  const logout = useCallback(() => writeSession(null), []);

  const value = useMemo<AuthContextValue>(
    () => ({
      ready,
      token: session?.token ?? null,
      role: session?.role ?? null,
      username: session?.username ?? null,
      isAdmin: session?.role === "ADMIN",
      isAuditor: session?.role === "AUDITOR",
      login,
      logout,
    }),
    [ready, session, login, logout],
  );

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}

export function useAuth(): AuthContextValue {
  const ctx = useContext(AuthContext);
  if (!ctx) throw new Error("useAuth must be used inside <AuthProvider>");
  return ctx;
}
