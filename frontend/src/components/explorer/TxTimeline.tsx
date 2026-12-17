"use client";

import { useState } from "react";
import Link from "next/link";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import {
  faBullhorn,
  faChartLine,
  faChevronDown,
  faCircleNodes,
  faFileCircleCheck,
  faFolderPlus,
  faHandHoldingDollar,
  faLockOpen,
  faMoneyBillTransfer,
  faSnowflake,
  faUserPlus,
  faCheckToSlot,
} from "@fortawesome/free-solid-svg-icons";
import type { IconDefinition } from "@fortawesome/fontawesome-svg-core";
import type { TxLocation } from "@/lib/types";
import { ACTOR_ROLE_LABEL, PAYMENT_STATUS_LABEL, TX_TYPE_LABEL } from "@/lib/constants";
import { cn, formatDateTime, formatRupiah } from "@/lib/format";
import { Hash, JsonView, ReasonList } from "@/components/ui/feedback";
import { ReceiptBadge } from "@/components/ui/StatusBadge";

export const TX_ICON: Record<string, IconDefinition> = {
  GENESIS: faCircleNodes,
  PROJECT_CREATED: faFolderPlus,
  MILESTONE_PROGRESS_UPDATED: faChartLine,
  DOCUMENT_REGISTERED: faFileCircleCheck,
  DISBURSEMENT_REQUESTED: faHandHoldingDollar,
  PAYMENT_STATUS_RECORDED: faMoneyBillTransfer,
  PROJECT_FROZEN: faSnowflake,
  PROJECT_UNFROZEN: faLockOpen,
  CITIZEN_REPORT_FILED: faBullhorn,
  VALIDATOR_JOIN_REQUESTED: faUserPlus,
  VALIDATOR_VOTE: faCheckToSlot,
};

/** One-line plain-language summary of a tx payload. */
export function summarizePayload(type: string, p: Record<string, unknown>): string {
  const s = (k: string) => (p[k] === undefined || p[k] === null ? "" : String(p[k]));
  switch (type) {
    case "GENESIS":
      return "Inisialisasi jaringan dan penetapan validator awal";
    case "PROJECT_CREATED":
      return `${s("code")} · ${s("name")} · pagu ${formatRupiah(Number(p.budget_ceiling ?? 0))}`;
    case "MILESTONE_PROGRESS_UPDATED":
      return `Tahapan ${s("milestone_id")} diperbarui menjadi ${s("progress")}%${p.note ? ` · ${s("note")}` : ""}`;
    case "DOCUMENT_REGISTERED":
      return `Tahapan ${s("milestone_id")} · ${s("doc_type")} · ${s("file_name")}`;
    case "DISBURSEMENT_REQUESTED":
      return `Tahapan ${s("milestone_id")} · ${formatRupiah(Number(p.amount ?? 0))} · Faktur ${s("invoice_number")}`;
    case "PAYMENT_STATUS_RECORDED": {
      const st = s("status");
      const label = PAYMENT_STATUS_LABEL[st] ?? st;
      return `${label}${p.bank_reference ? ` · ref ${s("bank_reference")}` : ""}${p.attempt ? ` · percobaan ${s("attempt")}` : ""}`;
    }
    case "PROJECT_FROZEN":
    case "PROJECT_UNFROZEN":
      return s("reason");
    case "CITIZEN_REPORT_FILED":
      return `Kategori ${s("category")} · ID ${s("report_id")}`;
    case "VALIDATOR_JOIN_REQUESTED":
      return `${s("validator_id")} · ${s("organization")}`;
    case "VALIDATOR_VOTE":
      return `${s("action")} untuk ${s("candidate_id")}`;
    default:
      return "";
  }
}

export function TxTimeline({ items, showProject }: { items: TxLocation[]; showProject?: boolean }) {
  const [open, setOpen] = useState<string | null>(null);
  return (
    <ol className="relative ml-4 border-l-2 border-[#CBD5E1]">
      {items.map((loc) => {
        const { tx, receipt } = loc;
        const rejected = receipt.status === "REJECTED";
        const expanded = open === tx.hash;
        const projectId = typeof tx.payload?.project_id === "string" ? tx.payload.project_id : undefined;
        return (
          <li key={tx.hash} className="relative pb-6 pl-8 last:pb-0">
            <span
              className={cn(
                "absolute top-0 -left-[17px] flex h-8 w-8 items-center justify-center rounded-full border ring-4 ring-[#F7F6F2]",
                rejected
                  ? "border-[#FECACA] bg-[#FEF2F2] text-[#991B1B]"
                  : "border-[#A7F3D0] bg-[#ECFDF5] text-[#065F46]",
              )}
            >
              <FontAwesomeIcon icon={TX_ICON[tx.type] ?? faCircleNodes} className="h-3.5 w-3.5" />
            </span>
            <div
              className={cn(
                "rounded-xl border p-4",
                rejected ? "border-[#FECACA] bg-[#FEF2F2]/50" : "border-[#CBD5E1] bg-white",
              )}
            >
              <div className="flex flex-wrap items-center gap-2">
                <p className="font-heading font-semibold text-[#0F172A]">{TX_TYPE_LABEL[tx.type] ?? tx.type}</p>
                <ReceiptBadge status={receipt.status} />
                {receipt.event && (
                  <span className="rounded border border-[#BFDBFE] bg-[#EFF6FF] px-2 py-0.5 font-mono text-xs font-semibold text-[#1E40AF]">
                    {receipt.event}
                  </span>
                )}
                <span className="ml-auto text-xs font-medium text-[#475569] tabular-nums">
                  {formatDateTime(tx.timestamp_ms)}
                </span>
              </div>
              <p className="mt-1.5 text-sm text-[#334155]">{summarizePayload(tx.type, tx.payload ?? {})}</p>
              <div className="mt-3 flex flex-wrap items-center gap-x-4 gap-y-2 text-xs text-[#475569]">
                <span>
                  Dicatat oleh <span className="font-semibold text-[#0F172A]">{tx.actor}</span> (
                  {ACTOR_ROLE_LABEL[tx.actor_role] ?? tx.actor_role})
                </span>
                <span>
                  Blok{" "}
                  <Link
                    href={`/explorer/blocks/${loc.block_height}`}
                    className="cursor-pointer font-mono font-semibold text-[#0369A1] hover:underline"
                  >
                    #{loc.block_height}
                  </Link>
                </span>
                <span>
                  Catatan <Hash value={tx.hash} href={`/explorer/tx/${tx.hash}`} head={8} tail={6} />
                </span>
                {showProject && projectId && (
                  <Link
                    href={`/projects/${projectId}`}
                    className="cursor-pointer font-semibold text-[#0369A1] hover:underline"
                  >
                    Buka proyek
                  </Link>
                )}
                <button
                  type="button"
                  onClick={() => setOpen(expanded ? null : tx.hash)}
                  className="ml-auto inline-flex min-h-[36px] cursor-pointer items-center gap-1.5 rounded-md border border-[#CBD5E1] bg-white px-2.5 py-1 text-xs font-semibold text-[#334155] hover:bg-[#EEF1F4] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[#0369A1]"
                >
                  Bukti Kriptografi &amp; JSON
                  <FontAwesomeIcon icon={faChevronDown} className={cn("h-2.5 w-2.5 transition-transform", expanded && "rotate-180")} />
                </button>
              </div>
              {rejected && receipt.codes.length > 0 && <ReasonList codes={receipt.codes} className="mt-3" />}
              {expanded && <JsonView value={tx.payload} className="mt-3" />}
            </div>
          </li>
        );
      })}
    </ol>
  );
}
