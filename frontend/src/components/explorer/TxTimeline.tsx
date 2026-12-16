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
import { TX_TYPE_LABEL } from "@/lib/constants";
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

/** One-line human summary of a tx payload. */
export function summarizePayload(type: string, p: Record<string, unknown>): string {
  const s = (k: string) => (p[k] === undefined || p[k] === null ? "" : String(p[k]));
  switch (type) {
    case "PROJECT_CREATED":
      return `${s("code")} · ${s("name")} · pagu ${formatRupiah(Number(p.budget_ceiling ?? 0))}`;
    case "MILESTONE_PROGRESS_UPDATED":
      return `${s("milestone_id")} → ${s("progress")}%${p.note ? ` · ${s("note")}` : ""}`;
    case "DOCUMENT_REGISTERED":
      return `${s("milestone_id")} · ${s("doc_type")} · ${s("file_name")}`;
    case "DISBURSEMENT_REQUESTED":
      return `${s("milestone_id")} · ${formatRupiah(Number(p.amount ?? 0))} · ${s("invoice_number")}`;
    case "PAYMENT_STATUS_RECORDED":
      return `${s("status")}${p.bank_reference ? ` · ref ${s("bank_reference")}` : ""}${p.attempt ? ` · percobaan ${s("attempt")}` : ""}`;
    case "PROJECT_FROZEN":
    case "PROJECT_UNFROZEN":
      return s("reason");
    case "CITIZEN_REPORT_FILED":
      return `${s("category")} · ${s("report_id")}`;
    case "VALIDATOR_JOIN_REQUESTED":
      return `${s("validator_id")} · ${s("organization")}`;
    case "VALIDATOR_VOTE":
      return `${s("action")} ${s("candidate_id")}`;
    default:
      return "";
  }
}

export function TxTimeline({ items, showProject }: { items: TxLocation[]; showProject?: boolean }) {
  const [open, setOpen] = useState<string | null>(null);
  return (
    <ol className="relative ml-4 border-l-2 border-slate-100">
      {items.map((loc) => {
        const { tx, receipt } = loc;
        const rejected = receipt.status === "REJECTED";
        const expanded = open === tx.hash;
        const projectId = typeof tx.payload?.project_id === "string" ? tx.payload.project_id : undefined;
        return (
          <li key={tx.hash} className="relative pb-6 pl-8 last:pb-0">
            <span
              className={cn(
                "absolute top-0 -left-[17px] flex h-8 w-8 items-center justify-center rounded-full ring-4 ring-white",
                rejected ? "bg-rose-100 text-rose-600" : "bg-emerald-100 text-emerald-700",
              )}
            >
              <FontAwesomeIcon icon={TX_ICON[tx.type] ?? faCircleNodes} className="h-3.5 w-3.5" />
            </span>
            <div className={cn("rounded-xl border p-4", rejected ? "border-rose-200 bg-rose-50/40" : "border-slate-200 bg-white")}>
              <div className="flex flex-wrap items-center gap-2">
                <p className="font-semibold text-slate-900">{TX_TYPE_LABEL[tx.type] ?? tx.type}</p>
                <ReceiptBadge status={receipt.status} />
                {receipt.event && (
                  <span className="rounded bg-sky-50 px-1.5 py-0.5 font-mono text-[11px] font-semibold text-sky-700">
                    {receipt.event}
                  </span>
                )}
                <span className="ml-auto text-xs text-slate-500">{formatDateTime(tx.timestamp_ms)}</span>
              </div>
              <p className="mt-1 text-sm text-slate-600">{summarizePayload(tx.type, tx.payload ?? {})}</p>
              <div className="mt-2 flex flex-wrap items-center gap-x-4 gap-y-1 text-xs text-slate-500">
                <span>
                  oleh <span className="font-medium text-slate-700">{tx.actor}</span> ({tx.actor_role})
                </span>
                <span>
                  block{" "}
                  <Link href={`/explorer/blocks/${loc.block_height}`} className="font-mono text-emerald-700 hover:underline">
                    #{loc.block_height}
                  </Link>
                </span>
                <span>
                  tx <Hash value={tx.hash} href={`/explorer/tx/${tx.hash}`} head={8} tail={6} />
                </span>
                {showProject && projectId && (
                  <Link href={`/projects/${projectId}`} className="text-emerald-700 hover:underline">
                    Lihat proyek
                  </Link>
                )}
                <button
                  type="button"
                  onClick={() => setOpen(expanded ? null : tx.hash)}
                  className="ml-auto inline-flex items-center gap-1 font-medium text-slate-600 hover:text-slate-900"
                >
                  Payload
                  <FontAwesomeIcon icon={faChevronDown} className={cn("h-2.5 w-2.5 transition", expanded && "rotate-180")} />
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
