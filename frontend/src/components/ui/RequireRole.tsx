"use client";

import { usePathname } from "next/navigation";
import { faLock, faRightToBracket } from "@fortawesome/free-solid-svg-icons";
import type { Role } from "@/lib/types";
import { useAuth } from "@/components/providers/AuthProvider";
import { ButtonLink, Card } from "./primitives";
import { EmptyState, LoadingState } from "./feedback";

/** Renders children only for the given roles; otherwise a login / forbidden prompt. */
export function RequireRole({ roles, children }: { roles: Role[]; children: React.ReactNode }) {
  const { ready, role } = useAuth();
  const pathname = usePathname();

  if (!ready) return <LoadingState />;
  if (!role) {
    return (
      <div className="mx-auto max-w-lg px-4 py-20">
        <Card>
          <EmptyState
            icon={faLock}
            title="Diperlukan Masuk Akun Petugas"
            description={`Halaman ini khusus untuk peran ${roles.join(" atau ")}. Silakan masuk terlebih dahulu.`}
            action={
              <ButtonLink href={`/login?next=${encodeURIComponent(pathname)}`} icon={faRightToBracket}>
                Masuk ke Sistem
              </ButtonLink>
            }
          />
        </Card>
      </div>
    );
  }
  if (!roles.includes(role)) {
    return (
      <div className="mx-auto max-w-lg px-4 py-20">
        <Card>
          <EmptyState
            icon={faLock}
            title="Akses Tidak Diizinkan"
            description={`Akun dengan peran ${role} tidak berwenang membuka halaman ini (khusus ${roles.join(" / ")}).`}
            action={<ButtonLink href="/" variant="secondary">Kembali ke Beranda</ButtonLink>}
          />
        </Card>
      </div>
    );
  }
  return <>{children}</>;
}
