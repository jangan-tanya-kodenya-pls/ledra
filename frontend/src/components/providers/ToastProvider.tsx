"use client";

import { createContext, useCallback, useContext, useMemo, useState } from "react";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import {
  faCircleCheck,
  faCircleExclamation,
  faCircleInfo,
  faXmark,
} from "@fortawesome/free-solid-svg-icons";
import { cn } from "@/lib/format";

type ToastKind = "success" | "error" | "info";

interface Toast {
  id: number;
  kind: ToastKind;
  title: string;
  message?: string;
}

interface ToastContextValue {
  toast: (kind: ToastKind, title: string, message?: string) => void;
}

const ToastContext = createContext<ToastContextValue | null>(null);

const STYLES: Record<ToastKind, { icon: typeof faCircleInfo; border: string; iconColor: string }> = {
  success: { icon: faCircleCheck, border: "border-[#A7F3D0]", iconColor: "text-[#065F46]" },
  error: { icon: faCircleExclamation, border: "border-[#FECACA]", iconColor: "text-[#991B1B]" },
  info: { icon: faCircleInfo, border: "border-[#99F6E4]", iconColor: "text-[#0F766E]" },
};

let nextId = 1;

export function ToastProvider({ children }: { children: React.ReactNode }) {
  const [toasts, setToasts] = useState<Toast[]>([]);

  const dismiss = useCallback((id: number) => {
    setToasts((ts) => ts.filter((t) => t.id !== id));
  }, []);

  const toast = useCallback(
    (kind: ToastKind, title: string, message?: string) => {
      const id = nextId++;
      setToasts((ts) => [...ts.slice(-3), { id, kind, title, message }]);
      window.setTimeout(() => dismiss(id), kind === "error" ? 7000 : 4500);
    },
    [dismiss],
  );

  const value = useMemo(() => ({ toast }), [toast]);

  return (
    <ToastContext.Provider value={value}>
      {children}
      <div
        aria-live="polite"
        className="pointer-events-none fixed inset-x-0 bottom-0 z-[60] flex flex-col items-center gap-2 p-4 sm:items-end"
      >
        {toasts.map((t) => {
          const s = STYLES[t.kind];
          return (
            <div
              key={t.id}
              className={cn(
                "toast-in pointer-events-auto flex w-full max-w-sm items-start gap-3 rounded-xl border bg-white p-4",
                s.border,
              )}
            >
              <FontAwesomeIcon icon={s.icon} className={cn("mt-0.5 h-5 w-5 shrink-0", s.iconColor)} />
              <div className="min-w-0 flex-1">
                <p className="text-sm font-semibold text-[#0A1F3A]">{t.title}</p>
                {t.message && <p className="mt-0.5 break-words text-sm text-[#334155]">{t.message}</p>}
              </div>
              <button
                type="button"
                onClick={() => dismiss(t.id)}
                className="inline-flex h-8 w-8 cursor-pointer items-center justify-center rounded-md text-[#475569] transition-colors hover:bg-[#EEF1F4] hover:text-[#0A1F3A] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[#0F766E]"
                aria-label="Tutup notifikasi"
              >
                <FontAwesomeIcon icon={faXmark} className="h-4 w-4" />
              </button>
            </div>
          );
        })}
      </div>
    </ToastContext.Provider>
  );
}

export function useToast(): ToastContextValue {
  const ctx = useContext(ToastContext);
  if (!ctx) throw new Error("useToast must be used inside <ToastProvider>");
  return ctx;
}
