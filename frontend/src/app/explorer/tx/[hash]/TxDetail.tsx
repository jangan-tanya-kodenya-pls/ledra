"use client";

import { useState } from "react";
import Link from "next/link";
import { useParams } from "next/navigation";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import {
  faArrowLeft,
  faBan,
  faCircleNodes,
  faEyeSlash,
  faHourglassHalf,
  faMoneyCheckDollar,
  faShieldHalved,
} from "@fortawesome/free-solid-svg-icons";
import type { TxStatus } from "@/lib/types";
import { ACTOR_ROLE_LABEL, TX_TYPE_LABEL } from "@/lib/constants";
import { cn, formatDateTime } from "@/lib/format";
import { useApi } from "@/hooks/useApi";
import { useAuth } from "@/components/providers/AuthProvider";
import { ButtonLink, Card, CardHeader, KeyValue } from "@/components/ui/primitives";
import { Alert, ErrorState, Hash, JsonView, LoadingState, ReasonList } from "@/components/ui/feedback";
import { ReceiptBadge } from "@/components/ui/StatusBadge";
import { TX_ICON, summarizePayload } from "@/components/explorer/TxTimeline";

export function TxDetail() {
  const { hash } = useParams<{ hash: string }>();
  const { role } = useAuth();
  const [tab, setTab] = useState<"citizen" | "crypto">("citizen");
  const tx = useApi<TxStatus>(`/explorer/tx/${hash}`, { refreshInterval: 3000 });

  if (tx.loading && !tx.data) return <LoadingState label="Memuat rincian transaksi…" className="py-32" />;
  if (tx.error && !tx.data) {
    return (
      <div className="mx-auto max-w-3xl px-4 py-16">
        <Card>
          <ErrorState error={tx.error} onRetry={tx.refresh} />
        </Card>
        <div className="mt-4 text-center">
          <ButtonLink href="/explorer" variant="ghost" icon={faArrowLeft}>
            Kembali ke Live Explorer
          </ButtonLink>
        </div>
      </div>
    );
  }

  const d = tx.data!;
  const t = d.tx;
  const projectId = typeof t.payload?.project_id === "string" ? t.payload.project_id : undefined;

  return (
    <div className="mx-auto max-w-5xl px-4 py-8 sm:px-6 lg:px-8">
      <ButtonLink href="/explorer" variant="ghost" size="sm" icon={faArrowLeft} className="-ml-2 mb-4">
        Live Explorer
      </ButtonLink>

      <div className="flex flex-wrap items-center gap-4">
        <span className="flex h-14 w-14 items-center justify-center rounded-xl border border-[#BFDBFE] bg-[#EFF6FF] text-[#0369A1]">
          <FontAwesomeIcon icon={TX_ICON[t.type] ?? faCircleNodes} className="h-6 w-6" />
        </span>
        <div className="min-w-0 flex-1">
          <p className="text-sm font-semibold text-[#0369A1]">Catatan Transaksi</p>
          <h1 className="font-heading text-2xl font-bold tracking-tight text-[#0F172A]">
            {TX_TYPE_LABEL[t.type] ?? t.type}
          </h1>
        </div>
        <div className="flex items-center gap-2">
          {d.status === "PENDING" ? (
            <span className="inline-flex items-center gap-2 rounded-md border border-[#FDE68A] bg-[#FFFBEB] px-3 py-1.5 text-sm font-semibold text-[#92400E]">
              <FontAwesomeIcon icon={faHourglassHalf} className="h-3.5 w-3.5" />
              Menunggu Blok Berikutnya
            </span>
          ) : (
            <ReceiptBadge status={d.receipt?.status} />
          )}
        </div>
      </div>

      <p className="mt-3 text-base text-[#334155]">{summarizePayload(t.type, t.payload ?? {})}</p>

      {d.receipt?.status === "REJECTED" && (
        <Alert tone="danger" icon={faBan} title="Ditolak Aturan Sistem (Smart Contract)" className="mt-6">
          <p className="mb-3">
            Transaksi ini tidak diizinkan mengubah status atau saldo, tetapi tetap dicatat permanen sebagai jejak audit.
          </p>
          <ReasonList codes={d.receipt.codes} />
        </Alert>
      )}

      {d.receipt?.event && (
        <Alert tone="success" title={`Hasil: ${d.receipt.event}`} className="mt-6">
          {d.receipt.event === "PAYMENT_AUTHORIZED" && (
            <Link
              href={`/payments/${t.hash}`}
              className="inline-flex items-center gap-2 font-semibold underline hover:text-[#075985]"
            >
              <FontAwesomeIcon icon={faMoneyCheckDollar} className="h-3.5 w-3.5" />
              Pantau Status Transfer Bank
            </Link>
          )}
        </Alert>
      )}

      {/* Dual-layer tabs */}
      <div className="mt-6 flex border-b border-[#CBD5E1]">
        {[
          { key: "citizen" as const, label: "Penjelasan untuk Warga" },
          { key: "crypto" as const, label: "Bukti Kriptografi & JSON" },
        ].map((item) => (
          <button
            key={item.key}
            type="button"
            onClick={() => setTab(item.key)}
            className={cn(
              "-mb-px min-h-[44px] cursor-pointer border-b-2 px-4 py-3 text-sm font-semibold transition-colors",
              tab === item.key
                ? "border-[#0369A1] text-[#0369A1]"
                : "border-transparent text-[#475569] hover:text-[#0F172A]",
            )}
          >
            {item.label}
          </button>
        ))}
      </div>

      {tab === "citizen" ? (
        <Card className="mt-6">
          <CardHeader title="Ringkasan untuk Masyarakat" />
          <dl className="grid gap-5 p-6 sm:grid-cols-2">
            <KeyValue label="Status Pencatatan">
              {d.status === "COMMITTED" ? "Tercatat Permanen di Blok" : "Menunggu Pengesahan Node"}
            </KeyValue>
            <KeyValue label="Nomor Blok">
              {d.block_height !== undefined && d.status === "COMMITTED" ? (
                <Link
                  href={`/explorer/blocks/${d.block_height}`}
                  className="font-mono font-bold text-[#0369A1] hover:underline"
                >
                  #{d.block_height}
                </Link>
              ) : (
                "Belum masuk blok"
              )}
            </KeyValue>
            <KeyValue label="Pihak Pencatat">
              <span className="font-semibold">{t.actor}</span>{" "}
              <span className="text-[#475569]">({ACTOR_ROLE_LABEL[t.actor_role] ?? t.actor_role})</span>
            </KeyValue>
            <KeyValue label="Waktu Pengiriman">{formatDateTime(t.timestamp_ms)}</KeyValue>
            {projectId && (
              <KeyValue label="Proyek Terkait" className="sm:col-span-2">
                <Link href={`/projects/${projectId}`} className="font-semibold text-[#0369A1] hover:underline">
                  Buka halaman transparansi proyek →
                </Link>
              </KeyValue>
            )}
          </dl>
        </Card>
      ) : (
        <div className="mt-6 space-y-6">
          {!role && (
            <Alert tone="info" icon={faEyeSlash} title="Perlindungan Privasi Publik">
              Nomor rekening pada payload JSON otomatis dimasking karena Anda belum masuk sebagai Admin atau Auditor.
            </Alert>
          )}
          <Card>
            <CardHeader title="Metadata Kriptografi" icon={faShieldHalved} />
            <dl className="grid gap-5 p-6 sm:grid-cols-2">
              <KeyValue label="Tx Hash" className="sm:col-span-2">
                <Hash value={t.hash} full />
              </KeyValue>
              <KeyValue label="Tipe Teknis">
                <span className="font-mono">{t.type}</span>
              </KeyValue>
              <KeyValue label="Chain ID">
                <span className="font-mono">{t.chain_id}</span>
              </KeyValue>
              <KeyValue label="Signer">
                <span className="font-mono">{t.signer}</span>
              </KeyValue>
              <KeyValue label="Nonce">
                <span className="font-mono text-xs">{t.nonce}</span>
              </KeyValue>
              <KeyValue label="Tanda Tangan Ed25519" className="sm:col-span-2">
                <Hash value={t.signature} full />
              </KeyValue>
            </dl>
          </Card>

          <Card>
            <CardHeader title="Payload JSON Asli" />
            <div className="p-5">
              <JsonView value={t.payload} />
            </div>
          </Card>
        </div>
      )}
    </div>
  );
}
