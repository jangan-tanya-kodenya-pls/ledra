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
            title="Perlu login petugas"
            description={`Halaman ini hanya untuk ${roles.join(" / ")}. Silakan masuk terlebih dahulu.`}
            action={
              <ButtonLink href={`/login?next=${encodeURIComponent(pathname)}`} icon={faRightToBracket}>
                Masuk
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
            title="Akses ditolak"
            description={`Peran ${role} tidak dapat membuka halaman ini (khusus ${roles.join(" / ")}).`}
            action={<ButtonLink href="/" variant="secondary">Kembali ke beranda</ButtonLink>}
          />
        </Card>
      </div>
    );
  }
  return <>{children}</>;
}
