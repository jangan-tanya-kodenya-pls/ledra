"use client";

import Link from "next/link";
import { useParams } from "next/navigation";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import {
  faArrowLeft,
  faChevronLeft,
  faChevronRight,
  faCube,
  faFileSignature,
  faArrowRightArrowLeft,
} from "@fortawesome/free-solid-svg-icons";
import type { Block } from "@/lib/types";
import { formatDateTime, formatNumber } from "@/lib/format";
import { useApi } from "@/hooks/useApi";
import { useAuth } from "@/components/providers/AuthProvider";
import { ButtonLink, Card, CardHeader, KeyValue } from "@/components/ui/primitives";
import { EmptyState, ErrorState, Hash, LoadingState } from "@/components/ui/feedback";
import { TxTimeline } from "@/components/explorer/TxTimeline";

export function BlockDetail() {
  const { height } = useParams<{ height: string }>();
  const h = Number(height);
  const { role } = useAuth();
  const block = useApi<Block>(`/explorer/blocks/${height}`);
  const next = useApi<Block>(`/explorer/blocks/${h + 1}`, { refreshInterval: 3000 });

  if (block.loading && !block.data) return <LoadingState label="Memuat block…" className="py-32" />;
  if (block.error && !block.data)
    return (
      <div className="mx-auto max-w-3xl px-4 py-16">
        <Card>
          <ErrorState error={block.error} onRetry={block.refresh} />
        </Card>
        <div className="mt-4 text-center">
          <ButtonLink href="/explorer" variant="ghost" icon={faArrowLeft}>
            Kembali ke explorer
          </ButtonLink>
        </div>
      </div>
    );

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
          Explorer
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
            #{Math.max(0, h - 1)}
          </ButtonLink>
          <ButtonLink
            href={`/explorer/blocks/${h + 1}`}
            variant="secondary"
            size="sm"
            iconRight={faChevronRight}
            aria-disabled={!next.data}
            className={!next.data ? "pointer-events-none opacity-50" : undefined}
          >
            #{h + 1}
          </ButtonLink>
        </div>
      </div>

      <div className="flex items-center gap-4">
        <span className="flex h-14 w-14 items-center justify-center rounded-2xl bg-gradient-to-br from-emerald-500 to-teal-700 text-white shadow-lg shadow-emerald-700/20">
          <FontAwesomeIcon icon={faCube} className="h-6 w-6" />
        </span>
        <div>
          <p className="text-sm font-medium text-emerald-700">Block</p>
          <h1 className="font-mono text-3xl font-bold tracking-tight text-slate-900">#{formatNumber(b.height)}</h1>
        </div>
      </div>

      <Card className="mt-6">
        <dl className="grid gap-5 p-6 sm:grid-cols-2 lg:grid-cols-3">
          <KeyValue label="Hash block" className="sm:col-span-2 lg:col-span-3">
            <Hash value={b.hash} full />
          </KeyValue>
          <KeyValue label="Prev hash" className="sm:col-span-2 lg:col-span-3">
            {b.height > 0 ? <Hash value={b.prev_hash} href={`/explorer/blocks/${b.height - 1}`} full /> : <Hash value={b.prev_hash} full />}
          </KeyValue>
          <KeyValue label="Waktu">{formatDateTime(b.timestamp_ms)}</KeyValue>
          <KeyValue label="Proposer">{b.proposer || "genesis"}</KeyValue>
          <KeyValue label="Chain ID">
            <span className="font-mono">{b.chain_id}</span>
          </KeyValue>
          <KeyValue label="Tx root">
            <Hash value={b.tx_root} />
          </KeyValue>
          <KeyValue label="Receipt root">
            <Hash value={b.receipt_root} />
          </KeyValue>
          <KeyValue label="Transaksi">
            {b.transactions.length} {rejected > 0 && <span className="text-rose-600">({rejected} ditolak)</span>}
          </KeyValue>
        </dl>
      </Card>

      <Card className="mt-6">
        <CardHeader
          icon={faFileSignature}
          title={`Tanda tangan validator (${b.signatures.length})`}
          subtitle="Vote Ed25519 atas hash block. Block sah setelah mencapai kuorum mayoritas."
        />
        {b.signatures.length === 0 ? (
          <p className="p-5 text-sm text-slate-500">Block genesis tidak memerlukan tanda tangan.</p>
        ) : (
          <ul className="divide-y divide-slate-100">
            {b.signatures.map((s) => (
              <li key={s.validator_id} className="flex flex-wrap items-center gap-3 px-5 py-3 text-sm">
                <span className="w-28 font-semibold text-slate-900">{s.validator_id}</span>
                <Hash value={s.signature} head={16} tail={12} className="min-w-0 flex-1" />
              </li>
            ))}
          </ul>
        )}
      </Card>

      <div className="mt-8">
        <div className="mb-4 flex items-center gap-2">
          <FontAwesomeIcon icon={faArrowRightArrowLeft} className="h-4 w-4 text-emerald-600" />
          <h2 className="text-lg font-semibold text-slate-900">Transaksi & receipt</h2>
          {!role && <span className="text-xs text-slate-500">(nomor rekening dimasking)</span>}
        </div>
        {txLocations.length === 0 ? (
          <Card>
            <EmptyState icon={faArrowRightArrowLeft} title="Block tanpa transaksi" />
          </Card>
        ) : (
          <TxTimeline items={txLocations} showProject />
        )}
      </div>

      <p className="mt-8 text-center text-xs text-slate-500">
        Ingin memastikan block ini tidak dimodifikasi?{" "}
        <Link href="/explorer#nodes" className="font-medium text-emerald-700 hover:underline">
          Verifikasi chain per node
        </Link>
      </p>
    </div>
  );
}
