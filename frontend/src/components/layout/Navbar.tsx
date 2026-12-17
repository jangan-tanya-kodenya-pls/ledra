"use client";

import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { useState } from "react";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import type { IconDefinition } from "@fortawesome/fontawesome-svg-core";
import {
  faBars,
  faBriefcase,
  faBullhorn,
  faCubes,
  faFileCircleCheck,
  faFolderTree,
  faHouse,
  faRightFromBracket,
  faRightToBracket,
  faShieldHalved,
  faUserShield,
  faUserTie,
  faXmark,
} from "@fortawesome/free-solid-svg-icons";
import { useAuth } from "@/components/providers/AuthProvider";
import { APP_NAME } from "@/lib/constants";
import { cn } from "@/lib/format";
import { Logo } from "./Logo";

interface NavItem {
  href: string;
  label: string;
  icon: IconDefinition;
}

function isActive(pathname: string, href: string) {
  if (href === "/") return pathname === "/";
  return pathname === href || pathname.startsWith(`${href}/`);
}

/** Static shell used as the Suspense fallback while the pathname is resolved. */
export function NavbarShell() {
  return (
    <header className="sticky top-0 z-40 border-b border-[#CBD5E1] bg-white">
      <div className="mx-auto flex h-16 max-w-7xl items-center px-4 sm:px-6 lg:px-8">
        <Link href="/" className="flex items-center gap-2.5">
          <Logo />
          <span className="font-heading text-base font-bold tracking-tight text-[#0F172A]">{APP_NAME}</span>
        </Link>
      </div>
    </header>
  );
}

export function Navbar() {
  const pathname = usePathname();
  const router = useRouter();
  const { ready, role, username, logout } = useAuth();
  const [open, setOpen] = useState(false);
  const [openedAt, setOpenedAt] = useState(pathname);
  if (openedAt !== pathname) {
    setOpenedAt(pathname);
    setOpen(false);
  }

  // Maximum 5 primary navigation links (Bagian 6).
  const fifthItem: NavItem =
    role === "ADMIN"
      ? { href: "/admin", label: "Workspace Admin", icon: faBriefcase }
      : role === "AUDITOR"
        ? { href: "/auditor", label: "Workspace Auditor", icon: faShieldHalved }
        : { href: "/report", label: "Lapor Warga", icon: faBullhorn };

  const items: NavItem[] = [
    { href: "/", label: "Beranda", icon: faHouse },
    { href: "/projects", label: "Proyek", icon: faFolderTree },
    { href: "/explorer", label: "Live Explorer", icon: faCubes },
    { href: "/verify", label: "Verifikasi Dokumen", icon: faFileCircleCheck },
    fifthItem,
  ];

  return (
    <header className="sticky top-0 z-40 border-b border-[#CBD5E1] bg-white">
      <div className="mx-auto flex h-16 max-w-7xl items-center gap-4 px-4 sm:px-6 lg:px-8">
        <Link
          href="/"
          className="flex shrink-0 cursor-pointer items-center gap-2.5 rounded-lg py-1 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[#0369A1]"
        >
          <Logo />
          <div className="leading-tight">
            <span className="font-heading block text-base font-bold tracking-tight text-[#0F172A]">{APP_NAME}</span>
            <span className="hidden text-xs font-medium text-[#475569] sm:block">Portal Transparansi Anggaran</span>
          </div>
        </Link>

        <nav aria-label="Navigasi utama" className="hidden flex-1 items-center gap-1 lg:flex">
          {items.map((item) => {
            const active = isActive(pathname, item.href);
            return (
              <Link
                key={item.href}
                href={item.href}
                className={cn(
                  "flex min-h-[44px] cursor-pointer items-center gap-2 rounded-lg px-3 py-2 text-sm font-semibold whitespace-nowrap transition-colors duration-150 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[#0369A1]",
                  active
                    ? "bg-[#EFF6FF] text-[#0369A1]"
                    : "text-[#334155] hover:bg-[#EEF1F4] hover:text-[#0F172A]",
                )}
              >
                <FontAwesomeIcon icon={item.icon} className="h-3.5 w-3.5 shrink-0" />
                {item.label}
              </Link>
            );
          })}
        </nav>

        <div className="ml-auto flex items-center gap-2">
          {ready && role ? (
            <div className="hidden items-center gap-2 sm:flex">
              <div className="flex min-h-[44px] items-center gap-2 rounded-lg border border-[#CBD5E1] bg-[#EEF1F4] px-3 py-1.5">
                <span
                  className={cn(
                    "flex h-6 w-6 items-center justify-center rounded-md text-white",
                    role === "ADMIN" ? "bg-[#0369A1]" : "bg-[#0F172A]",
                  )}
                >
                  <FontAwesomeIcon icon={role === "ADMIN" ? faUserTie : faUserShield} className="h-3 w-3" />
                </span>
                <div className="leading-tight">
                  <p className="text-xs font-semibold text-[#0F172A]">{username}</p>
                  <p className="text-xs font-semibold tracking-wide text-[#475569] uppercase">{role}</p>
                </div>
              </div>
              <button
                type="button"
                onClick={() => {
                  logout();
                  router.refresh();
                }}
                className="inline-flex min-h-[44px] min-w-[44px] cursor-pointer items-center justify-center rounded-lg border border-[#CBD5E1] bg-white px-3 text-sm font-semibold text-[#334155] transition-colors hover:border-[#FECACA] hover:bg-[#FEF2F2] hover:text-[#991B1B] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[#0369A1]"
                title="Keluar dari akun petugas"
                aria-label="Keluar dari akun petugas"
              >
                <FontAwesomeIcon icon={faRightFromBracket} className="h-4 w-4" />
              </button>
            </div>
          ) : (
            ready && (
              <Link
                href={`/login?next=${encodeURIComponent(pathname)}`}
                className="hidden min-h-[44px] cursor-pointer items-center gap-2 rounded-lg bg-[#0F172A] px-4 py-2 text-sm font-semibold text-white transition-colors hover:bg-[#1E293B] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[#0369A1] sm:flex"
              >
                <FontAwesomeIcon icon={faRightToBracket} className="h-3.5 w-3.5" />
                Masuk Petugas
              </Link>
            )
          )}

          <button
            type="button"
            onClick={() => setOpen((o) => !o)}
            className="inline-flex min-h-[44px] min-w-[44px] cursor-pointer items-center justify-center rounded-lg border border-[#CBD5E1] text-[#0F172A] transition-colors hover:bg-[#EEF1F4] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[#0369A1] lg:hidden"
            aria-label="Buka menu navigasi"
            aria-expanded={open}
          >
            <FontAwesomeIcon icon={open ? faXmark : faBars} className="h-5 w-5" />
          </button>
        </div>
      </div>

      {open && (
        <div className="fade-in border-t border-[#CBD5E1] bg-white px-4 pt-3 pb-4 lg:hidden">
          <nav aria-label="Navigasi seluler" className="flex flex-col gap-1">
            {items.map((item) => (
              <Link
                key={item.href}
                href={item.href}
                className={cn(
                  "flex min-h-[44px] cursor-pointer items-center gap-3 rounded-lg px-3 py-2.5 text-sm font-semibold",
                  isActive(pathname, item.href)
                    ? "bg-[#EFF6FF] text-[#0369A1]"
                    : "text-[#334155] hover:bg-[#EEF1F4]",
                )}
              >
                <FontAwesomeIcon icon={item.icon} className="h-4 w-4 shrink-0" />
                {item.label}
              </Link>
            ))}
          </nav>
          <div className="mt-3 border-t border-[#CBD5E1] pt-3">
            {role ? (
              <div className="flex items-center justify-between">
                <div className="text-sm">
                  <p className="font-semibold text-[#0F172A]">{username}</p>
                  <p className="text-xs font-medium text-[#475569]">{role}</p>
                </div>
                <button
                  type="button"
                  onClick={() => logout()}
                  className="flex min-h-[44px] cursor-pointer items-center gap-2 rounded-lg border border-[#FECACA] bg-[#FEF2F2] px-3 py-2 text-sm font-semibold text-[#991B1B]"
                >
                  <FontAwesomeIcon icon={faRightFromBracket} className="h-4 w-4" />
                  Keluar
                </button>
              </div>
            ) : (
              <Link
                href={`/login?next=${encodeURIComponent(pathname)}`}
                className="flex min-h-[44px] cursor-pointer items-center justify-center gap-2 rounded-lg bg-[#0F172A] px-3 py-2.5 text-sm font-semibold text-white"
              >
                <FontAwesomeIcon icon={faRightToBracket} className="h-4 w-4" />
                Masuk Petugas
              </Link>
            )}
          </div>
        </div>
      )}
    </header>
  );
}
