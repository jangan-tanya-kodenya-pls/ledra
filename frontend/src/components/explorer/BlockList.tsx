"use client";

import Link from "next/link";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import { faCube, faFileSignature, faArrowRightArrowLeft } from "@fortawesome/free-solid-svg-icons";
import type { Block } from "@/lib/types";
import { cn, formatNumber, shortHash, timeAgo } from "@/lib/format";
import { useNow } from "@/hooks/useApi";

export function BlockRow({ block, highlight }: { block: Block; highlight?: boolean }) {
  const now = useNow(5000);
  const rejected = block.receipts.filter((r) => r.status === "REJECTED").length;
  return (
    <Link
      href={`/explorer/blocks/${block.height}`}
      className={cn(
        "group flex items-center gap-4 px-5 py-3.5 transition hover:bg-emerald-50/40",
        highlight && "block-in",
      )}
    >
      <span className="flex h-11 w-11 shrink-0 flex-col items-center justify-center rounded-xl bg-slate-100 text-slate-500 transition group-hover:bg-emerald-100 group-hover:text-emerald-700">
        <FontAwesomeIcon icon={faCube} className="h-4 w-4" />
      </span>
      <div className="min-w-0 flex-1">
        <div className="flex items-center gap-2">
          <span className="font-mono text-sm font-semibold text-slate-900">#{formatNumber(block.height)}</span>
          <span className="truncate font-mono text-xs text-slate-400">{shortHash(block.hash, 8, 6)}</span>
        </div>
        <p className="mt-0.5 truncate text-xs text-slate-500">
          Proposer <span className="font-medium text-slate-700">{block.proposer || "genesis"}</span>
          {" · "}
          {now ? timeAgo(block.timestamp_ms, now) : ""}
        </p>
      </div>
      <div className="flex shrink-0 items-center gap-3 text-xs text-slate-500">
        <span className="hidden items-center gap-1.5 sm:flex" title="Tanda tangan validator">
          <FontAwesomeIcon icon={faFileSignature} className="h-3 w-3" />
          {block.signatures.length}
        </span>
        <span
          className={cn(
            "inline-flex items-center gap-1.5 rounded-full px-2 py-0.5 font-medium",
            block.transactions.length ? "bg-emerald-50 text-emerald-700" : "bg-slate-100 text-slate-500",
          )}
        >
          <FontAwesomeIcon icon={faArrowRightArrowLeft} className="h-2.5 w-2.5" />
          {block.transactions.length} tx
        </span>
        {rejected > 0 && (
          <span className="rounded-full bg-rose-50 px-2 py-0.5 font-medium text-rose-700">{rejected} ditolak</span>
        )}
      </div>
    </Link>
  );
}
