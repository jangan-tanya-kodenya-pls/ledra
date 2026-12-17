"use client";

import Link from "next/link";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import {
  faBan,
  faClock,
  faCrown,
  faHourglassHalf,
  faShieldHalved,
} from "@fortawesome/free-solid-svg-icons";
import type { IconDefinition } from "@fortawesome/fontawesome-svg-core";
import type { Block, ValidatorsResponse } from "@/lib/types";
import { TX_BRICK_META, TX_TYPE_LABEL } from "@/lib/constants";
import { cn, formatNumber, formatRupiahCompact, timeAgo } from "@/lib/format";

export type CubeTone = "pending" | "pending-next" | "confirmed" | "genesis";

const CUBE_PALETTE: Record<
  CubeTone,
  {
    top: string;
    left: string;
    frontBg: string;
    border: string;
    heightText: string;
  }
> = {
  pending: {
    top: "#4E5A1E",
    left: "#3B4516",
    frontBg: "linear-gradient(180deg, #6E7E2B 0%, #8E7B21 100%)",
    border: "rgba(255,255,255,0.22)",
    heightText: "text-[#854D0E]",
  },
  "pending-next": {
    top: "#465022",
    left: "#353D19",
    frontBg: "linear-gradient(180deg, #5D6A2E 0%, #746C29 100%)",
    border: "rgba(255,255,255,0.18)",
    heightText: "text-[#64748B]",
  },
  confirmed: {
    top: "#0C4A6E",
    left: "#082F49",
    frontBg: "linear-gradient(180deg, #0284C7 0%, #0369A1 55%, #075985 100%)",
    border: "rgba(255,255,255,0.22)",
    heightText: "text-[#0369A1]",
  },
  genesis: {
    top: "#1E293B",
    left: "#0F172A",
    frontBg: "linear-gradient(180deg, #475569 0%, #334155 55%, #1E293B 100%)",
    border: "rgba(255,255,255,0.2)",
    heightText: "text-[#334155]",
  },
};

export interface BlockSummaryMetrics {
  totalRupiah: number;
  acceptedCount: number;
  rejectedCount: number;
  uniqueTypes: string[];
}

export function getBlockMetrics(block: Block): BlockSummaryMetrics {
  let totalRupiah = 0;
  let acceptedCount = 0;
  let rejectedCount = 0;
  const typeSet = new Set<string>();

  block.transactions.forEach((tx, idx) => {
    const receipt = block.receipts[idx];
    const isRejected = receipt?.status === "REJECTED";
    if (isRejected) rejectedCount += 1;
    else acceptedCount += 1;

    typeSet.add(tx.type);

    if (!isRejected && tx.payload) {
      if (tx.type === "DISBURSEMENT_REQUESTED" && typeof tx.payload.amount === "number") {
        totalRupiah += tx.payload.amount;
      } else if (tx.type === "PROJECT_CREATED" && typeof tx.payload.budget_ceiling === "number") {
        totalRupiah += tx.payload.budget_ceiling;
      }
    }
  });

  return {
    totalRupiah,
    acceptedCount,
    rejectedCount,
    uniqueTypes: Array.from(typeSet),
  };
}

export function resolveProposerLabel(proposer: string, validators?: ValidatorsResponse): {
  id: string;
  org?: string;
} {
  const id = proposer || "genesis";
  const match = validators?.validators.find((v) => v.id === id);
  return {
    id,
    org: match?.organization,
  };
}

export interface BlockCube3DProps {
  tone: CubeTone;
  size?: "sm" | "md" | "lg";
  topLabel: string;
  line1: string;
  line2?: React.ReactNode;
  heroValue: string;
  subValue: string;
  footerTime: string;
  bottomBadge: string;
  bottomIcon?: IconDefinition;
  rejectedCount?: number;
  selected?: boolean;
  muted?: boolean;
  animateIn?: boolean;
  showCaret?: boolean;
  ariaLabel: string;
  href?: string;
  onClick?: () => void;
}

export function BlockCube3D({
  tone,
  size = "md",
  topLabel,
  line1,
  line2,
  heroValue,
  subValue,
  footerTime,
  bottomBadge,
  bottomIcon = faShieldHalved,
  rejectedCount = 0,
  selected = false,
  muted = false,
  animateIn = false,
  showCaret = false,
  ariaLabel,
  href,
  onClick,
}: BlockCube3DProps) {
  const palette = CUBE_PALETTE[tone];
  const W = size === "lg" ? 180 : size === "md" ? 148 : 126;
  const H = size === "lg" ? 180 : size === "md" ? 148 : 126;
  const D = size === "lg" ? 20 : size === "md" ? 16 : 13;
  const totalW = W + D;
  const totalH = H + D;

  const cubeInner = (
    <div
      className={cn(
        "relative flex flex-col items-center select-none",
        animateIn && "block-in",
        muted && !selected && "opacity-80 hover:opacity-100",
        "transition-opacity duration-150",
      )}
      style={{ width: totalW }}
    >
      {/* Floating block height / slot label above front face */}
      <div
        className={cn(
          "mb-1.5 text-center font-mono font-bold tracking-tight tabular-nums",
          size === "lg" ? "text-base" : size === "md" ? "text-sm" : "text-xs",
          selected ? "text-[#0F172A]" : palette.heightText,
        )}
        style={{ paddingLeft: D }}
      >
        {topLabel}
      </div>

      {/* Isometric 3D Cube (Top + Left SVG polygons + crisp Front Face) */}
      <div
        className={cn(
          "relative shrink-0 transition-transform duration-150",
          "group-hover:-translate-y-0.5 motion-reduce:transform-none",
          selected && "-translate-y-0.5",
        )}
        style={{ width: totalW, height: totalH }}
      >
        <svg
          width={totalW}
          height={totalH}
          viewBox={`0 0 ${totalW} ${totalH}`}
          className="pointer-events-none absolute inset-0 block"
          shapeRendering="geometricPrecision"
          aria-hidden="true"
        >
          {/* Top oblique face */}
          <polygon points={`0,0 ${W},0 ${totalW},${D} ${D},${D}`} fill={palette.top} />
          {/* Left oblique face */}
          <polygon points={`0,0 ${D},${D} ${D},${totalH} 0,${H}`} fill={palette.left} />
          {/* Crisp ridge highlight between top & left faces */}
          <line x1="0" y1="0" x2={D} y2={D} stroke="rgba(255,255,255,0.16)" strokeWidth="1" />
        </svg>

        {/* Front Face */}
        <div
          style={{
            left: D,
            top: D,
            width: W,
            height: H,
            background: palette.frontBg,
            boxShadow: selected
              ? "0 0 0 2px #0F172A, 0 8px 18px -6px rgba(15, 23, 42, 0.35)"
              : rejectedCount > 0
                ? "inset 0 0 0 2px rgba(254, 202, 202, 0.9), 0 4px 10px -4px rgba(15, 23, 42, 0.25)"
                : `inset 1px 1px 0 ${palette.border}, 0 4px 10px -4px rgba(15, 23, 42, 0.22)`,
          }}
          className={cn(
            "absolute flex flex-col items-center justify-between overflow-hidden text-center text-white",
            size === "lg" ? "px-3.5 py-3" : "px-2.5 py-2.5",
          )}
        >
          {/* Top-right rejection indicator if any tx rejected */}
          {rejectedCount > 0 && (
            <span
              title={`${rejectedCount} transaksi ditolak aturan smart contract`}
              className="absolute top-1.5 right-1.5 inline-flex items-center gap-0.5 rounded bg-[#DC2626] px-1.5 py-0.5 font-mono text-[10px] leading-none font-bold text-white ring-1 ring-white/50 tabular-nums"
            >
              <FontAwesomeIcon icon={faBan} className="h-2.5 w-2.5" />
              {rejectedCount}
            </span>
          )}

          {/* Top subtle info */}
          <div className="w-full space-y-1">
            <p className={cn("truncate font-medium text-white/90 tabular-nums", size === "lg" ? "text-xs" : "text-[11px]")}>
              {line1}
            </p>
            {line2 && <div className="flex items-center justify-center">{line2}</div>}
          </div>

          {/* Center Hero Metric */}
          <div className="my-auto w-full py-0.5">
            <p
              className={cn(
                "truncate font-mono leading-tight font-bold tracking-tight text-white tabular-nums drop-shadow-[0_1px_1px_rgba(0,0,0,0.22)]",
                size === "lg" ? "text-xl" : size === "md" ? "text-[16px]" : "text-[14px]",
              )}
            >
              {heroValue}
            </p>
            <p className={cn("mt-1 truncate font-medium text-white/90 tabular-nums", size === "lg" ? "text-xs" : "text-[11px]")}>
              {subValue}
            </p>
          </div>

          {/* Bottom timestamp / ETA */}
          <p className={cn("w-full truncate font-medium text-white/85 tabular-nums", size === "lg" ? "text-xs" : "text-[11px]")}>
            {footerTime}
          </p>
        </div>
      </div>

      {/* Floating Proposer / Validator Badge below front face */}
      <div
        className="mt-2 flex max-w-full items-center justify-center gap-1.5"
        style={{ paddingLeft: D }}
      >
        <span
          className={cn(
            "inline-flex max-w-full items-center gap-1.5 rounded-md border px-2 py-0.5 font-semibold",
            size === "lg" ? "text-xs" : "text-[11px]",
            selected
              ? "border-[#0369A1] bg-[#EFF6FF] text-[#0369A1]"
              : tone === "pending" || tone === "pending-next"
                ? "border-[#E2E8F0] bg-white text-[#334155]"
                : "border-[#CBD5E1] bg-white text-[#0F172A]",
          )}
        >
          <FontAwesomeIcon
            icon={bottomIcon}
            className={cn(
              "h-2.5 w-2.5 shrink-0",
              tone === "pending"
                ? "text-[#B45309]"
                : tone === "pending-next"
                  ? "text-[#64748B]"
                  : "text-[#0369A1]",
            )}
          />
          <span className="truncate font-mono">{bottomBadge}</span>
        </span>
      </div>

      {/* Upward pointer caret connecting selected cube to inline inspector */}
      {showCaret && (
        <div
          className="pointer-events-none mt-2 flex h-[14px] items-end justify-center"
          style={{ paddingLeft: D }}
          aria-hidden="true"
        >
          {selected && (
            <svg width="28" height="14" viewBox="0 0 28 14" className="block translate-y-[2px]">
              <polygon points="14,1 27,14 1,14" fill="#FFFFFF" />
              <polyline points="1,14 14,1 27,14" fill="none" stroke="#0369A1" strokeWidth="2" />
            </svg>
          )}
        </div>
      )}
    </div>
  );

  if (href) {
    return (
      <Link
        href={href}
        aria-label={ariaLabel}
        className="group inline-block shrink-0 cursor-pointer rounded-lg focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[#0369A1] focus-visible:ring-offset-2"
      >
        {cubeInner}
      </Link>
    );
  }

  return (
    <button
      type="button"
      onClick={onClick}
      aria-label={ariaLabel}
      aria-pressed={selected}
      className="group inline-block shrink-0 cursor-pointer rounded-lg text-left focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[#0369A1] focus-visible:ring-offset-2"
    >
      {cubeInner}
    </button>
  );
}

/** Convenience wrapper that renders a confirmed Block as a 3D isometric cube. */
export function ConfirmedBlockCube({
  block,
  validatorCount,
  validators,
  now,
  size = "md",
  selected = false,
  animateIn = false,
  showCaret = false,
  href,
  onClick,
}: {
  block: Block;
  validatorCount: number;
  validators?: ValidatorsResponse;
  now: number;
  size?: "sm" | "md" | "lg";
  selected?: boolean;
  animateIn?: boolean;
  showCaret?: boolean;
  href?: string;
  onClick?: () => void;
}) {
  const metrics = getBlockMetrics(block);
  const totalSigs = block.signatures.length;
  const totalVals = Math.max(validatorCount, totalSigs, 1);
  const isGenesis = block.height === 0;
  const proposer = resolveProposerLabel(block.proposer, validators);

  const heroValue =
    metrics.totalRupiah > 0
      ? formatRupiahCompact(metrics.totalRupiah)
      : block.transactions.length > 0
        ? `${block.transactions.length} Catatan`
        : "Blok Kosong";

  const subValue =
    metrics.totalRupiah > 0
      ? `${block.transactions.length} transaksi`
      : block.transactions.length > 0
        ? (TX_BRICK_META[block.transactions[0].type]?.shortLabel ??
          TX_TYPE_LABEL[block.transactions[0].type] ??
          "Aktivitas Ledger")
        : "Heartbeat PoA";

  const maxChips = size === "lg" ? 8 : size === "md" ? 6 : 5;
  const mosaicBar =
    block.transactions.length > 0 ? (
      <div className="flex max-w-full flex-wrap items-center justify-center gap-1" aria-hidden="true">
        {block.transactions.slice(0, maxChips).map((tx, idx) => {
          const isRej = block.receipts[idx]?.status === "REJECTED";
          const meta = TX_BRICK_META[tx.type] ?? { color: "#E2E8F0", shortLabel: tx.type };
          return (
            <span
              key={tx.hash}
              style={isRej ? undefined : { backgroundColor: meta.color }}
              className={cn(
                "h-2 rounded-[2px] ring-1 ring-white/55",
                meta.wide ? "w-4" : "w-2",
                isRej && "bg-rejected-stripes",
              )}
            />
          );
        })}
        {block.transactions.length > maxChips && (
          <span className="font-mono text-[9px] font-bold text-white/90">
            +{block.transactions.length - maxChips}
          </span>
        )}
      </div>
    ) : (
      <span className="text-[10px] text-white/75">Tanpa transaksi</span>
    );

  return (
    <BlockCube3D
      tone={isGenesis ? "genesis" : "confirmed"}
      size={size}
      topLabel={`#${formatNumber(block.height)}`}
      line1={isGenesis ? "Blok Genesis" : `${totalSigs}/${totalVals} Validator`}
      line2={mosaicBar}
      heroValue={heroValue}
      subValue={subValue}
      footerTime={now ? timeAgo(block.timestamp_ms, now) : "-"}
      bottomBadge={proposer.id}
      bottomIcon={faShieldHalved}
      rejectedCount={metrics.rejectedCount}
      selected={selected}
      animateIn={animateIn}
      showCaret={showCaret}
      ariaLabel={`Blok #${block.height}, ${block.transactions.length} transaksi, dicatat oleh ${proposer.id}`}
      href={href}
      onClick={onClick}
    />
  );
}

/** Convenience wrapper for prospective next block cube(s) on the left of the divider. */
export function ProspectiveBlockCube({
  height,
  slotLeader,
  quorum,
  validatorCount,
  pendingCount,
  isSecondary = false,
  size = "md",
  selected = false,
  showCaret = false,
  href,
  onClick,
}: {
  height: number;
  slotLeader: string;
  quorum: number;
  validatorCount: number;
  pendingCount?: number;
  isSecondary?: boolean;
  size?: "sm" | "md" | "lg";
  selected?: boolean;
  showCaret?: boolean;
  href?: string;
  onClick?: () => void;
}) {
  return (
    <BlockCube3D
      tone={isSecondary ? "pending-next" : "pending"}
      size={size}
      topLabel={isSecondary ? `Slot #${formatNumber(height)}` : `Berikutnya #${formatNumber(height)}`}
      line1={`Kuorum ${quorum}/${Math.max(1, validatorCount)}`}
      line2={
        <span className="rounded bg-black/20 px-1.5 py-0.5 text-[10px] font-semibold text-white/95">
          {isSecondary ? "Giliran Berikutnya" : "Antrean Blok"}
        </span>
      }
      heroValue={
        isSecondary
          ? "Siaga PoA"
          : pendingCount && pendingCount > 0
            ? `${pendingCount} Menunggu`
            : "Siap Disahkan"
      }
      subValue={isSecondary ? "Rotasi Validator" : "Pantauan sesi aktif"}
      footerTime={isSecondary ? "Slot selanjutnya" : "Est. ~4 detik"}
      bottomBadge={slotLeader || "menunggu"}
      bottomIcon={isSecondary ? faClock : faCrown}
      selected={selected}
      muted={isSecondary}
      showCaret={showCaret}
      ariaLabel={`Blok prospektif #${height}, pemimpin giliran ${slotLeader}`}
      href={href}
      onClick={onClick}
    />
  );
}

export { faHourglassHalf };
