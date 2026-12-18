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
      <span className="pointer-events-none absolute top-1/2 left-3.5 -translate-y-1/2 text-sm font-semibold text-[#475569]">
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
        className="block min-h-[44px] w-full rounded-lg border border-[#CBD5E1] bg-white py-2.5 pr-3.5 pl-10 text-base text-[#0A1F3A] tabular-nums placeholder:text-[#475569] transition-colors duration-150 focus-visible:border-[#0F766E] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[#0F766E] disabled:cursor-not-allowed disabled:bg-[#EEF1F4] disabled:text-[#475569]"
      />
    </div>
  );
}
