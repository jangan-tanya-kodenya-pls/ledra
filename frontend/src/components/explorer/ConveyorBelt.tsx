"use client";

import { useEffect, useRef, useState } from "react";
import Link from "next/link";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import {
  faArrowLeft,
  faArrowRight,
  faArrowRightArrowLeft,
  faArrowsUpDown,
  faArrowUpRightFromSquare,
  faBan,
  faCheckCircle,
  faChevronLeft,
  faChevronRight,
  faCircleCheck,
  faCube,
  faEyeSlash,
  faFileSignature,
  faHourglassHalf,
  faList,
  faMagnifyingGlass,
  faPause,
  faPlay,
  faServer,
  faShieldHalved,
  faTableCellsLarge,
  faUserCheck,
  faXmark,
} from "@fortawesome/free-solid-svg-icons";
import { explorerApi } from "@/lib/api";
import type { Block, NodeStatus, Receipt, Transaction, TxStatusResponse, ValidatorsResponse } from "@/lib/types";
import { ACTOR_ROLE_LABEL, TX_BRICK_META, TX_TYPE_LABEL } from "@/lib/constants";
import { cn, formatDateTime, formatNumber, formatRupiah, isHex64, shortHash, timeAgo } from "@/lib/format";
import {
  readTrackedTransactions,
  TRACKED_TX_EVENT,
  trackTransaction,
  untrackTransaction,
  type TrackedTransaction,
} from "@/lib/txTracker";
import { useNow } from "@/hooks/useApi";
import { useAuth } from "@/components/providers/AuthProvider";
import { Badge, Button, ButtonLink } from "@/components/ui/primitives";
import { Alert, Hash, JsonView, ReasonList } from "@/components/ui/feedback";
import { ReceiptBadge } from "@/components/ui/StatusBadge";
import {
  ConfirmedBlockCube,
  ProspectiveBlockCube,
  getBlockMetrics,
  resolveProposerLabel,
} from "./BlockCube3D";
import { TX_ICON, summarizePayload } from "./TxTimeline";

const timeFmt = new Intl.DateTimeFormat("id-ID", {
  hour: "2-digit",
  minute: "2-digit",
  second: "2-digit",
});

export type InspectorSelection =
  | { kind: "block"; block: Block }
  | { kind: "tx"; block: Block; tx: Transaction; receipt: Receipt; index: number }
  | null;

type InlineFocus =
  | { kind: "latest" }
  | { kind: "pending"; slot: 1 | 2 }
  | { kind: "block"; hash: string }
  | { kind: "tx"; blockHash: string; txHash: string };

function brickTooltip(tx: Transaction, receipt: Receipt): string {
  const title = TX_TYPE_LABEL[tx.type] ?? tx.type;
  const p = tx.payload ?? {};
  const amount = typeof p.amount === "number" ? ` · ${formatRupiah(p.amount)}` : "";
  const milestone = typeof p.milestone_id === "string" ? ` (${p.milestone_id})` : "";
  const status = receipt.status === "REJECTED" ? "Ditolak Aturan" : "Disetujui";
  return `${title}${milestone}${amount} · ${status}`;
}

export function ConveyorBelt({
  blocks,
  nodes,
  validators,
  paused,
  onTogglePause,
  lastUpdatedMs,
  onSelect,
  loading,
}: {
  blocks: Block[];
  nodes: NodeStatus[];
  validators?: ValidatorsResponse;
  paused: boolean;
  onTogglePause: () => void;
  lastUpdatedMs: number;
  onSelect: (sel: InspectorSelection) => void;
  loading?: boolean;
}) {
  const now = useNow(1000);
  const { role } = useAuth();
  const scrollRef = useRef<HTMLDivElement>(null);
  const [viewMode, setViewMode] = useState<"belt" | "table">("belt");
  const [focus, setFocus] = useState<InlineFocus>({ kind: "latest" });
  const [detailTab, setDetailTab] = useState<"citizen" | "crypto">("citizen");
  const [watchInput, setWatchInput] = useState("");
  const [watchError, setWatchError] = useState<string | null>(null);
  const [tracked, setTracked] = useState<TrackedTransaction[]>([]);
  const [txStates, setTxStates] = useState<Record<string, TxStatusResponse | "NOT_FOUND">>({});

  // Sync tracked session transactions.
  useEffect(() => {
    const refresh = () => setTracked(readTrackedTransactions());
    refresh();
    window.addEventListener(TRACKED_TX_EVENT, refresh);
    return () => window.removeEventListener(TRACKED_TX_EVENT, refresh);
  }, []);

  // Poll pending tracked transactions until committed.
  useEffect(() => {
    if (paused || tracked.length === 0) return;
    let cancelled = false;
    const poll = async () => {
      const pendingOrNew = tracked.filter((t) => {
        const st = txStates[t.hash];
        return !st || (st !== "NOT_FOUND" && st.status === "PENDING");
      });
      if (pendingOrNew.length === 0) return;
      const entries = await Promise.all(
        pendingOrNew.map(async (item) => {
          try {
            const res = await explorerApi.getTx(item.hash);
            return [item.hash, res] as const;
          } catch {
            return [item.hash, "NOT_FOUND"] as const;
          }
        }),
      );
      if (cancelled) return;
      setTxStates((prev) => {
        const next = { ...prev };
        for (const [k, v] of entries) next[k] = v;
        return next;
      });
    };
    void poll();
    const timer = window.setInterval(() => {
      if (document.visibilityState === "visible") void poll();
    }, 4000);
    return () => {
      cancelled = true;
      window.clearInterval(timer);
    };
  }, [tracked, paused, txStates]);

  const headHeight = blocks[0]?.height ?? 0;
  const onlineNodes = nodes.filter((n) => n.online).length;
  const validatorCount = validators?.validators.length ?? nodes.length;
  const quorum = validators?.quorum ?? Math.floor(Math.max(1, validatorCount) / 2) + 1;
  const slotLeader =
    validators?.slot_leader || nodes.find((n) => n.leader && n.online)?.node_id || "-";

  // Determine next rotating validator for optional secondary prospective slot (#head+2).
  const nextRotationLeader = (() => {
    const list = validators?.validators ?? [];
    if (list.length < 2) return null;
    const idx = list.findIndex((v) => v.id === slotLeader);
    return list[(idx >= 0 ? idx + 1 : 1) % list.length]?.id ?? null;
  })();

  const scrollBelt = (dir: -1 | 1) => {
    scrollRef.current?.scrollBy({ left: dir * 320, behavior: "smooth" });
  };

  const addWatch = (e: React.FormEvent) => {
    e.preventDefault();
    const clean = watchInput.trim().toLowerCase();
    if (!isHex64(clean)) {
      setWatchError("Masukkan hash transaksi 64 karakter hex yang valid.");
      return;
    }
    setWatchError(null);
    trackTransaction(clean, { label: "Pantauan Manual" });
    setWatchInput("");
    setFocus({ kind: "pending", slot: 1 });
  };

  const pendingTracked = tracked.filter((t) => {
    const st = txStates[t.hash];
    return !st || st === "NOT_FOUND" || st.status === "PENDING";
  });

  const recentlyCommittedTracked = tracked.filter((t) => {
    const st = txStates[t.hash];
    return st && st !== "NOT_FOUND" && st.status === "COMMITTED";
  });

  // Resolve active confirmed block / tx for the connected inline panel.
  const activeConfirmedBlock: Block | null = (() => {
    if (blocks.length === 0) return null;
    if (focus.kind === "latest") return blocks[0];
    if (focus.kind === "block") return blocks.find((b) => b.hash === focus.hash) ?? blocks[0];
    if (focus.kind === "tx") return blocks.find((b) => b.hash === focus.blockHash) ?? blocks[0];
    return null;
  })();

  const activeTxSelection = (() => {
    if (focus.kind !== "tx" || !activeConfirmedBlock) return null;
    const idx = activeConfirmedBlock.transactions.findIndex((t) => t.hash === focus.txHash);
    if (idx < 0) return null;
    const tx = activeConfirmedBlock.transactions[idx];
    const receipt = activeConfirmedBlock.receipts[idx] ?? {
      tx_hash: tx.hash,
      status: "ACCEPTED" as const,
      codes: [],
    };
    return { block: activeConfirmedBlock, tx, receipt, index: idx };
  })();

  const isPendingSelected = focus.kind === "pending";
  const selectedPendingSlot = focus.kind === "pending" ? focus.slot : null;

  return (
    <section
      aria-label="Visualisasi Live Blok 3D dan Transaksi"
      className="overflow-hidden rounded-xl border border-[#CBD5E1] bg-white"
    >
      {/* Top control bar */}
      <div className="flex flex-wrap items-center justify-between gap-3 border-b border-[#CBD5E1] px-5 py-4">
        <div>
          <div className="flex flex-wrap items-center gap-2.5">
            <h2 className="font-heading text-lg font-bold text-[#0F172A]">
              Alur Pengesahan Blok &amp; Transaksi
            </h2>
            <Badge tone={paused ? "amber" : "emerald"} icon={paused ? faPause : faCheckCircle}>
              {paused ? "Pembaruan Dijeda" : "Live (tiap 4 detik)"}
            </Badge>
          </div>
          <p className="mt-0.5 text-sm text-[#475569] tabular-nums">
            {lastUpdatedMs > 0
              ? `Terakhir diperbarui: ${timeFmt.format(new Date(lastUpdatedMs))}`
              : "Menunggu pembaruan data jaringan…"}
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <div className="inline-flex rounded-lg border border-[#CBD5E1] bg-[#EEF1F4] p-1">
            <button
              type="button"
              onClick={() => setViewMode("belt")}
              className={cn(
                "inline-flex min-h-[36px] cursor-pointer items-center gap-1.5 rounded-md px-3 text-xs font-semibold transition-colors",
                viewMode === "belt"
                  ? "bg-white text-[#0F172A]"
                  : "text-[#475569] hover:text-[#0F172A]",
              )}
            >
              <FontAwesomeIcon icon={faTableCellsLarge} className="h-3.5 w-3.5" />
              Visual Blok 3D
            </button>
            <button
              type="button"
              onClick={() => setViewMode("table")}
              className={cn(
                "inline-flex min-h-[36px] cursor-pointer items-center gap-1.5 rounded-md px-3 text-xs font-semibold transition-colors",
                viewMode === "table"
                  ? "bg-white text-[#0F172A]"
                  : "text-[#475569] hover:text-[#0F172A]",
              )}
            >
              <FontAwesomeIcon icon={faList} className="h-3.5 w-3.5" />
              Tabel Aksesibel
            </button>
          </div>

          <Button
            variant={paused ? "primary" : "secondary"}
            size="sm"
            icon={paused ? faPlay : faPause}
            onClick={onTogglePause}
          >
            {paused ? "Lanjutkan Live" : "Jeda Pembaruan"}
          </Button>
        </div>
      </div>

      {viewMode === "belt" ? (
        <div>
          {/* UPPER STAGE: 3D Isometric Mempool-Style Block Strip */}
          <div className="bg-[#EEF2F6] pt-4">
            {/* Helper hint & scroll buttons */}
            <div className="mb-3 flex flex-wrap items-center justify-between gap-2 px-5 text-xs text-[#475569]">
              <span>
                Klik kubus blok 3D di bawah untuk melihat rincian blok, daftar transaksi, atau memantau antrean pengesahan.
              </span>
              <div className="flex items-center gap-1.5">
                <button
                  type="button"
                  onClick={() => scrollBelt(-1)}
                  aria-label="Geser rantai blok ke kiri"
                  className="inline-flex min-h-[44px] min-w-[44px] cursor-pointer items-center justify-center rounded-lg border border-[#CBD5E1] bg-white text-[#0F172A] transition-colors hover:bg-[#EEF1F4] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[#0369A1]"
                >
                  <FontAwesomeIcon icon={faChevronLeft} className="h-3.5 w-3.5" />
                </button>
                <button
                  type="button"
                  onClick={() => scrollBelt(1)}
                  aria-label="Geser rantai blok ke kanan"
                  className="inline-flex min-h-[44px] min-w-[44px] cursor-pointer items-center justify-center rounded-lg border border-[#CBD5E1] bg-white text-[#0F172A] transition-colors hover:bg-[#EEF1F4] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[#0369A1]"
                >
                  <FontAwesomeIcon icon={faChevronRight} className="h-3.5 w-3.5" />
                </button>
              </div>
            </div>

            {/* Horizontal 3D Cubes Conveyor Track */}
            <div
              ref={scrollRef}
              className="scrollbar-thin flex items-end gap-5 overflow-x-auto px-5 pt-2 pb-0"
            >
              {/* LEFT SIDE: Prospective / Unconfirmed PoA Slots */}
              <div className="flex shrink-0 items-end gap-4">
                {nextRotationLeader && (
                  <ProspectiveBlockCube
                    height={headHeight + 2}
                    slotLeader={nextRotationLeader}
                    quorum={quorum}
                    validatorCount={validatorCount}
                    isSecondary
                    selected={selectedPendingSlot === 2}
                    showCaret
                    onClick={() => {
                      setFocus({ kind: "pending", slot: 2 });
                      setDetailTab("citizen");
                    }}
                  />
                )}
                <ProspectiveBlockCube
                  height={headHeight + 1}
                  slotLeader={slotLeader}
                  quorum={quorum}
                  validatorCount={validatorCount}
                  pendingCount={pendingTracked.length}
                  selected={selectedPendingSlot === 1}
                  showCaret
                  onClick={() => {
                    setFocus({ kind: "pending", slot: 1 });
                    setDetailTab("citizen");
                  }}
                />
              </div>

              {/* CENTER VERTICAL DASHED DIVIDER (echoing mempool.space top/bottom arrows) */}
              <div
                className="flex shrink-0 flex-col items-center justify-between self-stretch px-2 pt-1 pb-5"
                title="Batas antrean pengesahan (kiri) menuju rantai blok permanen (kanan)"
              >
                <span className="flex h-6 w-6 items-center justify-center rounded-full border border-[#CBD5E1] bg-white text-[#0369A1]">
                  <FontAwesomeIcon icon={faArrowsUpDown} className="h-2.5 w-2.5" />
                </span>
                <div className="my-1.5 flex-1 border-l-2 border-dashed border-[#0369A1]/65" />
                <span className="flex h-6 w-6 items-center justify-center rounded-full border border-[#CBD5E1] bg-white text-[#0369A1]">
                  <FontAwesomeIcon icon={faArrowRightArrowLeft} className="h-2.5 w-2.5" />
                </span>
              </div>

              {/* RIGHT SIDE: Confirmed Permanent 3D Block Cubes (#head -> #0) */}
              {loading && blocks.length === 0 ? (
                <div className="flex items-end gap-5 pb-5">
                  {[0, 1, 2, 3].map((i) => (
                    <div
                      key={i}
                      className="h-[196px] w-[164px] shrink-0 rounded-lg border border-[#CBD5E1] bg-white/70"
                    />
                  ))}
                </div>
              ) : (
                <div className="flex shrink-0 items-end gap-5">
                  {blocks.map((block, idx) => {
                    const isSelected = !isPendingSelected && activeConfirmedBlock?.hash === block.hash;
                    return (
                      <ConfirmedBlockCube
                        key={block.hash}
                        block={block}
                        validatorCount={validatorCount}
                        validators={validators}
                        now={now}
                        selected={isSelected}
                        animateIn={idx === 0}
                        showCaret
                        onClick={() => {
                          setFocus(idx === 0 ? { kind: "latest" } : { kind: "block", hash: block.hash });
                          setDetailTab("citizen");
                        }}
                      />
                    );
                  })}
                </div>
              )}
            </div>
          </div>

          {/* CRISP HORIZONTAL DIVIDER + CONNECTED INLINE DETAIL PANEL (bottom half of mempool.space layout) */}
          <div className="border-t-2 border-[#0369A1] bg-white p-5">
            {isPendingSelected ? (
              /* === INLINE PANEL A: PROSPECTIVE / UNCONFIRMED QUEUE === */
              <div className="space-y-5">
                {/* Header Row */}
                <div className="flex flex-wrap items-start justify-between gap-3">
                  <div>
                    <div className="flex flex-wrap items-center gap-2.5">
                      <h3 className="font-heading text-xl font-bold text-[#0F172A] sm:text-2xl">
                        Antrean Blok #{formatNumber(headHeight + (selectedPendingSlot ?? 1))}
                      </h3>
                      <span className="font-mono text-xs font-medium text-[#475569]">
                        {selectedPendingSlot === 2
                          ? "Slot rotasi validator berikutnya"
                          : "Menunggu pengesahan validator aktif"}
                      </span>
                    </div>
                  </div>
                  <span className="inline-flex items-center gap-1.5 rounded-md border border-[#FDE68A] bg-[#FFFBEB] px-3 py-1.5 text-xs font-bold text-[#92400E]">
                    <FontAwesomeIcon icon={faHourglassHalf} className="h-3.5 w-3.5" />
                    Belum Terkonfirmasi
                  </span>
                </div>

                {/* 2-Column Metadata Grid (matching mempool.space detail cards) */}
                <div className="grid gap-4 lg:grid-cols-2">
                  <div className="divide-y divide-[#CBD5E1] rounded-xl border border-[#CBD5E1] bg-[#F7F6F2]">
                    <div className="flex items-center justify-between gap-4 px-4 py-3 text-sm">
                      <span className="font-medium text-[#475569]">Pemimpin Giliran (Slot Leader)</span>
                      <span className="font-mono font-bold text-[#0F172A]">
                        {selectedPendingSlot === 2 && nextRotationLeader ? nextRotationLeader : slotLeader}
                      </span>
                    </div>
                    <div className="flex items-center justify-between gap-4 px-4 py-3 text-sm">
                      <span className="font-medium text-[#475569]">Estimasi Pengesahan</span>
                      <span className="font-semibold text-[#0F172A] tabular-nums">
                        {selectedPendingSlot === 2 ? "Slot berikutnya (~8 detik)" : "Dalam ~4 detik"}
                      </span>
                    </div>
                    <div className="flex flex-wrap items-center justify-between gap-3 px-4 py-3 text-sm">
                      <span className="font-medium text-[#475569]">Mekanisme Konsensus</span>
                      <div className="flex flex-wrap gap-1.5">
                        <span className="rounded bg-[#0369A1] px-2 py-0.5 text-xs font-semibold text-white">
                          PoA Rotating-Proposer
                        </span>
                        <span className="rounded bg-[#065F46] px-2 py-0.5 text-xs font-semibold text-white tabular-nums">
                          Kuorum {quorum}/{Math.max(1, validatorCount)}
                        </span>
                      </div>
                    </div>
                  </div>

                  <div className="divide-y divide-[#CBD5E1] rounded-xl border border-[#CBD5E1] bg-[#F7F6F2]">
                    <div className="flex items-center justify-between gap-4 px-4 py-3 text-sm">
                      <span className="font-medium text-[#475569]">Status Node Jaringan</span>
                      <span className="inline-flex items-center gap-1.5 font-semibold text-[#065F46] tabular-nums">
                        <FontAwesomeIcon icon={faServer} className="h-3.5 w-3.5" />
                        {onlineNodes}/{nodes.length || validatorCount} Node Aktif
                      </span>
                    </div>
                    <div className="flex items-center justify-between gap-4 px-4 py-3 text-sm">
                      <span className="font-medium text-[#475569]">Transaksi Sesi Dipantau</span>
                      <span className="font-mono font-bold text-[#0F172A] tabular-nums">
                        {pendingTracked.length} menunggu · {recentlyCommittedTracked.length} masuk blok
                      </span>
                    </div>
                    <div className="px-4 py-3 text-xs leading-relaxed text-[#475569]">
                      Daftar transaksi menunggu menampilkan transaksi yang baru Anda kirim di sesi ini atau yang hash-nya Anda pantau di bawah.
                    </div>
                  </div>
                </div>

                {/* Bottom Watch & Pending Queue Bar */}
                <div className="rounded-xl border border-[#CBD5E1] bg-[#F7F6F2] p-4">
                  <div className="grid items-start gap-4 lg:grid-cols-[1.15fr_1fr]">
                    <form onSubmit={addWatch}>
                      <label htmlFor="watch-tx-input" className="block text-sm font-semibold text-[#0F172A]">
                        Pantau Status Transaksi Secara Live (64 hex)
                      </label>
                      <p className="mt-0.5 text-xs text-[#475569]">
                        Tempel <code className="font-mono">tx_hash</code> untuk melacak perpindahannya dari antrean ke blok permanen.
                      </p>
                      <div className="mt-2.5 flex gap-2">
                        <input
                          id="watch-tx-input"
                          value={watchInput}
                          onChange={(e) => setWatchInput(e.target.value)}
                          placeholder="Tempel 64 karakter hex tx_hash…"
                          className="min-h-[44px] min-w-0 flex-1 rounded-lg border border-[#CBD5E1] bg-white px-3 font-mono text-xs text-[#0F172A] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[#0369A1]"
                        />
                        <Button type="submit" size="sm" icon={faMagnifyingGlass}>
                          Pantau
                        </Button>
                      </div>
                      {watchError && <p className="mt-1.5 text-xs font-semibold text-[#991B1B]">{watchError}</p>}
                    </form>

                    <div className="space-y-2">
                      <p className="text-xs font-semibold tracking-wide text-[#475569] uppercase">
                        Antrean &amp; Pantauan Sesi Ini
                      </p>
                      {pendingTracked.length === 0 && recentlyCommittedTracked.length === 0 ? (
                        <div className="rounded-lg border border-dashed border-[#CBD5E1] bg-white px-3.5 py-3 text-xs text-[#475569]">
                          Belum ada transaksi sesi ini yang sedang menunggu blok.
                        </div>
                      ) : (
                        <div className="space-y-2">
                          {pendingTracked.map((item) => {
                            const st = txStates[item.hash];
                            const txObj = st && st !== "NOT_FOUND" ? st.tx : undefined;
                            const typeName = txObj
                              ? (TX_TYPE_LABEL[txObj.type] ?? txObj.type)
                              : (item.label ?? "Transaksi Dipantau");
                            return (
                              <div
                                key={item.hash}
                                className="pending-pulse flex items-center justify-between gap-2 rounded-lg border border-[#FDE68A] bg-[#FFFBEB] px-3 py-2 text-xs"
                              >
                                <div className="min-w-0">
                                  <p className="truncate font-semibold text-[#92400E]">{typeName}</p>
                                  <p className="font-mono text-[11px] text-[#475569]">
                                    {shortHash(item.hash, 10, 8)} ·{" "}
                                    {st === "NOT_FOUND" ? "Belum ditemukan" : "Menunggu blok"}
                                  </p>
                                </div>
                                <button
                                  type="button"
                                  onClick={() => untrackTransaction(item.hash)}
                                  aria-label="Hapus dari pantauan"
                                  className="inline-flex h-8 w-8 shrink-0 cursor-pointer items-center justify-center rounded text-[#92400E] hover:bg-white"
                                >
                                  <FontAwesomeIcon icon={faXmark} className="h-3 w-3" />
                                </button>
                              </div>
                            );
                          })}
                          {recentlyCommittedTracked.slice(0, 3).map((item) => {
                            const st = txStates[item.hash];
                            if (!st || st === "NOT_FOUND") return null;
                            const blockMatch = blocks.find((b) => b.height === st.block_height);
                            return (
                              <button
                                key={item.hash}
                                type="button"
                                onClick={() => {
                                  if (blockMatch) {
                                    setFocus({ kind: "tx", blockHash: blockMatch.hash, txHash: item.hash });
                                  }
                                }}
                                className="flex w-full cursor-pointer items-center justify-between gap-2 rounded-lg border border-[#A7F3D0] bg-[#ECFDF5] px-3 py-2 text-left text-xs text-[#065F46] hover:bg-[#D1FAE5]"
                              >
                                <div className="min-w-0">
                                  <p className="truncate font-semibold">
                                    Terkonfirmasi di Blok #{st.block_height}
                                  </p>
                                  <p className="font-mono text-[11px]">{shortHash(item.hash, 10, 8)}</p>
                                </div>
                                <FontAwesomeIcon icon={faArrowRight} className="h-3 w-3 shrink-0" />
                              </button>
                            );
                          })}
                        </div>
                      )}
                    </div>
                  </div>
                </div>
              </div>
            ) : activeTxSelection ? (
              /* === INLINE PANEL B: TRANSACTION INSPECTOR === */
              (() => {
                const { block, tx, receipt, index } = activeTxSelection;
                const payload = tx.payload ?? {};
                const projectId = typeof payload.project_id === "string" ? payload.project_id : undefined;
                const amount =
                  typeof payload.amount === "number"
                    ? payload.amount
                    : typeof payload.budget_ceiling === "number"
                      ? payload.budget_ceiling
                      : undefined;
                const docFile = typeof payload.file_name === "string" ? payload.file_name : undefined;

                return (
                  <div className="space-y-5">
                    {/* Back to block + Header row */}
                    <div>
                      <button
                        type="button"
                        onClick={() => setFocus({ kind: "block", hash: block.hash })}
                        className="mb-2 inline-flex min-h-[36px] cursor-pointer items-center gap-1.5 text-xs font-semibold text-[#0369A1] hover:underline"
                      >
                        <FontAwesomeIcon icon={faArrowLeft} className="h-3 w-3" />
                        Kembali ke Ringkasan Blok #{formatNumber(block.height)}
                      </button>

                      <div className="flex flex-wrap items-center justify-between gap-3">
                        <div className="flex min-w-0 flex-wrap items-baseline gap-x-3 gap-y-1">
                          <h3 className="font-heading text-xl font-bold text-[#0F172A] sm:text-2xl">
                            Transaksi
                          </h3>
                          <Hash value={tx.hash} head={16} tail={12} className="text-sm" />
                        </div>

                        <div className="flex flex-wrap items-center gap-2">
                          <ReceiptBadge status={receipt.status} />
                          <Button
                            size="sm"
                            variant="secondary"
                            iconRight={faArrowUpRightFromSquare}
                            onClick={() => onSelect({ kind: "tx", block, tx, receipt, index })}
                          >
                            Buka Drawer Penuh
                          </Button>
                        </div>
                      </div>
                    </div>

                    {/* Dual-layer tabs */}
                    <div className="flex border-b border-[#CBD5E1]">
                      {[
                        { key: "citizen" as const, label: "Penjelasan untuk Warga" },
                        { key: "crypto" as const, label: "Bukti Kriptografi & JSON" },
                      ].map((t) => (
                        <button
                          key={t.key}
                          type="button"
                          onClick={() => setDetailTab(t.key)}
                          className={cn(
                            "-mb-px min-h-[44px] cursor-pointer border-b-2 px-4 py-2 text-sm font-semibold transition-colors",
                            detailTab === t.key
                              ? "border-[#0369A1] text-[#0369A1]"
                              : "border-transparent text-[#475569] hover:text-[#0F172A]",
                          )}
                        >
                          {t.label}
                        </button>
                      ))}
                    </div>

                    {detailTab === "citizen" ? (
                      <div className="space-y-4">
                        {receipt.status === "REJECTED" && (
                          <Alert tone="danger" icon={faBan} title="Ditolak Aturan Sistem (Smart Contract)">
                            <p className="mb-3">
                              Transaksi ini tidak diizinkan mengubah status atau saldo, tetapi tetap dicatat permanen sebagai jejak audit.
                            </p>
                            <ReasonList codes={receipt.codes} />
                          </Alert>
                        )}

                        <div className="grid gap-4 lg:grid-cols-2">
                          <div className="divide-y divide-[#CBD5E1] rounded-xl border border-[#CBD5E1] bg-[#F7F6F2]">
                            <div className="flex items-center justify-between gap-4 px-4 py-3 text-sm">
                              <span className="font-medium text-[#475569]">Waktu Pencatatan</span>
                              <span className="font-semibold text-[#0F172A] tabular-nums">
                                {formatDateTime(tx.timestamp_ms)}
                              </span>
                            </div>
                            <div className="flex items-center justify-between gap-4 px-4 py-3 text-sm">
                              <span className="font-medium text-[#475569]">Pihak Pencatat</span>
                              <span className="inline-flex items-center gap-1.5 font-semibold text-[#0F172A]">
                                <FontAwesomeIcon icon={faUserCheck} className="h-3.5 w-3.5 text-[#0369A1]" />
                                {tx.actor} · {ACTOR_ROLE_LABEL[tx.actor_role] ?? tx.actor_role}
                              </span>
                            </div>
                            <div className="flex flex-wrap items-center justify-between gap-3 px-4 py-3 text-sm">
                              <span className="font-medium text-[#475569]">Kategori &amp; Sifat</span>
                              <div className="flex flex-wrap gap-1.5">
                                <span
                                  style={{ backgroundColor: TX_BRICK_META[tx.type]?.color ?? "#334155" }}
                                  className="rounded px-2 py-0.5 text-xs font-semibold text-white"
                                >
                                  {TX_BRICK_META[tx.type]?.shortLabel ?? tx.type}
                                </span>
                                {receipt.event && (
                                  <span className="rounded bg-[#065F46] px-2 py-0.5 font-mono text-xs font-semibold text-white">
                                    {receipt.event}
                                  </span>
                                )}
                              </div>
                            </div>
                          </div>

                          <div className="divide-y divide-[#CBD5E1] rounded-xl border border-[#CBD5E1] bg-[#F7F6F2]">
                            <div className="flex items-center justify-between gap-4 px-4 py-3 text-sm">
                              <span className="font-medium text-[#475569]">
                                {amount !== undefined ? "Nominal Dana" : "Tindakan"}
                              </span>
                              <span className="font-mono font-bold text-[#0F172A] tabular-nums">
                                {amount !== undefined
                                  ? formatRupiah(amount)
                                  : (TX_TYPE_LABEL[tx.type] ?? tx.type)}
                              </span>
                            </div>
                            <div className="flex items-center justify-between gap-4 px-4 py-3 text-sm">
                              <span className="font-medium text-[#475569]">Disahkan pada Blok</span>
                              <Link
                                href={`/explorer/blocks/${block.height}`}
                                className="font-mono font-bold text-[#0369A1] hover:underline tabular-nums"
                              >
                                #{formatNumber(block.height)} (Urutan #{index + 1})
                              </Link>
                            </div>
                            <div className="flex items-center justify-between gap-4 px-4 py-3 text-sm">
                              <span className="font-medium text-[#475569]">
                                {docFile ? "Berkas Lampiran" : "Ringkasan"}
                              </span>
                              <span className="truncate font-medium text-[#0F172A]">
                                {docFile || summarizePayload(tx.type, payload) || "-"}
                              </span>
                            </div>
                          </div>
                        </div>

                        <div className="flex flex-wrap gap-2">
                          <ButtonLink href={`/explorer/tx/${tx.hash}`} size="sm" iconRight={faArrowUpRightFromSquare}>
                            Halaman Detail Transaksi
                          </ButtonLink>
                          {projectId && (
                            <ButtonLink href={`/projects/${projectId}`} size="sm" variant="secondary">
                              Buka Proyek Terkait
                            </ButtonLink>
                          )}
                          {receipt.event === "PAYMENT_AUTHORIZED" && (
                            <ButtonLink href={`/payments/${tx.hash}`} size="sm" variant="secondary">
                              Pantau Transfer Bank
                            </ButtonLink>
                          )}
                        </div>
                      </div>
                    ) : (
                      <div className="space-y-4">
                        {!role && (
                          <Alert tone="info" icon={faEyeSlash} title="Perlindungan Privasi Publik">
                            Nomor rekening di dalam payload JSON otomatis dimasking karena Anda belum masuk sebagai Admin atau Auditor.
                          </Alert>
                        )}
                        <div className="grid gap-3 rounded-xl border border-[#CBD5E1] bg-[#F7F6F2] p-4 sm:grid-cols-2">
                          <div>
                            <p className="text-xs font-semibold text-[#475569]">Signer</p>
                            <p className="mt-0.5 font-mono text-xs text-[#0F172A]">{tx.signer}</p>
                          </div>
                          <div>
                            <p className="text-xs font-semibold text-[#475569]">Nonce</p>
                            <p className="mt-0.5 font-mono text-xs text-[#0F172A]">{tx.nonce}</p>
                          </div>
                          <div className="sm:col-span-2">
                            <p className="text-xs font-semibold text-[#475569]">Signature (Ed25519)</p>
                            <Hash value={tx.signature} full className="mt-0.5" />
                          </div>
                        </div>
                        <JsonView value={{ tx, receipt }} />
                      </div>
                    )}
                  </div>
                );
              })()
            ) : activeConfirmedBlock ? (
              /* === INLINE PANEL C: CONFIRMED BLOCK INSPECTOR === */
              (() => {
                const block = activeConfirmedBlock;
                const metrics = getBlockMetrics(block);
                const proposer = resolveProposerLabel(block.proposer, validators);
                const totalSigs = block.signatures.length;
                const totalVals = Math.max(validatorCount, totalSigs, 1);

                return (
                  <div className="space-y-5">
                    {/* Header Row (matching screenshot's title + hash + status badge) */}
                    <div className="flex flex-wrap items-center justify-between gap-3">
                      <div className="flex min-w-0 flex-wrap items-baseline gap-x-3 gap-y-1">
                        <h3 className="font-heading text-xl font-bold text-[#0F172A] tabular-nums sm:text-2xl">
                          Blok #{formatNumber(block.height)}
                        </h3>
                        <Hash value={block.hash} head={16} tail={12} className="text-sm" />
                      </div>

                      <div className="flex flex-wrap items-center gap-2">
                        <span className="inline-flex items-center gap-1.5 rounded-md border border-[#A7F3D0] bg-[#ECFDF5] px-3 py-1.5 text-xs font-bold text-[#065F46] tabular-nums">
                          <FontAwesomeIcon icon={faCircleCheck} className="h-3.5 w-3.5" />
                          {block.height === 0 ? "Blok Genesis" : `Terkonfirmasi · ${totalSigs}/${totalVals} Validator`}
                        </span>
                        {metrics.rejectedCount > 0 && (
                          <span className="inline-flex items-center gap-1.5 rounded-md border border-[#FECACA] bg-[#FEF2F2] px-3 py-1.5 text-xs font-bold text-[#991B1B] tabular-nums">
                            <FontAwesomeIcon icon={faBan} className="h-3.5 w-3.5" />
                            {metrics.rejectedCount} Ditolak
                          </span>
                        )}
                      </div>
                    </div>

                    {/* Dual-layer tabs */}
                    <div className="flex flex-wrap items-center justify-between gap-2 border-b border-[#CBD5E1]">
                      <div className="flex">
                        {[
                          { key: "citizen" as const, label: "Penjelasan untuk Warga" },
                          { key: "crypto" as const, label: "Bukti Kriptografi & JSON" },
                        ].map((t) => (
                          <button
                            key={t.key}
                            type="button"
                            onClick={() => setDetailTab(t.key)}
                            className={cn(
                              "-mb-px min-h-[44px] cursor-pointer border-b-2 px-4 py-2 text-sm font-semibold transition-colors",
                              detailTab === t.key
                                ? "border-[#0369A1] text-[#0369A1]"
                                : "border-transparent text-[#475569] hover:text-[#0F172A]",
                            )}
                          >
                            {t.label}
                          </button>
                        ))}
                      </div>
                      <div className="flex items-center gap-2 pb-2">
                        <Button
                          size="sm"
                          variant="ghost"
                          onClick={() => onSelect({ kind: "block", block })}
                        >
                          Buka Drawer
                        </Button>
                        <ButtonLink
                          href={`/explorer/blocks/${block.height}`}
                          size="sm"
                          variant="secondary"
                          iconRight={faArrowUpRightFromSquare}
                        >
                          Halaman Blok
                        </ButtonLink>
                      </div>
                    </div>

                    {detailTab === "citizen" ? (
                      <div className="space-y-5">
                        {/* 2-Column Metadata Cards (mirroring screenshot's First seen/ETA/Features + Fee/Fee rate) */}
                        <div className="grid gap-4 lg:grid-cols-2">
                          <div className="divide-y divide-[#CBD5E1] rounded-xl border border-[#CBD5E1] bg-[#F7F6F2]">
                            <div className="flex items-center justify-between gap-4 px-4 py-3 text-sm">
                              <span className="font-medium text-[#475569]">Waktu Pengesahan</span>
                              <span className="text-right font-semibold text-[#0F172A] tabular-nums">
                                {now ? timeAgo(block.timestamp_ms, now) : "-"} ·{" "}
                                <span className="font-normal text-[#475569]">{formatDateTime(block.timestamp_ms)}</span>
                              </span>
                            </div>
                            <div className="flex items-center justify-between gap-4 px-4 py-3 text-sm">
                              <span className="font-medium text-[#475569]">Pencatat (Proposer)</span>
                              <span className="inline-flex items-center gap-1.5 font-mono font-bold text-[#0F172A]">
                                <FontAwesomeIcon icon={faShieldHalved} className="h-3.5 w-3.5 text-[#0369A1]" />
                                {proposer.id}
                                {proposer.org && (
                                  <span className="font-sans text-xs font-medium text-[#475569]">({proposer.org})</span>
                                )}
                              </span>
                            </div>
                            <div className="flex flex-wrap items-center justify-between gap-3 px-4 py-3 text-sm">
                              <span className="font-medium text-[#475569]">Jenis Catatan</span>
                              <div className="flex flex-wrap justify-end gap-1.5">
                                {metrics.uniqueTypes.length === 0 ? (
                                  <span className="rounded bg-[#E2E8F0] px-2 py-0.5 text-xs font-semibold text-[#334155]">
                                    Blok Heartbeat
                                  </span>
                                ) : (
                                  metrics.uniqueTypes.map((type) => {
                                    const meta = TX_BRICK_META[type] ?? { color: "#334155", shortLabel: type };
                                    return (
                                      <span
                                        key={type}
                                        style={{ backgroundColor: meta.color }}
                                        className="rounded px-2 py-0.5 text-xs font-semibold text-white"
                                      >
                                        {meta.shortLabel}
                                      </span>
                                    );
                                  })
                                )}
                                {metrics.rejectedCount > 0 && (
                                  <span className="bg-rejected-stripes rounded px-2 py-0.5 text-xs font-semibold text-white">
                                    Ditolak ({metrics.rejectedCount})
                                  </span>
                                )}
                              </div>
                            </div>
                          </div>

                          <div className="divide-y divide-[#CBD5E1] rounded-xl border border-[#CBD5E1] bg-[#F7F6F2]">
                            <div className="flex items-center justify-between gap-4 px-4 py-3 text-sm">
                              <span className="font-medium text-[#475569]">Total Nilai Anggaran Tercatat</span>
                              <span className="font-mono font-bold text-[#065F46] tabular-nums">
                                {metrics.totalRupiah > 0 ? formatRupiah(metrics.totalRupiah) : "Non-finansial"}
                              </span>
                            </div>
                            <div className="flex items-center justify-between gap-4 px-4 py-3 text-sm">
                              <span className="font-medium text-[#475569]">Persetujuan Validator</span>
                              <span className="inline-flex items-center gap-1.5 font-semibold text-[#0F172A] tabular-nums">
                                <FontAwesomeIcon icon={faFileSignature} className="h-3.5 w-3.5 text-[#0369A1]" />
                                {block.height === 0 ? "Genesis (Otomatis)" : `${totalSigs} dari ${totalVals} Tanda Tangan`}
                              </span>
                            </div>
                            <div className="flex items-center justify-between gap-4 px-4 py-3 text-sm">
                              <span className="font-medium text-[#475569]">Ringkasan Transaksi</span>
                              <span className="font-semibold text-[#0F172A] tabular-nums">
                                {block.transactions.length} catatan ({metrics.acceptedCount} disetujui, {metrics.rejectedCount} ditolak)
                              </span>
                            </div>
                          </div>
                        </div>

                        {/* Interactive Semantic Transaction Mosaic inside Selected Block */}
                        <div>
                          <div className="mb-2.5 flex flex-wrap items-center justify-between gap-2">
                            <h4 className="font-heading text-sm font-bold text-[#0F172A]">
                              Mosaic Transaksi di Blok #{formatNumber(block.height)} ({block.transactions.length})
                            </h4>
                            <span className="text-xs text-[#475569]">
                              Klik kotak transaksi untuk memeriksa rincian &amp; bukti kriptografinya.
                            </span>
                          </div>

                          {block.transactions.length === 0 ? (
                            <div className="rounded-xl border border-dashed border-[#CBD5E1] bg-[#F7F6F2] px-4 py-6 text-center text-sm text-[#475569]">
                              Blok ini tidak memuat transaksi baru (blok heartbeat untuk menjaga kesinambungan waktu jaringan PoA).
                            </div>
                          ) : (
                            <div className="grid gap-2 sm:grid-cols-2 lg:grid-cols-3">
                              {block.transactions.map((tx, txIdx) => {
                                const receipt = block.receipts[txIdx] ?? {
                                  tx_hash: tx.hash,
                                  status: "ACCEPTED" as const,
                                  codes: [],
                                };
                                const isRejected = receipt.status === "REJECTED";
                                const meta = TX_BRICK_META[tx.type] ?? {
                                  color: "#334155",
                                  shortLabel: tx.type,
                                };
                                return (
                                  <button
                                    key={tx.hash}
                                    type="button"
                                    title={brickTooltip(tx, receipt)}
                                    onClick={() => {
                                      setFocus({ kind: "tx", blockHash: block.hash, txHash: tx.hash });
                                      setDetailTab("citizen");
                                    }}
                                    className={cn(
                                      "group flex min-h-[56px] cursor-pointer items-center gap-3 rounded-xl border p-3 text-left transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[#0369A1]",
                                      isRejected
                                        ? "border-[#FECACA] bg-[#FEF2F2] hover:border-[#DC2626]"
                                        : "border-[#CBD5E1] bg-white hover:border-[#0369A1] hover:bg-[#EFF6FF]/40",
                                    )}
                                  >
                                    <span
                                      style={isRejected ? undefined : { backgroundColor: meta.color }}
                                      className={cn(
                                        "flex h-10 w-10 shrink-0 items-center justify-center rounded-lg text-white",
                                        isRejected && "bg-rejected-stripes ring-1 ring-[#991B1B]",
                                      )}
                                    >
                                      <FontAwesomeIcon
                                        icon={isRejected ? faBan : (TX_ICON[tx.type] ?? faCube)}
                                        className="h-4 w-4"
                                      />
                                    </span>
                                    <div className="min-w-0 flex-1">
                                      <div className="flex items-center justify-between gap-2">
                                        <span className="truncate text-xs font-bold text-[#0F172A]">
                                          {meta.shortLabel}
                                        </span>
                                        <span
                                          className={cn(
                                            "shrink-0 rounded px-1.5 py-0.5 text-[10px] font-bold",
                                            isRejected
                                              ? "bg-[#DC2626] text-white"
                                              : "bg-[#ECFDF5] text-[#065F46]",
                                          )}
                                        >
                                          {isRejected ? "Ditolak" : "Disetujui"}
                                        </span>
                                      </div>
                                      <p className="mt-0.5 truncate text-xs text-[#475569]">
                                        {summarizePayload(tx.type, tx.payload ?? {}) || shortHash(tx.hash, 8, 6)}
                                      </p>
                                    </div>
                                  </button>
                                );
                              })}
                            </div>
                          )}
                        </div>
                      </div>
                    ) : (
                      /* Tab 2: Cryptographic proofs & JSON right inside the inline panel */
                      <div className="space-y-4">
                        {!role && (
                          <Alert tone="info" icon={faEyeSlash} title="Perlindungan Privasi Publik">
                            Nomor rekening di dalam payload JSON otomatis dimasking (mis. <code className="font-mono">******7000</code>) karena Anda belum masuk sebagai Admin atau Auditor.
                          </Alert>
                        )}
                        <div className="grid gap-3 rounded-xl border border-[#CBD5E1] bg-[#F7F6F2] p-4 sm:grid-cols-2">
                          <div className="sm:col-span-2">
                            <p className="text-xs font-semibold text-[#475569]">Block Hash</p>
                            <Hash value={block.hash} full className="mt-0.5" />
                          </div>
                          <div className="sm:col-span-2">
                            <p className="text-xs font-semibold text-[#475569]">Prev Hash</p>
                            <Hash
                              value={block.prev_hash}
                              href={block.height > 0 ? `/explorer/blocks/${block.height - 1}` : undefined}
                              full
                              className="mt-0.5"
                            />
                          </div>
                          <div>
                            <p className="text-xs font-semibold text-[#475569]">Tx Root</p>
                            <Hash value={block.tx_root} head={12} tail={10} className="mt-0.5" />
                          </div>
                          <div>
                            <p className="text-xs font-semibold text-[#475569]">Receipt Root</p>
                            <Hash value={block.receipt_root} head={12} tail={10} className="mt-0.5" />
                          </div>
                        </div>

                        {block.signatures.length > 0 && (
                          <div>
                            <p className="mb-2 text-xs font-semibold tracking-wide text-[#475569] uppercase">
                              Tanda Tangan Validator ({block.signatures.length})
                            </p>
                            <ul className="divide-y divide-[#CBD5E1] rounded-xl border border-[#CBD5E1]">
                              {block.signatures.map((v) => (
                                <li key={v.validator_id} className="flex flex-wrap items-center gap-3 px-4 py-2.5 text-xs">
                                  <span className="flex items-center gap-1.5 font-mono font-semibold text-[#0F172A]">
                                    <FontAwesomeIcon icon={faShieldHalved} className="h-3 w-3 text-[#065F46]" />
                                    {v.validator_id}
                                  </span>
                                  <Hash value={v.signature} head={14} tail={10} className="ml-auto" />
                                </li>
                              ))}
                            </ul>
                          </div>
                        )}

                        <JsonView value={{ transactions: block.transactions, receipts: block.receipts }} />
                      </div>
                    )}
                  </div>
                );
              })()
            ) : (
              <div className="py-6 text-center text-sm text-[#475569]">
                Belum ada data blok dari jaringan node.
              </div>
            )}

            {/* Semantic Legend */}
            <div className="mt-5 flex flex-wrap items-center gap-x-4 gap-y-2 border-t border-[#CBD5E1] pt-4 text-xs text-[#334155]">
              <span className="font-semibold text-[#0F172A]">Keterangan Warna:</span>
              <span className="inline-flex items-center gap-1.5">
                <span className="h-3 w-3 rounded-sm bg-[#6E7E2B]" />
                Antrean Blok (Pending)
              </span>
              <span className="inline-flex items-center gap-1.5">
                <span className="h-3 w-3 rounded-sm bg-[#0369A1]" />
                Blok Terkonfirmasi
              </span>
              {[
                { color: "#059669", label: "Pencairan Dana" },
                { color: "#0D9488", label: "Hasil Transfer Bank" },
                { color: "#2563EB", label: "Progress Fisik" },
                { color: "#475569", label: "Dokumen" },
                { color: "#D97706", label: "Pembekuan" },
                { color: "#0284C7", label: "Laporan Warga" },
              ].map((item) => (
                <span key={item.label} className="inline-flex items-center gap-1.5">
                  <span className="h-3 w-3 rounded-sm" style={{ backgroundColor: item.color }} />
                  {item.label}
                </span>
              ))}
              <span className="inline-flex items-center gap-1.5">
                <span className="bg-rejected-stripes h-3 w-3 rounded-sm" />
                Ditolak Aturan Sistem
              </span>
            </div>
          </div>
        </div>
      ) : (
        /* Accessible Table Mode */
        <div className="scrollbar-thin overflow-x-auto">
          <table className="w-full min-w-[720px] text-left text-sm">
            <thead className="border-b border-[#CBD5E1] bg-[#EEF1F4] text-xs font-semibold tracking-wide text-[#334155] uppercase">
              <tr>
                <th className="px-5 py-3">Tinggi Blok</th>
                <th className="px-5 py-3">Pencatat (Proposer)</th>
                <th className="px-5 py-3">Ringkasan Catatan</th>
                <th className="px-5 py-3">Kuorum</th>
                <th className="px-5 py-3">Waktu</th>
                <th className="px-5 py-3 text-right">Rincian</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-[#CBD5E1]">
              {blocks.map((b) => {
                const rejectedCount = b.receipts.filter((r) => r.status === "REJECTED").length;
                return (
                  <tr key={b.hash} className="hover:bg-[#EEF1F4]/50">
                    <td className="px-5 py-3.5 font-mono font-bold text-[#0F172A] tabular-nums">
                      #{formatNumber(b.height)}
                    </td>
                    <td className="px-5 py-3.5 font-mono text-xs text-[#334155]">
                      {b.proposer || "genesis"}
                    </td>
                    <td className="px-5 py-3.5">
                      <div className="flex flex-wrap items-center gap-2">
                        <span className="font-semibold text-[#0F172A] tabular-nums">
                          {b.transactions.length} transaksi
                        </span>
                        {rejectedCount > 0 && (
                          <Badge tone="rose" icon={faBan}>
                            {rejectedCount} ditolak
                          </Badge>
                        )}
                      </div>
                      {b.transactions[0] && (
                        <p className="mt-0.5 text-xs text-[#475569]">
                          {TX_TYPE_LABEL[b.transactions[0].type] ?? b.transactions[0].type}:{" "}
                          {summarizePayload(b.transactions[0].type, b.transactions[0].payload ?? {})}
                        </p>
                      )}
                    </td>
                    <td className="px-5 py-3.5 text-xs font-semibold text-[#334155] tabular-nums">
                      <span className="inline-flex items-center gap-1.5">
                        <FontAwesomeIcon icon={faShieldHalved} className="h-3.5 w-3.5 text-[#0369A1]" />
                        {b.height === 0 ? "Genesis" : `${b.signatures.length}/${Math.max(validatorCount, b.signatures.length)}`}
                      </span>
                    </td>
                    <td className="px-5 py-3.5 text-xs text-[#475569] tabular-nums">
                      {now ? timeAgo(b.timestamp_ms, now) : "-"}
                    </td>
                    <td className="px-5 py-3.5 text-right">
                      <Button size="sm" variant="secondary" onClick={() => onSelect({ kind: "block", block: b })}>
                        Buka Rincian
                      </Button>
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      )}
    </section>
  );
}
