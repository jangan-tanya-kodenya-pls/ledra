"use client";

import { useState } from "react";
import Link from "next/link";
import { useParams } from "next/navigation";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import { faArrowLeft, faCircleNodes, faHourglassHalf, faMoneyCheckDollar } from "@fortawesome/free-solid-svg-icons";
import type { TxStatus } from "@/lib/types";
import { TX_TYPE_LABEL } from "@/lib/constants";
import { formatDateTime } from "@/lib/format";
import { useApi } from "@/hooks/useApi";
import { useAuth } from "@/components/providers/AuthProvider";
import { ButtonLink, Card, CardHeader, KeyValue } from "@/components/ui/primitives";
import { Alert, ErrorState, Hash, JsonView, LoadingState, ReasonList } from "@/components/ui/feedback";
import { ReceiptBadge } from "@/components/ui/StatusBadge";
import { TX_ICON, summarizePayload } from "@/components/explorer/TxTimeline";

export function TxDetail() {
  const { hash } = useParams<{ hash: string }>();
  const { role } = useAuth();
  const [committed, setCommitted] = useState(false);
  const tx = useApi<TxStatus>(`/explorer/tx/${hash}`, { refreshInterval: committed ? undefined : 2000 });

  // Stop polling once committed (state adjusted during render).
  if (!committed && tx.data?.status === "COMMITTED") setCommitted(true);

  if (tx.loading && !tx.data) return <LoadingState label="Memuat transaksi…" className="py-32" />;
  if (tx.error && !tx.data)
    return (
      <div className="mx-auto max-w-3xl px-4 py-16">
        <Card>
          <ErrorState error={tx.error} onRetry={tx.refresh} />
        </Card>
        <div className="mt-4 text-center">
          <ButtonLink href="/explorer" variant="ghost" icon={faArrowLeft}>
            Kembali ke explorer
          </ButtonLink>
        </div>
      </div>
    );

  const d = tx.data!;
  const t = d.tx;
  const projectId = typeof t.payload?.project_id === "string" ? t.payload.project_id : undefined;

  return (
    <div className="mx-auto max-w-5xl px-4 py-8 sm:px-6 lg:px-8">
      <ButtonLink href="/explorer" variant="ghost" size="sm" icon={faArrowLeft} className="mb-4 -ml-2">
        Explorer
      </ButtonLink>

      <div className="flex flex-wrap items-center gap-4">
        <span className="flex h-14 w-14 items-center justify-center rounded-2xl bg-slate-900 text-white">
          <FontAwesomeIcon icon={TX_ICON[t.type] ?? faCircleNodes} className="h-6 w-6" />
        </span>
        <div className="min-w-0 flex-1">
          <p className="text-sm font-medium text-emerald-700">Transaksi</p>
          <h1 className="text-2xl font-bold tracking-tight text-slate-900">{TX_TYPE_LABEL[t.type] ?? t.type}</h1>
        </div>
        <div className="flex items-center gap-2">
          {d.status === "PENDING" ? (
            <span className="inline-flex items-center gap-2 rounded-full bg-amber-50 px-3 py-1 text-sm font-medium text-amber-800 ring-1 ring-amber-200">
              <FontAwesomeIcon icon={faHourglassHalf} className="h-3.5 w-3.5" />
              Di mempool
            </span>
          ) : (
            <ReceiptBadge status={d.receipt?.status} />
          )}
        </div>
      </div>

      <p className="mt-3 text-slate-600">{summarizePayload(t.type, t.payload ?? {})}</p>

      {d.receipt?.status === "REJECTED" && (
        <Alert tone="danger" title="Ditolak smart contract" className="mt-6">
          <p className="mb-3">Transaksi tetap tercatat di block sebagai bukti audit, tanpa mengubah state.</p>
          <ReasonList codes={d.receipt.codes} />
        </Alert>
      )}
      {d.receipt?.event && (
        <Alert tone="success" title={`Event: ${d.receipt.event}`} className="mt-6">
          {d.receipt.event === "PAYMENT_AUTHORIZED" && (
            <Link href={`/payments/${t.hash}`} className="inline-flex items-center gap-2 font-medium underline">
              <FontAwesomeIcon icon={faMoneyCheckDollar} className="h-3.5 w-3.5" />
              Lihat status pembayaran
            </Link>
          )}
        </Alert>
      )}

      <Card className="mt-6">
        <CardHeader title="Detail transaksi" />
        <dl className="grid gap-5 p-6 sm:grid-cols-2">
          <KeyValue label="Hash" className="sm:col-span-2">
            <Hash value={t.hash} full />
          </KeyValue>
          <KeyValue label="Status">{d.status === "COMMITTED" ? "Committed" : "Pending"}</KeyValue>
          <KeyValue label="Block">
            {d.block_height !== undefined && d.status === "COMMITTED" ? (
              <Link href={`/explorer/blocks/${d.block_height}`} className="font-mono text-emerald-700 hover:underline">
                #{d.block_height}
              </Link>
            ) : (
              "-"
            )}
          </KeyValue>
          <KeyValue label="Tipe">
            <span className="font-mono">{t.type}</span>
          </KeyValue>
          <KeyValue label="Waktu">{formatDateTime(t.timestamp_ms)}</KeyValue>
          <KeyValue label="Aktor">
            {t.actor} <span className="text-slate-500">({t.actor_role})</span>
          </KeyValue>
          <KeyValue label="Penanda tangan">
            <span className="font-mono">{t.signer}</span>
          </KeyValue>
          <KeyValue label="Nonce">
            <span className="font-mono text-xs">{t.nonce}</span>
          </KeyValue>
          <KeyValue label="Chain ID">
            <span className="font-mono">{t.chain_id}</span>
          </KeyValue>
          <KeyValue label="Tanda tangan Ed25519" className="sm:col-span-2">
            <Hash value={t.signature} full />
          </KeyValue>
          {projectId && (
            <KeyValue label="Proyek" className="sm:col-span-2">
              <Link href={`/projects/${projectId}`} className="font-medium text-emerald-700 hover:underline">
                Buka proyek →
              </Link>
            </KeyValue>
          )}
        </dl>
      </Card>

      <Card className="mt-6">
        <CardHeader
          title="Payload"
          subtitle={role ? "Payload utuh (login petugas)." : "Nomor rekening dimasking untuk publik."}
        />
        <div className="p-5">
          <JsonView value={t.payload} />
        </div>
      </Card>
    </div>
  );
}
