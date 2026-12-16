"use client";

import { useState } from "react";
import Link from "next/link";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import type { IconDefinition } from "@fortawesome/fontawesome-svg-core";
import {
  faCheck,
  faCopy,
  faFolderOpen,
  faPlugCircleXmark,
  faRotateRight,
  faTriangleExclamation,
  faXmark,
} from "@fortawesome/free-solid-svg-icons";
import { ApiError } from "@/lib/api";
import { describeCode, ruleForCode } from "@/lib/constants";
import { cn, shortHash } from "@/lib/format";
import { Button, Spinner } from "./primitives";

export function LoadingState({ label = "Memuat data…", className }: { label?: string; className?: string }) {
  return (
    <div className={cn("flex flex-col items-center justify-center gap-3 py-16 text-sm text-slate-500", className)}>
      <Spinner className="h-6 w-6" />
      {label}
    </div>
  );
}

export function EmptyState({
  icon = faFolderOpen,
  title,
  description,
  action,
  className,
}: {
  icon?: IconDefinition;
  title: string;
  description?: React.ReactNode;
  action?: React.ReactNode;
  className?: string;
}) {
  return (
    <div className={cn("flex flex-col items-center justify-center px-6 py-14 text-center", className)}>
      <span className="flex h-12 w-12 items-center justify-center rounded-2xl bg-slate-100 text-slate-400">
        <FontAwesomeIcon icon={icon} className="h-5 w-5" />
      </span>
      <p className="mt-4 text-sm font-semibold text-slate-900">{title}</p>
      {description && <p className="mt-1 max-w-sm text-sm text-slate-500">{description}</p>}
      {action && <div className="mt-5">{action}</div>}
    </div>
  );
}

export function ErrorState({
  error,
  onRetry,
  className,
}: {
  error: ApiError | Error;
  onRetry?: () => void;
  className?: string;
}) {
  const code = error instanceof ApiError ? error.code : "ERR_INTERNAL";
  const offline = code === "ERR_NETWORK" || (error instanceof ApiError && error.status >= 500 && error.status !== 503);
  return (
    <div className={cn("flex flex-col items-center justify-center px-6 py-14 text-center", className)}>
      <span className="flex h-12 w-12 items-center justify-center rounded-2xl bg-rose-50 text-rose-500">
        <FontAwesomeIcon icon={offline ? faPlugCircleXmark : faTriangleExclamation} className="h-5 w-5" />
      </span>
      <p className="mt-4 text-sm font-semibold text-slate-900">{describeCode(code)}</p>
      <p className="mt-1 max-w-md text-sm text-slate-500">{error.message}</p>
      {onRetry && (
        <Button variant="secondary" size="sm" icon={faRotateRight} onClick={onRetry} className="mt-5">
          Coba lagi
        </Button>
      )}
    </div>
  );
}

export function Alert({
  tone = "info",
  title,
  icon,
  children,
  className,
}: {
  tone?: "info" | "success" | "warning" | "danger";
  title?: React.ReactNode;
  icon?: IconDefinition;
  children?: React.ReactNode;
  className?: string;
}) {
  const style = {
    info: "border-sky-200 bg-sky-50 text-sky-900 [&_.alert-icon]:text-sky-600",
    success: "border-emerald-200 bg-emerald-50 text-emerald-900 [&_.alert-icon]:text-emerald-600",
    warning: "border-amber-200 bg-amber-50 text-amber-900 [&_.alert-icon]:text-amber-600",
    danger: "border-rose-200 bg-rose-50 text-rose-900 [&_.alert-icon]:text-rose-600",
  }[tone];
  return (
    <div className={cn("flex gap-3 rounded-xl border p-4 text-sm", style, className)}>
      {icon && <FontAwesomeIcon icon={icon} className="alert-icon mt-0.5 h-4 w-4 shrink-0" />}
      <div className="min-w-0 flex-1">
        {title && <p className="font-semibold">{title}</p>}
        {children && <div className={cn(Boolean(title) && "mt-1", "opacity-90")}>{children}</div>}
      </div>
    </div>
  );
}

/** List of rejection / error codes with human explanations. */
export function ReasonList({ codes, className }: { codes: string[]; className?: string }) {
  if (!codes.length) return null;
  return (
    <ul className={cn("space-y-2", className)}>
      {codes.map((code) => {
        const rule = ruleForCode(code);
        return (
          <li key={code} className="flex items-start gap-2.5 rounded-lg bg-white/70 p-2.5 ring-1 ring-rose-100">
            <span className="mt-0.5 flex h-5 w-5 shrink-0 items-center justify-center rounded-full bg-rose-100 text-rose-600">
              <FontAwesomeIcon icon={faXmark} className="h-3 w-3" />
            </span>
            <div className="min-w-0 text-sm">
              <p className="font-medium text-slate-900">{describeCode(code)}</p>
              <p className="mt-0.5 font-mono text-xs text-slate-500">
                {rule && <span className="mr-1.5 rounded bg-slate-100 px-1 py-px font-semibold text-slate-700">{rule}</span>}
                {code}
              </p>
            </div>
          </li>
        );
      })}
    </ul>
  );
}

/** Monospace hash with copy button and optional link. */
export function Hash({
  value,
  href,
  head = 10,
  tail = 8,
  full,
  className,
}: {
  value: string | undefined | null;
  href?: string;
  head?: number;
  tail?: number;
  full?: boolean;
  className?: string;
}) {
  const [copied, setCopied] = useState(false);
  if (!value) return <span className="text-slate-400">-</span>;
  const text = full ? value : shortHash(value, head, tail);

  const copy = async (e: React.MouseEvent) => {
    e.preventDefault();
    e.stopPropagation();
    try {
      await navigator.clipboard.writeText(value);
      setCopied(true);
      window.setTimeout(() => setCopied(false), 1500);
    } catch {}
  };

  return (
    <span className={cn("inline-flex max-w-full items-center gap-1.5 align-middle", className)}>
      {href ? (
        <Link
          href={href}
          title={value}
          className={cn("font-mono text-[0.8125rem] text-emerald-700 hover:text-emerald-900 hover:underline", full && "break-all")}
        >
          {text}
        </Link>
      ) : (
        <span title={value} className={cn("font-mono text-[0.8125rem] text-slate-700", full && "break-all")}>
          {text}
        </span>
      )}
      <button
        type="button"
        onClick={copy}
        className="shrink-0 rounded p-0.5 text-slate-400 transition hover:bg-slate-100 hover:text-slate-700"
        aria-label="Salin"
        title="Salin"
      >
        <FontAwesomeIcon icon={copied ? faCheck : faCopy} className={cn("h-3 w-3", copied && "text-emerald-600")} />
      </button>
    </span>
  );
}

export function JsonView({ value, className }: { value: unknown; className?: string }) {
  return (
    <pre
      className={cn(
        "scrollbar-thin max-h-96 overflow-auto rounded-xl bg-slate-950 p-4 font-mono text-xs leading-relaxed text-emerald-200",
        className,
      )}
    >
      {JSON.stringify(value, null, 2)}
    </pre>
  );
}
