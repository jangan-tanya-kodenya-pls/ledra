"use client";

import Link from "next/link";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import { faCube, faFileSignature, faArrowRightArrowLeft, faBan } from "@fortawesome/free-solid-svg-icons";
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
        "group flex min-h-[56px] cursor-pointer items-center gap-4 px-5 py-3.5 transition-colors hover:bg-[#EFF6FF]/60 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-[#0369A1]",
        highlight && "block-in",
      )}
    >
      <span className="flex h-11 w-11 shrink-0 items-center justify-center rounded-lg border border-[#CBD5E1] bg-[#EEF1F4] text-[#334155] transition-colors group-hover:border-[#BFDBFE] group-hover:bg-[#EFF6FF] group-hover:text-[#0369A1]">
        <FontAwesomeIcon icon={faCube} className="h-4 w-4" />
      </span>
      <div className="min-w-0 flex-1">
        <div className="flex items-center gap-2">
          <span className="font-mono text-sm font-bold text-[#0F172A] tabular-nums">#{formatNumber(block.height)}</span>
          <span className="truncate font-mono text-xs text-[#475569]">{shortHash(block.hash, 8, 6)}</span>
        </div>
        <p className="mt-0.5 truncate text-xs text-[#475569]">
          Pencatat <span className="font-mono font-semibold text-[#0F172A]">{block.proposer || "genesis"}</span>
          {" · "}
          <span className="tabular-nums">{now ? timeAgo(block.timestamp_ms, now) : ""}</span>
        </p>
      </div>
      <div className="flex shrink-0 items-center gap-2.5 text-xs text-[#475569]">
        <span className="hidden items-center gap-1.5 font-semibold sm:flex tabular-nums" title="Tanda tangan validator">
          <FontAwesomeIcon icon={faFileSignature} className="h-3 w-3 text-[#0369A1]" />
          {block.signatures.length}
        </span>
        <span
          className={cn(
            "inline-flex items-center gap-1.5 rounded-md border px-2.5 py-1 font-semibold tabular-nums",
            block.transactions.length
              ? "border-[#A7F3D0] bg-[#ECFDF5] text-[#065F46]"
              : "border-[#CBD5E1] bg-[#EEF1F4] text-[#475569]",
          )}
        >
          <FontAwesomeIcon icon={faArrowRightArrowLeft} className="h-3 w-3" />
          {block.transactions.length} catatan
        </span>
        {rejected > 0 && (
          <span className="inline-flex items-center gap-1 rounded-md border border-[#FECACA] bg-[#FEF2F2] px-2 py-1 font-semibold text-[#991B1B] tabular-nums">
            <FontAwesomeIcon icon={faBan} className="h-3 w-3" />
            {rejected} ditolak
          </span>
        )}
      </div>
    </Link>
  );
}
