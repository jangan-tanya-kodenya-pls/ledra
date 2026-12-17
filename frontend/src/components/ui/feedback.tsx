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
    <div className={cn("flex flex-col items-center justify-center gap-3 py-16 text-sm font-medium text-[#334155]", className)}>
      <Spinner className="h-6 w-6" />
      <span>{label}</span>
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
      <span className="flex h-12 w-12 items-center justify-center rounded-xl border border-[#CBD5E1] bg-[#EEF1F4] text-[#475569]">
        <FontAwesomeIcon icon={icon} className="h-5 w-5" />
      </span>
      <p className="font-heading mt-4 text-base font-semibold text-[#0F172A]">{title}</p>
      {description && <p className="mt-1 max-w-md text-sm text-[#475569]">{description}</p>}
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
      <span className="flex h-12 w-12 items-center justify-center rounded-xl border border-[#FECACA] bg-[#FEF2F2] text-[#991B1B]">
        <FontAwesomeIcon icon={offline ? faPlugCircleXmark : faTriangleExclamation} className="h-5 w-5" />
      </span>
      <p className="font-heading mt-4 text-base font-semibold text-[#0F172A]">{describeCode(code)}</p>
      <p className="mt-1 max-w-md text-sm text-[#475569]">{error.message}</p>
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
    info: "border-[#BFDBFE] bg-[#EFF6FF] text-[#1E40AF]",
    success: "border-[#A7F3D0] bg-[#ECFDF5] text-[#065F46]",
    warning: "border-[#FDE68A] bg-[#FFFBEB] text-[#92400E]",
    danger: "border-[#FECACA] bg-[#FEF2F2] text-[#991B1B]",
  }[tone];
  return (
    <div className={cn("flex gap-3 rounded-xl border p-4 text-sm", style, className)}>
      {icon && <FontAwesomeIcon icon={icon} className="mt-0.5 h-4 w-4 shrink-0" />}
      <div className="min-w-0 flex-1">
        {title && <p className="font-semibold">{title}</p>}
        {children && <div className={cn(Boolean(title) && "mt-1")}>{children}</div>}
      </div>
    </div>
  );
}

/** List of rejection / error codes with plain-language Indonesian explanations. */
export function ReasonList({ codes, className }: { codes: string[]; className?: string }) {
  if (!codes.length) return null;
  return (
    <ul className={cn("space-y-2", className)}>
      {codes.map((code) => {
        const rule = ruleForCode(code);
        return (
          <li key={code} className="flex items-start gap-2.5 rounded-lg border border-[#FECACA] bg-white p-3">
            <span className="mt-0.5 flex h-5 w-5 shrink-0 items-center justify-center rounded-full bg-[#FEF2F2] text-[#991B1B]">
              <FontAwesomeIcon icon={faXmark} className="h-3 w-3" />
            </span>
            <div className="min-w-0 text-sm">
              <p className="font-semibold text-[#0F172A]">{describeCode(code)}</p>
              <p className="mt-0.5 font-mono text-xs text-[#475569]">
                {rule && <span className="mr-1.5 rounded bg-[#EEF1F4] px-1.5 py-0.5 font-semibold text-[#0F172A]">{rule}</span>}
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
  if (!value) return <span className="text-[#475569]">-</span>;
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
          className={cn(
            "cursor-pointer font-mono text-[0.8125rem] font-medium text-[#0369A1] hover:text-[#075985] hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[#0369A1]",
            full && "break-all",
          )}
        >
          {text}
        </Link>
      ) : (
        <span title={value} className={cn("font-mono text-[0.8125rem] text-[#334155]", full && "break-all")}>
          {text}
        </span>
      )}
      <button
        type="button"
        onClick={copy}
        className="inline-flex h-8 w-8 shrink-0 cursor-pointer items-center justify-center rounded-md text-[#475569] transition-colors hover:bg-[#EEF1F4] hover:text-[#0F172A] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[#0369A1]"
        aria-label="Salin nilai"
        title="Salin nilai"
      >
        <FontAwesomeIcon icon={copied ? faCheck : faCopy} className={cn("h-3.5 w-3.5", copied && "text-[#065F46]")} />
      </button>
    </span>
  );
}

export function JsonView({ value, className }: { value: unknown; className?: string }) {
  return (
    <pre
      className={cn(
        "scrollbar-thin max-h-96 overflow-auto rounded-lg border border-[#CBD5E1] bg-[#0F172A] p-4 font-mono text-xs leading-relaxed text-[#E2E8F0]",
        className,
      )}
    >
      {JSON.stringify(value, null, 2)}
    </pre>
  );
}
