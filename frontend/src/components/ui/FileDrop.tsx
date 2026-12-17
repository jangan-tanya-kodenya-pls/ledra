"use client";

import { useId, useRef, useState } from "react";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import { faCloudArrowUp, faFileImage, faFilePdf, faFile, faXmark } from "@fortawesome/free-solid-svg-icons";
import { cn, formatBytes } from "@/lib/format";

export function FileDrop({
  file,
  onChange,
  accept = "application/pdf,image/jpeg,image/png",
  hint = "PDF, JPEG, atau PNG · maks 10 MB",
  compact,
}: {
  file: File | null;
  onChange: (file: File | null) => void;
  accept?: string;
  hint?: string;
  compact?: boolean;
}) {
  const id = useId();
  const inputRef = useRef<HTMLInputElement>(null);
  const [dragging, setDragging] = useState(false);

  const icon = !file
    ? faCloudArrowUp
    : file.type === "application/pdf"
      ? faFilePdf
      : file.type.startsWith("image/")
        ? faFileImage
        : faFile;

  if (file) {
    return (
      <div className="flex items-center gap-3 rounded-xl border border-[#A7F3D0] bg-[#ECFDF5] p-3.5">
        <span className="flex h-10 w-10 shrink-0 items-center justify-center rounded-lg border border-[#A7F3D0] bg-white text-[#065F46]">
          <FontAwesomeIcon icon={icon} className="h-5 w-5" />
        </span>
        <div className="min-w-0 flex-1">
          <p className="truncate text-sm font-semibold text-[#0F172A]">{file.name}</p>
          <p className="text-xs text-[#334155]">
            {file.type || "format tidak diketahui"} · {formatBytes(file.size)}
          </p>
        </div>
        <button
          type="button"
          onClick={() => {
            onChange(null);
            if (inputRef.current) inputRef.current.value = "";
          }}
          className="inline-flex min-h-[44px] min-w-[44px] cursor-pointer items-center justify-center rounded-lg text-[#475569] transition-colors hover:bg-white hover:text-[#991B1B] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[#0369A1]"
          aria-label="Hapus berkas"
        >
          <FontAwesomeIcon icon={faXmark} className="h-4 w-4" />
        </button>
      </div>
    );
  }

  return (
    <label
      htmlFor={id}
      onDragOver={(e) => {
        e.preventDefault();
        setDragging(true);
      }}
      onDragLeave={() => setDragging(false)}
      onDrop={(e) => {
        e.preventDefault();
        setDragging(false);
        const f = e.dataTransfer.files?.[0];
        if (f) onChange(f);
      }}
      className={cn(
        "flex cursor-pointer flex-col items-center justify-center rounded-xl border-2 border-dashed text-center transition-colors duration-150 focus-within:ring-2 focus-within:ring-[#0369A1]",
        compact ? "gap-1.5 px-4 py-5" : "gap-3 px-6 py-10",
        dragging
          ? "border-[#0369A1] bg-[#EFF6FF]"
          : "border-[#CBD5E1] bg-[#EEF1F4]/60 hover:border-[#0369A1] hover:bg-[#EFF6FF]/60",
      )}
    >
      <span
        className={cn(
          "flex items-center justify-center rounded-xl border border-[#CBD5E1] bg-white text-[#0369A1]",
          compact ? "h-10 w-10" : "h-12 w-12",
        )}
      >
        <FontAwesomeIcon icon={faCloudArrowUp} className={compact ? "h-4 w-4" : "h-5 w-5"} />
      </span>
      <div>
        <p className="text-sm font-medium text-[#334155]">
          <span className="font-semibold text-[#0369A1]">Pilih berkas</span> atau seret ke area ini
        </p>
        <p className="mt-0.5 text-xs text-[#475569]">{hint}</p>
      </div>
      <input
        ref={inputRef}
        id={id}
        type="file"
        accept={accept}
        className="sr-only"
        onChange={(e) => onChange(e.target.files?.[0] ?? null)}
      />
    </label>
  );
}
