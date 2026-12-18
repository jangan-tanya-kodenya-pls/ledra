"use client";

import { useState } from "react";
import { useRouter, useSearchParams } from "next/navigation";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import {
  faArrowRightToBracket,
  faChevronDown,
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
import { cn } from "@/lib/format";
import { Button, Card, Field, Input } from "@/components/ui/primitives";
import { Alert } from "@/components/ui/feedback";
import { Logo } from "@/components/layout/Logo";

const DEMO = [
  { username: "admin", password: "admin123", role: "ADMIN", icon: faUserTie, desc: "Buat proyek, unggah dokumen, ajukan pencairan" },
  { username: "auditor", password: "auditor123", role: "AUDITOR", icon: faUserShield, desc: "Bekukan proyek, audit trail penuh, unduh dokumen" },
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
  const [showDemo, setShowDemo] = useState(false);

  const next = search.get("next");
  const safeNext = next && next.startsWith("/") && !next.startsWith("//") && next !== "/login" ? next : null;

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setLoading(true);
    setError(null);
    try {
      const s = await login(username.trim(), password);
      toast("success", "Berhasil masuk", `Masuk sebagai ${s.username} (${s.role})`);
      router.push(safeNext ?? (s.role === "ADMIN" ? "/admin" : "/auditor"));
    } catch (err) {
      setError(err instanceof ApiError ? describeCode(err.code) : String(err));
    } finally {
      setLoading(false);
    }
  };

  return (
    <div className="flex min-h-[calc(100vh-4rem)] items-center justify-center px-4 py-12">
      <div className="w-full max-w-md">
        <div className="mb-8 flex flex-col items-center text-center">
          <Logo className="h-14 w-14" />
          <h1 className="font-heading mt-4 text-2xl font-bold tracking-tight text-[#0A1F3A]">Masuk Petugas</h1>
          <p className="mt-1 text-sm text-[#475569]">
            Khusus Admin Instansi dan Auditor Pengawas. Masyarakat umum tidak perlu masuk.
          </p>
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
                <FontAwesomeIcon icon={faUser} className="absolute top-1/2 left-3.5 h-3.5 w-3.5 -translate-y-1/2 text-[#475569]" />
                <Input
                  id="username"
                  autoComplete="username"
                  value={username}
                  onChange={(e) => setUsername(e.target.value)}
                  className="pl-10"
                  required
                />
              </div>
            </Field>
            <Field label="Password" htmlFor="password">
              <div className="relative">
                <FontAwesomeIcon icon={faLock} className="absolute top-1/2 left-3.5 h-3.5 w-3.5 -translate-y-1/2 text-[#475569]" />
                <Input
                  id="password"
                  type="password"
                  autoComplete="current-password"
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                  className="pl-10"
                  required
                />
              </div>
            </Field>
            <Button type="submit" className="w-full" size="lg" loading={loading} icon={faArrowRightToBracket}>
              Masuk ke Portal
            </Button>
          </form>
        </Card>

        {/* Collapsible Dev-Only Demo Panel (Bagian 6.7) */}
        <div className="mt-5">
          <button
            type="button"
            onClick={() => setShowDemo((v) => !v)}
            className="flex min-h-[44px] w-full cursor-pointer items-center justify-between rounded-lg border border-[#CBD5E1] bg-white px-4 py-2 text-xs font-semibold tracking-wide text-[#334155] uppercase hover:bg-[#EEF1F4]"
          >
            <span className="inline-flex items-center gap-2">
              <FontAwesomeIcon icon={faKey} className="h-3 w-3 text-[#0F766E]" />
              Akun Pengujian Demo (Dev Only)
            </span>
            <FontAwesomeIcon icon={faChevronDown} className={cn("h-3 w-3 transition-transform", showDemo && "rotate-180")} />
          </button>

          {showDemo && (
            <div className="mt-2 grid gap-2 sm:grid-cols-2">
              {DEMO.map((d) => (
                <button
                  key={d.username}
                  type="button"
                  onClick={() => {
                    setUsername(d.username);
                    setPassword(d.password);
                  }}
                  className="min-h-[44px] cursor-pointer rounded-xl border border-[#CBD5E1] bg-white p-3 text-left transition-colors hover:border-[#0F766E] hover:bg-[#F0FDFA]"
                >
                  <p className="flex items-center gap-2 text-sm font-semibold text-[#0A1F3A]">
                    <FontAwesomeIcon icon={d.icon} className="h-3.5 w-3.5 text-[#0F766E]" />
                    {d.username}
                    <span className="ml-auto rounded border border-[#CBD5E1] bg-[#EEF1F4] px-2 py-0.5 text-xs font-bold text-[#334155]">
                      {d.role}
                    </span>
                  </p>
                  <p className="mt-1 text-xs text-[#475569]">{d.desc}</p>
                </button>
              ))}
            </div>
          )}
        </div>
      </div>
    </div>
  );
}
