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
  faEyeSlash,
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
  AUTHORIZED: "border-[#BFDBFE] bg-[#EFF6FF] text-[#1E40AF]",
  PENDING: "border-[#FDE68A] bg-[#FFFBEB] text-[#92400E]",
  UNKNOWN: "border-[#FDE68A] bg-[#FFFBEB] text-[#92400E]",
  PAID: "border-[#A7F3D0] bg-[#ECFDF5] text-[#065F46]",
  FAILED: "border-[#FECACA] bg-[#FEF2F2] text-[#991B1B]",
};

/** Visual pipeline: Diajukan -> Lolos Aturan -> Diproses Bank -> Selesai. */
function Pipeline({ status }: { status: string }) {
  const steps = [
    { key: "SUBMITTED", label: "Masuk Antrean Blok", icon: faPaperPlane },
    { key: "AUTHORIZED", label: "Lolos Pemeriksaan", icon: faShieldHalved },
    { key: "BANK", label: "Diproses Bank", icon: faBuildingColumns },
    {
      key: "DONE",
      label: status === "FAILED" ? "Transfer Gagal" : "Dana Cair",
      icon: status === "FAILED" ? faCircleXmark : faCircleCheck,
    },
  ];
  const reached =
    status === "SUBMITTED" ? 0 : status === "AUTHORIZED" ? 1 : status === "PENDING" || status === "UNKNOWN" ? 2 : 3;
  return (
    <div className="flex items-center">
      {steps.map((s, i) => {
        const done = i <= reached;
        const failed = status === "FAILED" && i === 3;
        return (
          <div key={s.key} className="flex flex-1 items-center last:flex-none">
            <div className="flex flex-col items-center gap-2">
              <span
                className={cn(
                  "flex h-11 w-11 items-center justify-center rounded-full border transition-colors",
                  failed
                    ? "border-[#FECACA] bg-[#991B1B] text-white"
                    : done
                      ? "border-[#065F46] bg-[#065F46] text-white"
                      : "border-[#CBD5E1] bg-[#EEF1F4] text-[#475569]",
                )}
              >
                <FontAwesomeIcon icon={s.icon} className="h-4 w-4" />
              </span>
              <span className={cn("text-center text-xs font-semibold", done ? "text-[#0F172A]" : "text-[#475569]")}>
                {s.label}
              </span>
            </div>
            {i < steps.length - 1 && (
              <div className={cn("mx-2 mb-6 h-0.5 flex-1 rounded", i < reached ? "bg-[#065F46]" : "bg-[#CBD5E1]")} />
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
  const payment = useApi<Payment | PaymentPlaceholder>(`/payments/${id}`, {
    refreshInterval: settled ? undefined : 2000,
  });
  const data = payment.data;
  if (!settled && data && FINAL_PAYMENT_STATUSES.has(data.status)) setSettled(true);
  const projectId = data && "project_id" in data ? data.project_id : undefined;
  const project = useApi<Project>(projectId ? `/projects/${projectId}` : null);

  if (payment.loading && !data) return <LoadingState label="Memuat status pembayaran…" className="py-32" />;
  if (payment.error && !data) {
    return (
      <div className="mx-auto max-w-3xl px-4 py-16">
        <Card>
          <ErrorState error={payment.error} onRetry={payment.refresh} />
        </Card>
      </div>
    );
  }
  if (!data) return null;

  const isFull = "history" in data;
  const final = FINAL_PAYMENT_STATUSES.has(data.status);
  const milestone = isFull ? project.data?.milestones.find((m) => m.milestone_id === data.milestone_id) : undefined;
  const isMasked = isFull && data.beneficiary.account_number.includes("*");

  return (
    <div className="mx-auto max-w-5xl px-4 py-8 sm:px-6 lg:px-8">
      <ButtonLink
        href={projectId ? `/projects/${projectId}` : "/projects"}
        variant="ghost"
        size="sm"
        icon={faArrowLeft}
        className="-ml-2 mb-4"
      >
        {project.data ? project.data.name : "Kembali ke Proyek"}
      </ButtonLink>

      <div className="flex flex-wrap items-start justify-between gap-4">
        <div>
          <p className="flex items-center gap-2 text-sm font-semibold text-[#0369A1]">
            <FontAwesomeIcon icon={faMoneyCheckDollar} className="h-3.5 w-3.5" />
            Pelacak Pencairan &amp; Transfer Bank
          </p>
          <h1 className="font-heading mt-1 text-2xl font-bold tracking-tight text-[#0F172A] tabular-nums sm:text-3xl">
            {isFull ? formatRupiah(data.amount) : PAYMENT_STATUS_LABEL[data.status]}
          </h1>
          {isFull && (
            <p className="mt-1 text-sm text-[#334155]">
              {data.milestone_id}
              {milestone ? ` · ${milestone.name}` : ""} · Faktur{" "}
              <span className="font-mono font-semibold text-[#0F172A]">{data.invoice_number}</span>
            </p>
          )}
        </div>
        <div className="flex items-center gap-3">
          {!final && (
            <span className="inline-flex items-center gap-1.5 text-xs font-medium text-[#475569]">
              <FontAwesomeIcon icon={faRotate} spin className="h-3 w-3 text-[#0369A1]" />
              memantau otomatis
            </span>
          )}
          <PaymentStatusBadge status={data.status} />
        </div>
      </div>

      {data.status === "REJECTED" ? (
        <Alert tone="danger" icon={faBan} title="Pengajuan Ditolak Aturan Sistem (On-Chain)" className="mt-6">
          <p className="mb-3">
            Tercatat permanen di Blok #{data.block_height}. Tidak ada perintah transfer yang dikirim ke bank.
          </p>
          <ReasonList codes={(data as PaymentPlaceholder).reasons ?? []} />
        </Alert>
      ) : (
        <Card className="mt-6 p-6">
          <Pipeline status={data.status} />
          <p className="mt-6 rounded-lg border border-[#CBD5E1] bg-[#F7F6F2] p-3 text-center text-sm text-[#334155]">
            {PAYMENT_STATUS_HINT[data.status]}
          </p>
        </Card>
      )}

      {isFull && (
        <div className="mt-6 grid gap-4 lg:grid-cols-[1fr_1.3fr]">
          <Card>
            <CardHeader title="Rincian Transfer" icon={faMoneyCheckDollar} />
            <dl className="grid grid-cols-2 gap-5 p-5">
              <KeyValue label="Nominal Pencairan">
                <span className="font-mono font-bold tabular-nums">{formatRupiah(data.amount)}</span>
              </KeyValue>
              <KeyValue label="Tahapan">{data.milestone_id}</KeyValue>
              <KeyValue label="Bank Tujuan">{data.beneficiary.bank_code}</KeyValue>
              <KeyValue label="Nomor Rekening">
                <span className="font-mono font-semibold">{data.beneficiary.account_number}</span>
              </KeyValue>
              <KeyValue label="Atas Nama Rekening" className="col-span-2">
                {data.beneficiary.account_name}
              </KeyValue>
              {isMasked && (
                <div className="col-span-2 flex items-start gap-2 rounded-lg border border-[#BFDBFE] bg-[#EFF6FF] p-2.5 text-xs text-[#1E40AF]">
                  <FontAwesomeIcon icon={faEyeSlash} className="mt-0.5 h-3.5 w-3.5 shrink-0" />
                  <span>Sebagian nomor rekening disembunyikan untuk privasi publik.</span>
                </div>
              )}
              <KeyValue label="Referensi Bank" className="col-span-2">
                {data.bank_reference ? <span className="font-mono">{data.bank_reference}</span> : "-"}
              </KeyValue>
              {data.bank_message && (
                <KeyValue label="Pesan Bank" className="col-span-2">
                  {data.bank_message}
                </KeyValue>
              )}
              <KeyValue label="Disahkan di Blok">
                <Link
                  href={`/explorer/blocks/${data.authorized_height}`}
                  className="font-mono font-semibold text-[#0369A1] hover:underline"
                >
                  #{data.authorized_height}
                </Link>
              </KeyValue>
              <KeyValue label="Diperbarui">{formatDateTime(data.updated_at_ms)}</KeyValue>
              <KeyValue label="ID Pembayaran (Tx Hash)" className="col-span-2">
                <Hash value={data.payment_id} href={`/explorer/tx/${data.payment_id}`} />
              </KeyValue>
            </dl>
          </Card>

          <Card>
            <CardHeader
              title="Riwayat Status On-Chain"
              subtitle="Setiap perpindahan status transfer dicatat sebagai bukti permanen."
              icon={faRotate}
            />
            <ol className="space-y-0 p-5">
              {[...data.history].reverse().map((h, i, arr) => (
                <li key={`${h.tx_hash}-${i}`} className="relative flex gap-4 pb-6 last:pb-0">
                  {i < arr.length - 1 && <span className="absolute top-10 bottom-0 left-[19px] w-0.5 bg-[#CBD5E1]" />}
                  <span
                    className={cn(
                      "relative flex h-10 w-10 shrink-0 items-center justify-center rounded-full border",
                      STEP_COLOR[h.status] ?? "border-[#CBD5E1] bg-[#EEF1F4] text-[#334155]",
                    )}
                  >
                    <FontAwesomeIcon icon={STEP_ICON[h.status] ?? faPaperPlane} className="h-4 w-4" />
                  </span>
                  <div className="min-w-0 flex-1 pt-1">
                    <div className="flex flex-wrap items-center gap-2">
                      <p className="font-semibold text-[#0F172A]">{PAYMENT_STATUS_LABEL[h.status] ?? h.status}</p>
                      {h.attempt ? (
                        <span className="rounded border border-[#CBD5E1] bg-[#EEF1F4] px-2 py-0.5 text-xs font-semibold text-[#334155]">
                          percobaan {h.attempt}
                        </span>
                      ) : null}
                      <span className="ml-auto text-xs font-medium text-[#475569] tabular-nums">
                        {formatDateTime(h.at_ms)}
                      </span>
                    </div>
                    {(h.bank_message || h.bank_reference) && (
                      <p className="mt-1 text-sm text-[#334155]">
                        {h.bank_message}
                        {h.bank_reference && (
                          <span className="ml-1.5 font-mono text-xs text-[#475569]">ref {h.bank_reference}</span>
                        )}
                      </p>
                    )}
                    <div className="mt-1 text-xs text-[#475569]">
                      Bukti tx: <Hash value={h.tx_hash} href={`/explorer/tx/${h.tx_hash}`} head={8} tail={6} />
                    </div>
                  </div>
                </li>
              ))}
            </ol>
          </Card>
        </div>
      )}

      {!isFull && data.status === "SUBMITTED" && (
        <Card className="mt-6 p-5 text-sm text-[#334155]">
          Pengajuan <Hash value={data.tx_hash} href={`/explorer/tx/${data.tx_hash}`} /> sedang menunggu masuk blok berikutnya. Halaman ini akan diperbarui otomatis.
        </Card>
      )}
    </div>
  );
}
