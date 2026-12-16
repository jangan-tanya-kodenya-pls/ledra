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
      <div className="flex items-center gap-3 rounded-xl border border-emerald-200 bg-emerald-50/60 p-3">
        <span className="flex h-10 w-10 shrink-0 items-center justify-center rounded-lg bg-white text-emerald-600 ring-1 ring-emerald-100">
          <FontAwesomeIcon icon={icon} className="h-5 w-5" />
        </span>
        <div className="min-w-0 flex-1">
          <p className="truncate text-sm font-medium text-slate-900">{file.name}</p>
          <p className="text-xs text-slate-500">
            {file.type || "tipe tidak diketahui"} · {formatBytes(file.size)}
          </p>
        </div>
        <button
          type="button"
          onClick={() => {
            onChange(null);
            if (inputRef.current) inputRef.current.value = "";
          }}
          className="rounded-lg p-2 text-slate-400 transition hover:bg-white hover:text-rose-600"
          aria-label="Hapus file"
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
        "flex cursor-pointer flex-col items-center justify-center rounded-xl border-2 border-dashed text-center transition",
        compact ? "gap-1.5 px-4 py-5" : "gap-3 px-6 py-10",
        dragging
          ? "border-emerald-500 bg-emerald-50"
          : "border-slate-200 bg-slate-50/50 hover:border-emerald-300 hover:bg-emerald-50/40",
      )}
    >
      <span
        className={cn(
          "flex items-center justify-center rounded-2xl bg-white text-emerald-600 shadow-sm ring-1 ring-slate-100",
          compact ? "h-9 w-9" : "h-12 w-12",
        )}
      >
        <FontAwesomeIcon icon={faCloudArrowUp} className={compact ? "h-4 w-4" : "h-5 w-5"} />
      </span>
      <div>
        <p className="text-sm font-medium text-slate-700">
          <span className="text-emerald-700">Pilih file</span> atau seret ke sini
        </p>
        <p className="mt-0.5 text-xs text-slate-500">{hint}</p>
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
