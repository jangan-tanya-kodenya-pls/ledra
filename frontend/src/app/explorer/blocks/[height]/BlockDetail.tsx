"use client";

import { useState } from "react";
import Link from "next/link";
import { useParams } from "next/navigation";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import {
  faArrowLeft,
  faArrowRightArrowLeft,
  faChevronLeft,
  faChevronRight,
  faCube,
  faEyeSlash,
  faFileSignature,
  faShieldHalved,
} from "@fortawesome/free-solid-svg-icons";
import type { Block } from "@/lib/types";
import { cn, formatDateTime, formatNumber } from "@/lib/format";
import { useApi } from "@/hooks/useApi";
import { useAuth } from "@/components/providers/AuthProvider";
import { ButtonLink, Card, CardHeader, KeyValue } from "@/components/ui/primitives";
import { Alert, EmptyState, ErrorState, Hash, JsonView, LoadingState } from "@/components/ui/feedback";
import { TxTimeline } from "@/components/explorer/TxTimeline";

export function BlockDetail() {
  const { height } = useParams<{ height: string }>();
  const h = Number(height);
  const { role } = useAuth();
  const [tab, setTab] = useState<"citizen" | "crypto">("citizen");
  const block = useApi<Block>(`/explorer/blocks/${height}`);
  const next = useApi<Block>(`/explorer/blocks/${h + 1}`, { refreshInterval: 4000 });

  if (block.loading && !block.data) return <LoadingState label="Memuat rincian blok…" className="py-32" />;
  if (block.error && !block.data) {
    return (
      <div className="mx-auto max-w-3xl px-4 py-16">
        <Card>
          <ErrorState error={block.error} onRetry={block.refresh} />
        </Card>
        <div className="mt-4 text-center">
          <ButtonLink href="/explorer" variant="ghost" icon={faArrowLeft}>
            Kembali ke Live Explorer
          </ButtonLink>
        </div>
      </div>
    );
  }

  const b = block.data!;
  const txLocations = b.transactions.map((tx, i) => ({
    block_height: b.height,
    tx_index: i,
    tx,
    receipt: b.receipts[i] ?? { tx_hash: tx.hash, status: "ACCEPTED" as const, codes: [] },
  }));
  const rejected = b.receipts.filter((r) => r.status === "REJECTED").length;

  return (
    <div className="mx-auto max-w-6xl px-4 py-8 sm:px-6 lg:px-8">
      <div className="mb-4 flex flex-wrap items-center justify-between gap-2">
        <ButtonLink href="/explorer" variant="ghost" size="sm" icon={faArrowLeft} className="-ml-2">
          Live Explorer
        </ButtonLink>
        <div className="flex gap-2">
          <ButtonLink
            href={`/explorer/blocks/${Math.max(0, h - 1)}`}
            variant="secondary"
            size="sm"
            icon={faChevronLeft}
            aria-disabled={h === 0}
            className={h === 0 ? "pointer-events-none opacity-50" : undefined}
          >
            Blok #{Math.max(0, h - 1)}
          </ButtonLink>
          <ButtonLink
            href={`/explorer/blocks/${h + 1}`}
            variant="secondary"
            size="sm"
            iconRight={faChevronRight}
            aria-disabled={!next.data}
            className={!next.data ? "pointer-events-none opacity-50" : undefined}
          >
            Blok #{h + 1}
          </ButtonLink>
        </div>
      </div>

      <div className="flex items-center gap-4">
        <span className="flex h-14 w-14 items-center justify-center rounded-xl border border-[#99F6E4] bg-[#F0FDFA] text-[#0F766E]">
          <FontAwesomeIcon icon={faCube} className="h-6 w-6" />
        </span>
        <div>
          <p className="text-sm font-semibold text-[#0F766E]">Blok Tercatat Permanen</p>
          <h1 className="font-heading font-mono text-3xl font-bold tracking-tight text-[#0A1F3A] tabular-nums">
            #{formatNumber(b.height)}
          </h1>
        </div>
      </div>

      {/* Dual-layer tabs */}
      <div className="mt-6 flex border-b border-[#CBD5E1]">
        {[
          { key: "citizen" as const, label: "Penjelasan untuk Warga" },
          { key: "crypto" as const, label: "Bukti Kriptografi & JSON" },
        ].map((t) => (
          <button
            key={t.key}
            type="button"
            onClick={() => setTab(t.key)}
            className={cn(
              "-mb-px min-h-[44px] cursor-pointer border-b-2 px-4 py-3 text-sm font-semibold transition-colors",
              tab === t.key
                ? "border-[#0F766E] text-[#0F766E]"
                : "border-transparent text-[#475569] hover:text-[#0A1F3A]",
            )}
          >
            {t.label}
          </button>
        ))}
      </div>

      {tab === "citizen" ? (
        <div className="mt-6 space-y-8">
          <Card>
            <dl className="grid gap-5 p-6 sm:grid-cols-2 lg:grid-cols-4">
              <KeyValue label="Waktu Pengesahan">{formatDateTime(b.timestamp_ms)}</KeyValue>
              <KeyValue label="Node Pencatat (Proposer)">
                <span className="font-mono font-semibold">{b.proposer || "genesis"}</span>
              </KeyValue>
              <KeyValue label="Jumlah Catatan">
                <span className="font-semibold tabular-nums">{b.transactions.length} catatan</span>{" "}
                {rejected > 0 && <span className="font-semibold text-[#991B1B]">({rejected} ditolak)</span>}
              </KeyValue>
              <KeyValue label="Persetujuan Validator">
                <span className="font-semibold tabular-nums">
                  {b.height === 0 ? "Genesis" : `${b.signatures.length} tanda tangan`}
                </span>
              </KeyValue>
            </dl>
          </Card>

          <div>
            <div className="mb-4 flex flex-wrap items-center gap-2">
              <FontAwesomeIcon icon={faArrowRightArrowLeft} className="h-4 w-4 text-[#0F766E]" />
              <h2 className="font-heading text-lg font-bold text-[#0A1F3A]">Daftar Transaksi &amp; Hasil Pemeriksaan</h2>
              {!role && (
                <span className="text-xs font-medium text-[#475569]">
                  (Nomor rekening dimasking untuk privasi publik)
                </span>
              )}
            </div>
            {txLocations.length === 0 ? (
              <Card>
                <EmptyState icon={faArrowRightArrowLeft} title="Blok Tanpa Transaksi" />
              </Card>
            ) : (
              <TxTimeline items={txLocations} showProject />
            )}
          </div>
        </div>
      ) : (
        <div className="mt-6 space-y-6">
          {!role && (
            <Alert tone="info" icon={faEyeSlash} title="Perlindungan Privasi Publik">
              Nomor rekening pada payload JSON otomatis dimasking karena Anda belum masuk sebagai Admin atau Auditor.
            </Alert>
          )}

          <Card>
            <CardHeader title="Metadata Kriptografi Blok" icon={faShieldHalved} />
            <dl className="grid gap-5 p-6 sm:grid-cols-2 lg:grid-cols-3">
              <KeyValue label="Hash Blok" className="sm:col-span-2 lg:col-span-3">
                <Hash value={b.hash} full />
              </KeyValue>
              <KeyValue label="Prev Hash" className="sm:col-span-2 lg:col-span-3">
                {b.height > 0 ? (
                  <Hash value={b.prev_hash} href={`/explorer/blocks/${b.height - 1}`} full />
                ) : (
                  <Hash value={b.prev_hash} full />
                )}
              </KeyValue>
              <KeyValue label="Chain ID">
                <span className="font-mono">{b.chain_id}</span>
              </KeyValue>
              <KeyValue label="Tx Root">
                <Hash value={b.tx_root} />
              </KeyValue>
              <KeyValue label="Receipt Root">
                <Hash value={b.receipt_root} />
              </KeyValue>
            </dl>
          </Card>

          <Card>
            <CardHeader
              icon={faFileSignature}
              title={`Tanda Tangan Validator (${b.signatures.length})`}
              subtitle="Vote Ed25519 atas hash blok. Blok sah setelah mencapai kuorum mayoritas."
            />
            {b.signatures.length === 0 ? (
              <p className="p-5 text-sm text-[#475569]">Blok genesis tidak memerlukan tanda tangan validator.</p>
            ) : (
              <ul className="divide-y divide-[#CBD5E1]">
                {b.signatures.map((s) => (
                  <li key={s.validator_id} className="flex flex-wrap items-center gap-3 px-5 py-3 text-sm">
                    <span className="w-28 font-mono font-semibold text-[#0A1F3A]">{s.validator_id}</span>
                    <Hash value={s.signature} head={16} tail={12} className="min-w-0 flex-1" />
                  </li>
                ))}
              </ul>
            )}
          </Card>

          <Card>
            <CardHeader title="Data Mentah Blok (JSON)" />
            <div className="p-5">
              <JsonView value={b} />
            </div>
          </Card>
        </div>
      )}

      <p className="mt-8 text-center text-sm text-[#475569]">
        Ingin memastikan seluruh rantai blok belum dimodifikasi?{" "}
        <Link href="/explorer" className="font-semibold text-[#0F766E] hover:underline">
          Jalankan verifikasi penuh di Live Explorer
        </Link>
      </p>
    </div>
  );
}
