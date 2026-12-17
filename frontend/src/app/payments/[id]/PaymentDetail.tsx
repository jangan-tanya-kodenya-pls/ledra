"use client";

import { useState } from "react";
import Link from "next/link";
import { useParams } from "next/navigation";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import {
  faArrowLeft,
  faBan,
  faBuildingColumns,
  faCircleCheck,
  faCircleQuestion,
  faCircleXmark,
  faHourglassHalf,
  faMoneyCheckDollar,
  faPaperPlane,
  faRotate,
  faShieldHalved,
} from "@fortawesome/free-solid-svg-icons";
import type { IconDefinition } from "@fortawesome/fontawesome-svg-core";
import type { Payment, PaymentPlaceholder, Project } from "@/lib/types";
import { FINAL_PAYMENT_STATUSES, PAYMENT_STATUS_HINT, PAYMENT_STATUS_LABEL } from "@/lib/constants";
import { cn, formatDateTime, formatRupiah } from "@/lib/format";
import { useApi } from "@/hooks/useApi";
import { ButtonLink, Card, CardHeader, KeyValue } from "@/components/ui/primitives";
import { Alert, ErrorState, Hash, LoadingState, ReasonList } from "@/components/ui/feedback";
import { PaymentStatusBadge } from "@/components/ui/StatusBadge";

const STEP_ICON: Record<string, IconDefinition> = {
  AUTHORIZED: faShieldHalved,
  PENDING: faHourglassHalf,
  UNKNOWN: faCircleQuestion,
  PAID: faCircleCheck,
  FAILED: faCircleXmark,
};

const STEP_COLOR: Record<string, string> = {
  AUTHORIZED: "bg-sky-100 text-sky-700",
  PENDING: "bg-amber-100 text-amber-700",
  UNKNOWN: "bg-violet-100 text-violet-700",
  PAID: "bg-emerald-600 text-white",
  FAILED: "bg-rose-600 text-white",
};

/** Visual pipeline: Diajukan → Diotorisasi → Bank → Dibayar. */
function Pipeline({ status }: { status: string }) {
  const steps = [
    { key: "SUBMITTED", label: "Diajukan", icon: faPaperPlane },
    { key: "AUTHORIZED", label: "Lolos smart contract", icon: faShieldHalved },
    { key: "BANK", label: "Diproses bank", icon: faBuildingColumns },
    { key: "DONE", label: status === "FAILED" ? "Gagal" : "Dibayar", icon: status === "FAILED" ? faCircleXmark : faCircleCheck },
  ];
  const reached =
    status === "SUBMITTED" ? 0 : status === "AUTHORIZED" ? 1 : status === "PENDING" || status === "UNKNOWN" ? 2 : 3;
  return (
    <div className="flex items-center">
      {steps.map((s, i) => {
        const done = i <= reached;
        const current = i === reached && !FINAL_PAYMENT_STATUSES.has(status);
        const failed = status === "FAILED" && i === 3;
        return (
          <div key={s.key} className="flex flex-1 items-center last:flex-none">
            <div className="flex flex-col items-center gap-2">
              <span
                className={cn(
                  "relative flex h-11 w-11 items-center justify-center rounded-full transition",
                  failed ? "bg-rose-600 text-white" : done ? "bg-emerald-600 text-white" : "bg-slate-100 text-slate-400",
                )}
              >
                {current && <span className="absolute inset-0 animate-ping rounded-full bg-emerald-400 opacity-40" />}
                <FontAwesomeIcon icon={s.icon} className="relative h-4 w-4" />
              </span>
              <span className={cn("text-center text-xs font-medium", done ? "text-slate-900" : "text-slate-400")}>
                {s.label}
              </span>
            </div>
            {i < steps.length - 1 && (
              <div className={cn("mx-2 mb-6 h-0.5 flex-1 rounded", i < reached ? "bg-emerald-500" : "bg-slate-200")} />
            )}
          </div>
        );
      })}
    </div>
  );
}

export function PaymentDetail() {
  const { id } = useParams<{ id: string }>();
  const [settled, setSettled] = useState(false);
  // Poll until the payment reaches a final status (PAID / FAILED / REJECTED).
  const payment = useApi<Payment | PaymentPlaceholder>(`/payments/${id}`, {
    refreshInterval: settled ? undefined : 2000,
  });
  const data = payment.data;
  if (!settled && data && FINAL_PAYMENT_STATUSES.has(data.status)) setSettled(true);
  const projectId = data && "project_id" in data ? data.project_id : undefined;
  const project = useApi<Project>(projectId ? `/projects/${projectId}` : null);

  if (payment.loading && !data) return <LoadingState label="Memuat pembayaran…" className="py-32" />;
  if (payment.error && !data)
    return (
      <div className="mx-auto max-w-3xl px-4 py-16">
        <Card>
          <ErrorState error={payment.error} onRetry={payment.refresh} />
        </Card>
      </div>
    );
  if (!data) return null;

  const isFull = "history" in data;
  const final = FINAL_PAYMENT_STATUSES.has(data.status);
  const milestone = isFull ? project.data?.milestones.find((m) => m.milestone_id === data.milestone_id) : undefined;

  return (
    <div className="mx-auto max-w-5xl px-4 py-8 sm:px-6 lg:px-8">
      <ButtonLink
        href={projectId ? `/projects/${projectId}` : "/projects"}
        variant="ghost"
        size="sm"
        icon={faArrowLeft}
        className="mb-4 -ml-2"
      >
        {project.data ? project.data.name : "Kembali"}
      </ButtonLink>

      <div className="flex flex-wrap items-start justify-between gap-4">
        <div>
          <p className="flex items-center gap-2 text-sm font-medium text-emerald-700">
            <FontAwesomeIcon icon={faMoneyCheckDollar} className="h-3.5 w-3.5" />
            Pembayaran
          </p>
          <h1 className="mt-1 text-2xl font-bold tracking-tight text-slate-900 sm:text-3xl">
            {isFull ? formatRupiah(data.amount) : PAYMENT_STATUS_LABEL[data.status]}
          </h1>
          {isFull && (
            <p className="mt-1 text-sm text-slate-600">
              {data.milestone_id}
              {milestone ? ` · ${milestone.name}` : ""} · invoice <span className="font-mono">{data.invoice_number}</span>
            </p>
          )}
        </div>
        <div className="flex items-center gap-3">
          {!final && (
            <span className="inline-flex items-center gap-1.5 text-xs text-slate-500">
              <FontAwesomeIcon icon={faRotate} spin className="h-3 w-3" />
              memantau otomatis
            </span>
          )}
          <PaymentStatusBadge status={data.status} />
        </div>
      </div>

      {data.status === "REJECTED" ? (
        <Alert tone="danger" icon={faBan} title="Pengajuan ditolak smart contract" className="mt-6">
          <p className="mb-3">
            Tercatat di block #{data.block_height}. Tidak ada transfer yang dikirim ke bank.
          </p>
          <ReasonList codes={(data as PaymentPlaceholder).reasons ?? []} />
        </Alert>
      ) : (
        <Card className="mt-6 p-6">
          <Pipeline status={data.status} />
          <p className="mt-6 rounded-xl bg-slate-50 p-3 text-center text-sm text-slate-600">
            {PAYMENT_STATUS_HINT[data.status]}
          </p>
        </Card>
      )}

      {isFull && (
        <div className="mt-6 grid gap-4 lg:grid-cols-[1fr_1.3fr]">
          <Card>
            <CardHeader title="Rincian" icon={faMoneyCheckDollar} />
            <dl className="grid grid-cols-2 gap-5 p-5">
              <KeyValue label="Nominal">{formatRupiah(data.amount)}</KeyValue>
              <KeyValue label="Termin">{data.milestone_id}</KeyValue>
              <KeyValue label="Bank tujuan">{data.beneficiary.bank_code}</KeyValue>
              <KeyValue label="Rekening">
                <span className="font-mono">{data.beneficiary.account_number}</span>
              </KeyValue>
              <KeyValue label="Atas nama" className="col-span-2">
                {data.beneficiary.account_name}
              </KeyValue>
              <KeyValue label="Referensi bank" className="col-span-2">
                {data.bank_reference ? <span className="font-mono">{data.bank_reference}</span> : "-"}
              </KeyValue>
              {data.bank_message && (
                <KeyValue label="Pesan bank" className="col-span-2">
                  {data.bank_message}
                </KeyValue>
              )}
              <KeyValue label="Diotorisasi di block">
                <Link href={`/explorer/blocks/${data.authorized_height}`} className="font-mono text-emerald-700 hover:underline">
                  #{data.authorized_height}
                </Link>
              </KeyValue>
              <KeyValue label="Diperbarui">{formatDateTime(data.updated_at_ms)}</KeyValue>
              <KeyValue label="Payment ID (tx pengajuan)" className="col-span-2">
                <Hash value={data.payment_id} href={`/explorer/tx/${data.payment_id}`} />
              </KeyValue>
            </dl>
          </Card>

          <Card>
            <CardHeader
              title="Riwayat status on-chain"
              subtitle="Setiap transisi dicatat sebagai transaksi PAYMENT_STATUS_RECORDED."
              icon={faRotate}
            />
            <ol className="space-y-0 p-5">
              {[...data.history].reverse().map((h, i, arr) => (
                <li key={`${h.tx_hash}-${i}`} className="relative flex gap-4 pb-6 last:pb-0">
                  {i < arr.length - 1 && <span className="absolute top-10 bottom-0 left-[19px] w-0.5 bg-slate-100" />}
                  <span
                    className={cn(
                      "relative flex h-10 w-10 shrink-0 items-center justify-center rounded-full",
                      STEP_COLOR[h.status] ?? "bg-slate-100 text-slate-600",
                    )}
                  >
                    <FontAwesomeIcon icon={STEP_ICON[h.status] ?? faPaperPlane} className="h-4 w-4" />
                  </span>
                  <div className="min-w-0 flex-1 pt-1">
                    <div className="flex flex-wrap items-center gap-2">
                      <p className="font-semibold text-slate-900">{PAYMENT_STATUS_LABEL[h.status] ?? h.status}</p>
                      {h.attempt ? (
                        <span className="rounded bg-slate-100 px-1.5 py-px text-[11px] font-medium text-slate-600">
                          percobaan {h.attempt}
                        </span>
                      ) : null}
                      <span className="ml-auto text-xs text-slate-500">{formatDateTime(h.at_ms)}</span>
                    </div>
                    {(h.bank_message || h.bank_reference) && (
                      <p className="mt-0.5 text-sm text-slate-600">
                        {h.bank_message}
                        {h.bank_reference && <span className="ml-1 font-mono text-xs text-slate-500">ref {h.bank_reference}</span>}
                      </p>
                    )}
                    <div className="mt-1 text-xs text-slate-500">
                      tx <Hash value={h.tx_hash} href={`/explorer/tx/${h.tx_hash}`} head={8} tail={6} />
                    </div>
                  </div>
                </li>
              ))}
            </ol>
          </Card>
        </div>
      )}

      {!isFull && data.status === "SUBMITTED" && (
        <Card className="mt-6 p-5 text-sm text-slate-600">
          Tx pengajuan <Hash value={data.tx_hash} href={`/explorer/tx/${data.tx_hash}`} /> masih di mempool. Halaman ini
          akan diperbarui otomatis.
        </Card>
      )}
    </div>
  );
}
