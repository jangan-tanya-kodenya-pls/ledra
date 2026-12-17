"use client";

import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { useState } from "react";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import type { IconDefinition } from "@fortawesome/fontawesome-svg-core";
import {
  faBars,
  faCubes,
  faFileCircleCheck,
  faPlus,
  faHouse,
  faMagnifyingGlassChart,
  faBullhorn,
  faRightFromBracket,
  faRightToBracket,
  faUserShield,
  faUserTie,
  faXmark,
  faFolderTree,
} from "@fortawesome/free-solid-svg-icons";
import { useAuth } from "@/components/providers/AuthProvider";
import { APP_NAME } from "@/lib/constants";
import { cn } from "@/lib/format";
import { Logo } from "./Logo";

interface NavItem {
  href: string;
  label: string;
  icon: IconDefinition;
  auth?: boolean;
}

const NAV: NavItem[] = [
  { href: "/", label: "Beranda", icon: faHouse },
  { href: "/projects", label: "Proyek", icon: faFolderTree },
  { href: "/explorer", label: "Explorer", icon: faCubes },
  { href: "/verify", label: "Verifikasi", icon: faFileCircleCheck },
  { href: "/report", label: "Lapor", icon: faBullhorn },
  { href: "/audit", label: "Audit", icon: faMagnifyingGlassChart, auth: true },
];

function isActive(pathname: string, href: string) {
  if (href === "/") return pathname === "/";
  return pathname === href || pathname.startsWith(`${href}/`);
}

/** Static shell used as the Suspense fallback while the pathname is resolved. */
export function NavbarShell() {
  return (
    <header className="sticky top-0 z-40 border-b border-slate-200/70 bg-white/80 backdrop-blur-xl">
      <div className="mx-auto flex h-16 max-w-7xl items-center px-4 sm:px-6 lg:px-8">
        <Link href="/" className="flex items-center gap-2.5">
          <Logo />
          <span className="text-base font-bold tracking-tight text-slate-900">{APP_NAME}</span>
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
  // Close the mobile menu after navigation (state adjusted during render, no effect needed).
  if (openedAt !== pathname) {
    setOpenedAt(pathname);
    setOpen(false);
  }

  const items = NAV.filter((n) => !n.auth || role);

  return (
    <header className="sticky top-0 z-40 border-b border-slate-200/70 bg-white/80 backdrop-blur-xl">
      <div className="mx-auto flex h-16 max-w-7xl items-center gap-6 px-4 sm:px-6 lg:px-8">
        <Link href="/" className="flex shrink-0 items-center gap-2.5">
          <Logo />
          <span className="text-base font-bold tracking-tight text-slate-900">{APP_NAME}</span>
        </Link>

        <nav className="hidden flex-1 items-center gap-1 lg:flex">
          {items.map((item) => (
            <Link
              key={item.href}
              href={item.href}
              className={cn(
                "flex items-center gap-2 rounded-lg px-3 py-2 text-sm font-medium transition",
                isActive(pathname, item.href)
                  ? "bg-emerald-50 text-emerald-800"
                  : "text-slate-600 hover:bg-slate-100 hover:text-slate-900",
              )}
            >
              <FontAwesomeIcon icon={item.icon} className="h-3.5 w-3.5 opacity-80" />
              {item.label}
            </Link>
          ))}
        </nav>

        <div className="ml-auto flex items-center gap-2">
          {ready && role ? (
            <div className="hidden items-center gap-2 sm:flex">
              {role === "ADMIN" && (
                <Link
                  href="/projects/new"
                  className="hidden items-center gap-2 rounded-lg bg-emerald-600 px-3 py-2 text-sm font-semibold text-white shadow-sm transition hover:bg-emerald-700 md:flex"
                >
                  <FontAwesomeIcon icon={faPlus} className="h-3.5 w-3.5" />
                  Proyek Baru
                </Link>
              )}
              <div className="flex items-center gap-2 rounded-full bg-slate-100 py-1 pr-3 pl-1">
                <span
                  className={cn(
                    "flex h-7 w-7 items-center justify-center rounded-full text-white",
                    role === "ADMIN" ? "bg-emerald-600" : "bg-indigo-600",
                  )}
                >
                  <FontAwesomeIcon icon={role === "ADMIN" ? faUserTie : faUserShield} className="h-3.5 w-3.5" />
                </span>
                <div className="leading-tight">
                  <p className="text-xs font-semibold text-slate-900">{username}</p>
                  <p className="text-[10px] font-medium tracking-wide text-slate-500 uppercase">{role}</p>
                </div>
              </div>
              <button
                type="button"
                onClick={() => {
                  logout();
                  router.refresh();
                }}
                className="rounded-lg p-2 text-slate-500 transition hover:bg-rose-50 hover:text-rose-600"
                title="Keluar"
                aria-label="Keluar"
              >
                <FontAwesomeIcon icon={faRightFromBracket} className="h-4 w-4" />
              </button>
            </div>
          ) : (
            ready && (
              <Link
                href={`/login?next=${encodeURIComponent(pathname)}`}
                className="hidden items-center gap-2 rounded-lg bg-slate-900 px-3.5 py-2 text-sm font-semibold text-white shadow-sm transition hover:bg-slate-800 sm:flex"
              >
                <FontAwesomeIcon icon={faRightToBracket} className="h-3.5 w-3.5" />
                Masuk Petugas
              </Link>
            )
          )}

          <button
            type="button"
            onClick={() => setOpen((o) => !o)}
            className="rounded-lg p-2 text-slate-600 transition hover:bg-slate-100 lg:hidden"
            aria-label="Menu"
            aria-expanded={open}
          >
            <FontAwesomeIcon icon={open ? faXmark : faBars} className="h-5 w-5" />
          </button>
        </div>
      </div>

      {open && (
        <div className="fade-in border-t border-slate-200 bg-white px-4 pt-2 pb-4 lg:hidden">
          <nav className="flex flex-col gap-1">
            {items.map((item) => (
              <Link
                key={item.href}
                href={item.href}
                className={cn(
                  "flex items-center gap-3 rounded-lg px-3 py-2.5 text-sm font-medium",
                  isActive(pathname, item.href) ? "bg-emerald-50 text-emerald-800" : "text-slate-700 hover:bg-slate-50",
                )}
              >
                <FontAwesomeIcon icon={item.icon} className="h-4 w-4 w-5 opacity-80" />
                {item.label}
              </Link>
            ))}
          </nav>
          <div className="mt-3 border-t border-slate-100 pt-3">
            {role ? (
              <div className="flex items-center justify-between">
                <div className="text-sm">
                  <p className="font-semibold text-slate-900">{username}</p>
                  <p className="text-xs text-slate-500">{role}</p>
                </div>
                <button
                  type="button"
                  onClick={() => logout()}
                  className="flex items-center gap-2 rounded-lg px-3 py-2 text-sm font-medium text-rose-600 hover:bg-rose-50"
                >
                  <FontAwesomeIcon icon={faRightFromBracket} className="h-4 w-4" />
                  Keluar
                </button>
              </div>
            ) : (
              <Link
                href={`/login?next=${encodeURIComponent(pathname)}`}
                className="flex items-center justify-center gap-2 rounded-lg bg-slate-900 px-3 py-2.5 text-sm font-semibold text-white"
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
