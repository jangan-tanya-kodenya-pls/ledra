"use client";

import { useEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import Link from "next/link";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import {
  faArrowUpRightFromSquare,
  faBan,
  faCircleCheck,
  faCube,
  faEyeSlash,
  faFileSignature,
  faShieldHalved,
  faUserCheck,
  faXmark,
} from "@fortawesome/free-solid-svg-icons";
import { ACTOR_ROLE_LABEL, TX_TYPE_LABEL } from "@/lib/constants";
import { cn, formatDateTime, formatNumber, formatRupiah } from "@/lib/format";
import { useAuth } from "@/components/providers/AuthProvider";
import { Badge, ButtonLink, KeyValue } from "@/components/ui/primitives";
import { Alert, Hash, JsonView, ReasonList } from "@/components/ui/feedback";
import { ReceiptBadge } from "@/components/ui/StatusBadge";
import type { InspectorSelection } from "./ConveyorBelt";
import { TX_ICON, summarizePayload } from "./TxTimeline";

export function BlockInspectorDrawer({
  selection,
  onClose,
}: {
  selection: InspectorSelection;
  onClose: () => void;
}) {
  const { role } = useAuth();
  const [tab, setTab] = useState<"citizen" | "crypto">("citizen");
  const panelRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!selection) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") onClose();
    };
    document.addEventListener("keydown", onKey);
    const prev = document.body.style.overflow;
    document.body.style.overflow = "hidden";
    panelRef.current?.focus();
    return () => {
      document.removeEventListener("keydown", onKey);
      document.body.style.overflow = prev;
    };
  }, [selection, onClose]);

  if (!selection) return null;

  const isTx = selection.kind === "tx";
  const block = selection.block;
  const tx = isTx ? selection.tx : null;
  const receipt = isTx ? selection.receipt : null;
  const payload = tx?.payload ?? {};
  const projectId = typeof payload.project_id === "string" ? payload.project_id : undefined;
  const amount = typeof payload.amount === "number" ? payload.amount : undefined;
  const docFile = typeof payload.file_name === "string" ? payload.file_name : undefined;

  return createPortal(
    <div className="fixed inset-0 z-50 flex justify-end">
      <div className="fade-in absolute inset-0 bg-[#0F172A]/60" onClick={onClose} aria-hidden />
      <aside
        ref={panelRef}
        role="dialog"
        aria-modal="true"
        tabIndex={-1}
        aria-label={isTx ? "Pemeriksa Transaksi" : `Pemeriksa Blok #${block.height}`}
        className="relative flex h-full w-full max-w-xl flex-col border-l border-[#CBD5E1] bg-white outline-none"
      >
        {/* Header */}
        <div className="flex items-start gap-3 border-b border-[#CBD5E1] px-5 py-4">
          <span className="flex h-10 w-10 shrink-0 items-center justify-center rounded-lg border border-[#BFDBFE] bg-[#EFF6FF] text-[#0369A1]">
            <FontAwesomeIcon icon={isTx && tx ? (TX_ICON[tx.type] ?? faCube) : faCube} className="h-4 w-4" />
          </span>
          <div className="min-w-0 flex-1">
            <p className="font-mono text-xs font-semibold text-[#0369A1]">
              {isTx ? `Blok #${formatNumber(block.height)} · Transaksi #${selection.index + 1}` : `Blok #${formatNumber(block.height)}`}
            </p>
            <h2 className="font-heading text-lg font-bold text-[#0F172A]">
              {isTx && tx ? (TX_TYPE_LABEL[tx.type] ?? tx.type) : `Rincian Blok #${formatNumber(block.height)}`}
            </h2>
          </div>
          <button
            type="button"
            onClick={onClose}
            aria-label="Tutup panel pemeriksa"
            className="inline-flex min-h-[44px] min-w-[44px] cursor-pointer items-center justify-center rounded-lg text-[#475569] hover:bg-[#EEF1F4] hover:text-[#0F172A] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[#0369A1]"
          >
            <FontAwesomeIcon icon={faXmark} className="h-4 w-4" />
          </button>
        </div>

        {/* Dual-layer Tabs (Bagian 4.4) */}
        <div className="flex border-b border-[#CBD5E1] bg-[#EEF1F4]/60 px-5">
          {[
            { key: "citizen" as const, label: "Penjelasan untuk Warga" },
            { key: "crypto" as const, label: "Bukti Kriptografi & JSON" },
          ].map((t) => (
            <button
              key={t.key}
              type="button"
              onClick={() => setTab(t.key)}
              className={cn(
                "-mb-px min-h-[44px] cursor-pointer border-b-2 px-4 py-2.5 text-sm font-semibold transition-colors",
                tab === t.key
                  ? "border-[#0369A1] text-[#0369A1]"
                  : "border-transparent text-[#475569] hover:text-[#0F172A]",
              )}
            >
              {t.label}
            </button>
          ))}
        </div>

        {/* Body */}
        <div className="scrollbar-thin flex-1 overflow-y-auto p-5">
          {tab === "citizen" ? (
            isTx && tx && receipt ? (
              <div className="space-y-5">
                <div className="flex flex-wrap items-center gap-2">
                  <ReceiptBadge status={receipt.status} />
                  {receipt.event && (
                    <Badge tone="sky" icon={faCircleCheck}>
                      {receipt.event}
                    </Badge>
                  )}
                </div>

                {receipt.status === "REJECTED" && (
                  <Alert tone="danger" icon={faBan} title="Ditolak Aturan Sistem">
                    <p className="mb-3">
                      Transaksi ini tidak diizinkan mengubah anggaran atau status proyek, tetapi tetap dicatat permanen sebagai jejak audit.
                    </p>
                    <ReasonList codes={receipt.codes} />
                  </Alert>
                )}

                <dl className="grid gap-4 rounded-xl border border-[#CBD5E1] bg-[#F7F6F2] p-4 sm:grid-cols-2">
                  <KeyValue label="Pihak Pencatat" className="sm:col-span-2">
                    <span className="inline-flex items-center gap-2 font-semibold text-[#0F172A]">
                      <FontAwesomeIcon icon={faUserCheck} className="h-3.5 w-3.5 text-[#0369A1]" />
                      {tx.actor} · {ACTOR_ROLE_LABEL[tx.actor_role] ?? tx.actor_role}
                    </span>
                  </KeyValue>
                  <KeyValue label="Tindakan yang Dilakukan" className="sm:col-span-2">
                    {TX_TYPE_LABEL[tx.type] ?? tx.type}
                  </KeyValue>
                  <KeyValue label="Ringkasan" className="sm:col-span-2">
                    {summarizePayload(tx.type, payload) || "-"}
                  </KeyValue>
                  {amount !== undefined && (
                    <KeyValue label="Nominal Dana">
                      <span className="font-mono font-bold text-[#0F172A] tabular-nums">
                        {formatRupiah(amount)}
                      </span>
                    </KeyValue>
                  )}
                  {docFile && (
                    <KeyValue label="Dokumen Lampiran">
                      {docFile}
                    </KeyValue>
                  )}
                  <KeyValue label="Waktu Pencatatan">{formatDateTime(tx.timestamp_ms)}</KeyValue>
                  <KeyValue label="Disahkan di Blok">
                    <Link
                      href={`/explorer/blocks/${block.height}`}
                      className="font-mono font-semibold text-[#0369A1] hover:underline"
                    >
                      #{formatNumber(block.height)}
                    </Link>
                  </KeyValue>
                </dl>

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
              /* Block citizen overview */
              <div className="space-y-5">
                <dl className="grid gap-4 rounded-xl border border-[#CBD5E1] bg-[#F7F6F2] p-4 sm:grid-cols-2">
                  <KeyValue label="Nomor Blok">
                    <span className="font-mono font-bold tabular-nums">#{formatNumber(block.height)}</span>
                  </KeyValue>
                  <KeyValue label="Waktu Pengesahan">{formatDateTime(block.timestamp_ms)}</KeyValue>
                  <KeyValue label="Node Pencatat (Proposer)">
                    <span className="font-mono font-semibold">{block.proposer || "genesis"}</span>
                  </KeyValue>
                  <KeyValue label="Pengesahan Validator">
                    <span className="font-semibold tabular-nums">
                      {block.height === 0 ? "Blok Genesis" : `${block.signatures.length} tanda tangan validator`}
                    </span>
                  </KeyValue>
                </dl>

                <div>
                  <h3 className="font-heading mb-2 text-sm font-semibold text-[#0F172A]">
                    Daftar Catatan di Blok Ini ({block.transactions.length})
                  </h3>
                  {block.transactions.length === 0 ? (
                    <p className="rounded-lg border border-[#CBD5E1] bg-[#F7F6F2] p-4 text-sm text-[#475569]">
                      Blok ini tidak memuat transaksi baru (menjaga kesinambungan waktu jaringan).
                    </p>
                  ) : (
                    <ul className="space-y-2">
                      {block.transactions.map((item, idx) => {
                        const r = block.receipts[idx] ?? {
                          tx_hash: item.hash,
                          status: "ACCEPTED" as const,
                          codes: [],
                        };
                        return (
                          <li
                            key={item.hash}
                            className={cn(
                              "rounded-xl border p-3.5",
                              r.status === "REJECTED" ? "border-[#FECACA] bg-[#FEF2F2]" : "border-[#CBD5E1] bg-white",
                            )}
                          >
                            <div className="flex flex-wrap items-center justify-between gap-2">
                              <span className="font-semibold text-[#0F172A]">
                                {TX_TYPE_LABEL[item.type] ?? item.type}
                              </span>
                              <ReceiptBadge status={r.status} />
                            </div>
                            <p className="mt-1 text-sm text-[#334155]">
                              {summarizePayload(item.type, item.payload ?? {})}
                            </p>
                            {r.status === "REJECTED" && r.codes.length > 0 && (
                              <ReasonList codes={r.codes} className="mt-2.5" />
                            )}
                          </li>
                        );
                      })}
                    </ul>
                  )}
                </div>

                <ButtonLink href={`/explorer/blocks/${block.height}`} size="sm" iconRight={faArrowUpRightFromSquare}>
                  Buka Halaman Penuh Blok #{formatNumber(block.height)}
                </ButtonLink>
              </div>
            )
          ) : (
            /* Tab 2: Cryptographic Proofs & Raw JSON */
            <div className="space-y-5">
              {!role && (
                <Alert tone="info" icon={faEyeSlash} title="Perlindungan Privasi Publik">
                  Nomor rekening di dalam payload JSON otomatis dimasking (mis. <code className="font-mono">******7000</code>) karena Anda belum masuk sebagai Admin atau Auditor.
                </Alert>
              )}

              <dl className="grid gap-4 rounded-xl border border-[#CBD5E1] bg-[#F7F6F2] p-4 sm:grid-cols-2">
                <KeyValue label="Block Hash" className="sm:col-span-2">
                  <Hash value={block.hash} full />
                </KeyValue>
                <KeyValue label="Prev Hash" className="sm:col-span-2">
                  <Hash value={block.prev_hash} full />
                </KeyValue>
                <KeyValue label="Tx Root" className="sm:col-span-2">
                  <Hash value={block.tx_root} full />
                </KeyValue>
                <KeyValue label="Receipt Root" className="sm:col-span-2">
                  <Hash value={block.receipt_root} full />
                </KeyValue>
                {tx && (
                  <>
                    <KeyValue label="Tx Hash" className="sm:col-span-2">
                      <Hash value={tx.hash} full />
                    </KeyValue>
                    <KeyValue label="Nonce">
                      <span className="font-mono text-xs">{tx.nonce}</span>
                    </KeyValue>
                    <KeyValue label="Signer">
                      <span className="font-mono text-xs">{tx.signer}</span>
                    </KeyValue>
                    <KeyValue label="Signature (Ed25519)" className="sm:col-span-2">
                      <Hash value={tx.signature} full />
                    </KeyValue>
                  </>
                )}
              </dl>

              <div>
                <h3 className="font-heading mb-2 flex items-center gap-2 text-sm font-semibold text-[#0F172A]">
                  <FontAwesomeIcon icon={faFileSignature} className="h-3.5 w-3.5 text-[#0369A1]" />
                  Tanda Tangan Validator ({block.signatures.length})
                </h3>
                {block.signatures.length === 0 ? (
                  <p className="text-xs text-[#475569]">Blok genesis tidak memerlukan vote validator.</p>
                ) : (
                  <ul className="divide-y divide-[#CBD5E1] rounded-xl border border-[#CBD5E1]">
                    {block.signatures.map((v) => (
                      <li key={v.validator_id} className="flex items-center gap-3 px-3.5 py-2.5 text-xs">
                        <span className="flex items-center gap-1.5 font-semibold text-[#0F172A]">
                          <FontAwesomeIcon icon={faShieldHalved} className="h-3 w-3 text-[#065F46]" />
                          {v.validator_id}
                        </span>
                        <Hash value={v.signature} head={12} tail={8} className="ml-auto" />
                      </li>
                    ))}
                  </ul>
                )}
              </div>

              <div>
                <h3 className="font-heading mb-2 text-sm font-semibold text-[#0F172A]">
                  {tx ? "Payload JSON Asli Transaksi" : "Daftar Transaksi & Receipt (JSON)"}
                </h3>
                <JsonView value={tx ? { tx, receipt } : { transactions: block.transactions, receipts: block.receipts }} />
              </div>
            </div>
          )}
        </div>
      </aside>
    </div>,
    document.body,
  );
}
