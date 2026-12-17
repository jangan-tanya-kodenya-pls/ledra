"use client";

import Link from "next/link";
import { forwardRef } from "react";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import type { IconDefinition } from "@fortawesome/fontawesome-svg-core";
import { faSpinner } from "@fortawesome/free-solid-svg-icons";
import { cn } from "@/lib/format";

/* ---------------------------------- Button --------------------------------- */

type Variant = "primary" | "secondary" | "ghost" | "danger" | "warning" | "dark";
type Size = "sm" | "md" | "lg";

const VARIANT: Record<Variant, string> = {
  primary:
    "bg-[#0369A1] text-white border border-[#0369A1] hover:bg-[#075985] hover:border-[#075985]",
  secondary:
    "bg-white text-[#0F172A] border border-[#CBD5E1] hover:bg-[#EEF1F4]",
  ghost:
    "bg-transparent text-[#334155] border border-transparent hover:bg-[#EEF1F4] hover:text-[#0F172A]",
  danger:
    "bg-[#991B1B] text-white border border-[#991B1B] hover:bg-[#7F1D1D]",
  warning:
    "bg-[#92400E] text-white border border-[#92400E] hover:bg-[#78350F]",
  dark:
    "bg-[#0F172A] text-white border border-[#0F172A] hover:bg-[#1E293B]",
};

const SIZE: Record<Size, string> = {
  sm: "min-h-[44px] gap-1.5 rounded-lg px-3.5 text-sm",
  md: "min-h-[44px] gap-2 rounded-lg px-4 text-sm",
  lg: "min-h-[48px] gap-2.5 rounded-lg px-6 text-base",
};

function buttonClass(variant: Variant, size: Size, className?: string) {
  return cn(
    "inline-flex shrink-0 cursor-pointer items-center justify-center font-semibold whitespace-nowrap transition-colors duration-150 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[#0369A1] focus-visible:ring-offset-2 disabled:cursor-not-allowed disabled:opacity-50",
    VARIANT[variant],
    SIZE[size],
    className,
  );
}

export const Button = forwardRef<
  HTMLButtonElement,
  ButtonBaseProps & React.ButtonHTMLAttributes<HTMLButtonElement>
>(function Button(
  { variant = "primary", size = "md", icon, iconRight, loading, className, children, disabled, type, ...rest },
  ref,
) {
  return (
    <button
      ref={ref}
      type={type ?? "button"}
      disabled={disabled || loading}
      className={buttonClass(variant, size, className)}
      {...rest}
    >
      {loading ? (
        <FontAwesomeIcon icon={faSpinner} spinPulse className="h-[1em] w-[1em]" />
      ) : (
        icon && <FontAwesomeIcon icon={icon} className="h-[1em] w-[1em]" />
      )}
      {children}
      {iconRight && !loading && <FontAwesomeIcon icon={iconRight} className="h-[0.9em] w-[0.9em]" />}
    </button>
  );
});

interface ButtonBaseProps {
  variant?: Variant;
  size?: Size;
  icon?: IconDefinition;
  iconRight?: IconDefinition;
  loading?: boolean;
}

export function ButtonLink({
  href,
  variant = "primary",
  size = "md",
  icon,
  iconRight,
  className,
  children,
  ...rest
}: ButtonBaseProps & { href: string; className?: string; children: React.ReactNode } & Omit<
    React.AnchorHTMLAttributes<HTMLAnchorElement>,
    "href"
  >) {
  return (
    <Link href={href} className={buttonClass(variant, size, className)} {...rest}>
      {icon && <FontAwesomeIcon icon={icon} className="h-[1em] w-[1em]" />}
      {children}
      {iconRight && <FontAwesomeIcon icon={iconRight} className="h-[0.9em] w-[0.9em]" />}
    </Link>
  );
}

/* ----------------------------------- Card ---------------------------------- */

export function Card({
  className,
  children,
  ...rest
}: React.HTMLAttributes<HTMLDivElement>) {
  return (
    <div
      className={cn("rounded-xl border border-[#CBD5E1] bg-white", className)}
      {...rest}
    >
      {children}
    </div>
  );
}

export function CardHeader({
  title,
  subtitle,
  icon,
  action,
  className,
}: {
  title: React.ReactNode;
  subtitle?: React.ReactNode;
  icon?: IconDefinition;
  action?: React.ReactNode;
  className?: string;
}) {
  return (
    <div
      className={cn(
        "flex flex-wrap items-start justify-between gap-3 border-b border-[#CBD5E1] px-5 py-4",
        className,
      )}
    >
      <div className="min-w-0 flex-1">
        <h2 className="font-heading flex items-center gap-2 text-base font-semibold text-[#0F172A]">
          {icon && <FontAwesomeIcon icon={icon} className="h-4 w-4 shrink-0 text-[#0369A1]" />}
          <span className="min-w-0">{title}</span>
        </h2>
        {subtitle && <p className="mt-0.5 text-sm text-[#475569]">{subtitle}</p>}
      </div>
      {action}
    </div>
  );
}

/* ---------------------------------- Badge ---------------------------------- */

export type Tone = "slate" | "emerald" | "amber" | "rose" | "sky" | "violet" | "indigo";

const TONE: Record<Tone, string> = {
  slate: "bg-[#EEF1F4] text-[#334155] border-[#CBD5E1]",
  emerald: "bg-[#ECFDF5] text-[#065F46] border-[#A7F3D0]",
  amber: "bg-[#FFFBEB] text-[#92400E] border-[#FDE68A]",
  rose: "bg-[#FEF2F2] text-[#991B1B] border-[#FECACA]",
  sky: "bg-[#EFF6FF] text-[#1E40AF] border-[#BFDBFE]",
  violet: "bg-[#FFFBEB] text-[#92400E] border-[#FDE68A]",
  indigo: "bg-[#EFF6FF] text-[#1E40AF] border-[#BFDBFE]",
};

export function Badge({
  tone = "slate",
  icon,
  className,
  children,
}: {
  tone?: Tone;
  icon?: IconDefinition;
  className?: string;
  children: React.ReactNode;
}) {
  return (
    <span
      className={cn(
        "inline-flex items-center gap-1.5 rounded-md border px-2.5 py-1 text-xs font-semibold whitespace-nowrap",
        TONE[tone],
        className,
      )}
    >
      {icon && <FontAwesomeIcon icon={icon} className="h-3.5 w-3.5 shrink-0" />}
      {children}
    </span>
  );
}

/* --------------------------------- Inputs ---------------------------------- */

const inputBase =
  "block min-h-[44px] w-full rounded-lg border border-[#CBD5E1] bg-white px-3.5 py-2.5 text-base text-[#0F172A] placeholder:text-[#475569] transition-colors duration-150 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[#0369A1] focus-visible:border-[#0369A1] disabled:cursor-not-allowed disabled:bg-[#EEF1F4] disabled:text-[#475569]";

export const Input = forwardRef<HTMLInputElement, React.InputHTMLAttributes<HTMLInputElement>>(
  function Input({ className, ...rest }, ref) {
    return <input ref={ref} className={cn(inputBase, className)} {...rest} />;
  },
);

export const Textarea = forwardRef<HTMLTextAreaElement, React.TextareaHTMLAttributes<HTMLTextAreaElement>>(
  function Textarea({ className, ...rest }, ref) {
    return <textarea ref={ref} className={cn(inputBase, "min-h-28", className)} {...rest} />;
  },
);

export const Select = forwardRef<HTMLSelectElement, React.SelectHTMLAttributes<HTMLSelectElement>>(
  function Select({ className, children, ...rest }, ref) {
    return (
      <select ref={ref} className={cn(inputBase, "cursor-pointer pr-8", className)} {...rest}>
        {children}
      </select>
    );
  },
);

export function Field({
  label,
  hint,
  error,
  required,
  htmlFor,
  className,
  children,
}: {
  label: React.ReactNode;
  hint?: React.ReactNode;
  error?: React.ReactNode;
  required?: boolean;
  htmlFor?: string;
  className?: string;
  children: React.ReactNode;
}) {
  return (
    <div className={className}>
      <label htmlFor={htmlFor} className="mb-1.5 block text-sm font-semibold text-[#0F172A]">
        {label}
        {required && <span className="ml-1 text-[#991B1B]">*</span>}
      </label>
      {children}
      {error ? (
        <p className="mt-1.5 text-sm font-medium text-[#991B1B]">{error}</p>
      ) : (
        hint && <p className="mt-1.5 text-sm text-[#475569]">{hint}</p>
      )}
    </div>
  );
}

/* --------------------------------- Others ---------------------------------- */

export function Spinner({ className }: { className?: string }) {
  return <FontAwesomeIcon icon={faSpinner} spinPulse className={cn("h-5 w-5 text-[#0369A1]", className)} />;
}

export function Skeleton({ className }: { className?: string }) {
  return <div className={cn("rounded-lg bg-[#EEF1F4]", className)} />;
}

export function ProgressBar({
  value,
  marker,
  tone = "sky",
  className,
  size = "md",
}: {
  value: number;
  /** Optional threshold marker in percent (e.g. required progress). */
  marker?: number;
  tone?: "emerald" | "amber" | "sky" | "rose" | "slate";
  className?: string;
  size?: "sm" | "md";
}) {
  const color = {
    emerald: "bg-[#065F46]",
    amber: "bg-[#D97706]",
    sky: "bg-[#0369A1]",
    rose: "bg-[#991B1B]",
    slate: "bg-[#475569]",
  }[tone];
  const v = Math.min(100, Math.max(0, value));
  return (
    <div className={cn("relative w-full rounded-full bg-[#EEF1F4]", size === "sm" ? "h-2" : "h-3", className)}>
      <div className={cn("h-full rounded-full transition-all duration-200", color)} style={{ width: `${v}%` }} />
      {marker !== undefined && (
        <div
          className="absolute -top-1 -bottom-1 w-0.5 rounded-full bg-[#0F172A]"
          style={{ left: `calc(${Math.min(100, Math.max(0, marker))}% - 1px)` }}
          title={`Syarat minimum ${marker}%`}
        />
      )}
    </div>
  );
}

export function KeyValue({
  label,
  children,
  className,
}: {
  label: React.ReactNode;
  children: React.ReactNode;
  className?: string;
}) {
  return (
    <div className={cn("min-w-0", className)}>
      <dt className="text-xs font-semibold tracking-wide text-[#475569] uppercase">{label}</dt>
      <dd className="mt-1 text-sm break-words text-[#0F172A]">{children}</dd>
    </div>
  );
}

export function PageHeader({
  title,
  description,
  actions,
  eyebrow,
}: {
  title: React.ReactNode;
  description?: React.ReactNode;
  icon?: IconDefinition;
  actions?: React.ReactNode;
  eyebrow?: React.ReactNode;
}) {
  return (
    <div className="mb-8 flex flex-col gap-4 border-b border-[#CBD5E1] pb-6 sm:flex-row sm:items-end sm:justify-between">
      <div className="min-w-0">
        {eyebrow && <div className="mb-1 text-sm font-semibold text-[#0369A1]">{eyebrow}</div>}
        <h1 className="font-heading text-2xl font-bold tracking-tight text-[#0F172A] sm:text-3xl">{title}</h1>
        {description && <p className="mt-1.5 max-w-3xl text-base text-[#334155]">{description}</p>}
      </div>
      {actions && <div className="flex flex-wrap gap-2">{actions}</div>}
    </div>
  );
}
