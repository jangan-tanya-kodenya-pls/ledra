"use client";

import { cn } from "@/lib/format";

/** Integer Rupiah input with thousand separators (the API only accepts int64 Rupiah). */
export function MoneyInput({
  value,
  onChange,
  id,
  placeholder = "0",
  className,
  disabled,
}: {
  value: number | "";
  onChange: (value: number | "") => void;
  id?: string;
  placeholder?: string;
  className?: string;
  disabled?: boolean;
}) {
  const display = value === "" ? "" : value.toLocaleString("id-ID");
  return (
    <div className={cn("relative", className)}>
      <span className="pointer-events-none absolute top-1/2 left-3 -translate-y-1/2 text-sm font-medium text-slate-400">
        Rp
      </span>
      <input
        id={id}
        inputMode="numeric"
        disabled={disabled}
        placeholder={placeholder}
        value={display}
        onChange={(e) => {
          const digits = e.target.value.replace(/\D/g, "").slice(0, 16);
          onChange(digits === "" ? "" : Number(digits));
        }}
        className="block w-full rounded-lg border-0 bg-white py-2.5 pr-3 pl-10 text-sm text-slate-900 tabular-nums ring-1 ring-slate-200 ring-inset placeholder:text-slate-400 focus:ring-2 focus:ring-emerald-500 focus:ring-inset disabled:bg-slate-50"
      />
    </div>
  );
}
