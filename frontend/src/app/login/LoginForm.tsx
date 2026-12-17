"use client";

import { useState } from "react";
import { useRouter, useSearchParams } from "next/navigation";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import {
  faArrowRightToBracket,
  faCircleExclamation,
  faKey,
  faLock,
  faUser,
  faUserShield,
  faUserTie,
} from "@fortawesome/free-solid-svg-icons";
import { useAuth } from "@/components/providers/AuthProvider";
import { useToast } from "@/components/providers/ToastProvider";
import { ApiError } from "@/lib/api";
import { describeCode } from "@/lib/constants";
import { Button, Card, Field, Input } from "@/components/ui/primitives";
import { Alert } from "@/components/ui/feedback";
import { Logo } from "@/components/layout/Logo";

const DEMO = [
  { username: "admin", password: "admin123", role: "ADMIN", icon: faUserTie, desc: "Buat proyek, unggah dokumen, ajukan pencairan" },
  { username: "auditor", password: "auditor123", role: "AUDITOR", icon: faUserShield, desc: "Bekukan proyek, audit trail, unduh dokumen" },
];

export function LoginForm() {
  const router = useRouter();
  const search = useSearchParams();
  const { login } = useAuth();
  const { toast } = useToast();
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const next = search.get("next");
  const target = next && next.startsWith("/") && !next.startsWith("//") && next !== "/login" ? next : "/";

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setLoading(true);
    setError(null);
    try {
      const s = await login(username.trim(), password);
      toast("success", "Berhasil masuk", `Login sebagai ${s.username} (${s.role})`);
      router.push(target);
    } catch (err) {
      setError(err instanceof ApiError ? describeCode(err.code) : String(err));
    } finally {
      setLoading(false);
    }
  };

  return (
    <div className="relative flex min-h-[calc(100vh-4rem)] items-center justify-center overflow-hidden px-4 py-12">
      <div className="bg-grid absolute inset-0 [mask-image:radial-gradient(ellipse_at_center,black_20%,transparent_70%)]" />
      <div className="relative w-full max-w-md">
        <div className="mb-8 flex flex-col items-center text-center">
          <Logo className="h-12 w-12" />
          <h1 className="mt-4 text-2xl font-bold tracking-tight text-slate-900">Masuk Petugas</h1>
          <p className="mt-1 text-sm text-slate-500">Khusus Admin dan Auditor. Warga tidak perlu login.</p>
        </div>

        <Card className="p-6">
          <form onSubmit={submit} className="space-y-4">
            {error && (
              <Alert tone="danger" icon={faCircleExclamation}>
                {error}
              </Alert>
            )}
            <Field label="Username" htmlFor="username">
              <div className="relative">
                <FontAwesomeIcon icon={faUser} className="absolute top-1/2 left-3 h-3.5 w-3.5 -translate-y-1/2 text-slate-400" />
                <Input
                  id="username"
                  autoComplete="username"
                  value={username}
                  onChange={(e) => setUsername(e.target.value)}
                  className="pl-9"
                  required
                />
              </div>
            </Field>
            <Field label="Password" htmlFor="password">
              <div className="relative">
                <FontAwesomeIcon icon={faLock} className="absolute top-1/2 left-3 h-3.5 w-3.5 -translate-y-1/2 text-slate-400" />
                <Input
                  id="password"
                  type="password"
                  autoComplete="current-password"
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                  className="pl-9"
                  required
                />
              </div>
            </Field>
            <Button type="submit" className="w-full" size="lg" loading={loading} icon={faArrowRightToBracket}>
              Masuk
            </Button>
          </form>
        </Card>

        <div className="mt-6">
          <p className="mb-2 flex items-center gap-2 text-xs font-semibold tracking-wide text-slate-500 uppercase">
            <FontAwesomeIcon icon={faKey} className="h-3 w-3" />
            Akun demo (dev only)
          </p>
          <div className="grid gap-2 sm:grid-cols-2">
            {DEMO.map((d) => (
              <button
                key={d.username}
                type="button"
                onClick={() => {
                  setUsername(d.username);
                  setPassword(d.password);
                }}
                className="rounded-xl border border-slate-200 bg-white p-3 text-left transition hover:border-emerald-300 hover:bg-emerald-50/40"
              >
                <p className="flex items-center gap-2 text-sm font-semibold text-slate-900">
                  <FontAwesomeIcon icon={d.icon} className="h-3.5 w-3.5 text-emerald-600" />
                  {d.username}
                  <span className="ml-auto rounded bg-slate-100 px-1.5 py-px text-[10px] text-slate-600">{d.role}</span>
                </p>
                <p className="mt-1 text-xs text-slate-500">{d.desc}</p>
              </button>
            ))}
          </div>
        </div>
      </div>
    </div>
  );
}
