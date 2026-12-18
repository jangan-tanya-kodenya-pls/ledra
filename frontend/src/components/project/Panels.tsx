"use client";

import { useState } from "react";
import Link from "next/link";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import {
  faArrowRight,
  faBullhorn,
  faChartLine,
  faCircleCheck,
  faCloudArrowUp,
  faDownload,
  faFileLines,
  faHandHoldingDollar,
  faImage,
  faLock,
  faMoneyCheckDollar,
  faTriangleExclamation,
} from "@fortawesome/free-solid-svg-icons";
import { ApiError, documentsApi } from "@/lib/api";
import type { CitizenReport, Milestone, Payment, Project, ProjectDocument } from "@/lib/types";
import { DOC_TYPE_LABEL, REPORT_CATEGORY_LABEL, describeCode } from "@/lib/constants";
import { cn, formatBytes, formatDateTime, formatRupiah } from "@/lib/format";
import { useAuth } from "@/components/providers/AuthProvider";
import { useToast } from "@/components/providers/ToastProvider";
import { Badge, Button, Card, ProgressBar } from "@/components/ui/primitives";
import { EmptyState, Hash } from "@/components/ui/feedback";
import { PaymentStatusBadge } from "@/components/ui/StatusBadge";
import { InlineReportForm } from "./InlineReportForm";

/* -------------------------------- Milestones ------------------------------- */

export type MilestoneAction = "progress" | "upload" | "disburse";

export function MilestonesPanel({
  project,
  documents,
  payments,
  onAction,
}: {
  project: Project;
  documents: ProjectDocument[];
  payments: Payment[];
  onAction: (action: MilestoneAction, milestone: Milestone) => void;
}) {
  const { isAdmin } = useAuth();
  const sorted = [...project.milestones].sort((a, b) => a.seq - b.seq);

  return (
    <ol className="relative space-y-4">
      {sorted.map((m, idx) => {
        const docs = documents.filter((d) => d.milestone_id === m.milestone_id);
        const haveTypes = new Set(docs.map((d) => d.doc_type));
        const msPayments = payments
          .filter((p) => p.milestone_id === m.milestone_id)
          .sort((a, b) => b.created_at_ms - a.created_at_ms);
        const active = m.active_payment_id ? payments.find((p) => p.payment_id === m.active_payment_id) : undefined;
        const latest = active ?? msPayments[0];
        const progressOk = m.progress >= m.required_progress;
        const docsOk = m.required_doc_types.every((t) => haveTypes.has(t));
        const prevPaid = sorted
          .slice(0, idx)
          .every((pm) => payments.some((p) => p.milestone_id === pm.milestone_id && p.status === "PAID"));
        const paid = latest?.status === "PAID";
        const ready = progressOk && docsOk && prevPaid && !m.active_payment_id && !project.frozen;

        return (
          <li
            key={m.milestone_id}
            className={cn(
              "rounded-xl border bg-white p-5",
              paid ? "border-[#A7F3D0]" : ready ? "border-[#99F6E4]" : "border-[#CBD5E1]",
            )}
          >
            <div className="flex flex-wrap items-start gap-4">
              <span
                className={cn(
                  "flex h-11 w-11 shrink-0 items-center justify-center rounded-lg font-mono text-sm font-bold",
                  paid ? "bg-[#065F46] text-white" : "border border-[#CBD5E1] bg-[#EEF1F4] text-[#0A1F3A]",
                )}
              >
                {paid ? <FontAwesomeIcon icon={faCircleCheck} className="h-5 w-5" /> : m.milestone_id}
              </span>
              <div className="min-w-0 flex-1">
                <div className="flex flex-wrap items-center gap-2">
                  <h3 className="font-heading text-base font-bold text-[#0A1F3A]">{m.name}</h3>
                  {latest && <PaymentStatusBadge status={latest.status} />}
                  {!latest && ready && (
                    <Badge tone="sky" icon={faHandHoldingDollar}>
                      Siap Diajukan Pencairan
                    </Badge>
                  )}
                </div>
                <p className="mt-1 text-sm text-[#475569]">
                  Tahap ke-{m.seq} · Anggaran Tahap:{" "}
                  <span className="font-mono font-bold text-[#0A1F3A] tabular-nums">{formatRupiah(m.amount)}</span>
                </p>
              </div>
              {isAdmin && (
                <div className="flex flex-wrap gap-2">
                  <Button size="sm" variant="secondary" icon={faChartLine} onClick={() => onAction("progress", m)}>
                    Update Progres
                  </Button>
                  <Button size="sm" variant="secondary" icon={faCloudArrowUp} onClick={() => onAction("upload", m)}>
                    Unggah Berkas
                  </Button>
                  <Button
                    size="sm"
                    variant={ready ? "primary" : "secondary"}
                    icon={faHandHoldingDollar}
                    onClick={() => onAction("disburse", m)}
                  >
                    Ajukan Pencairan
                  </Button>
                </div>
              )}
            </div>

            <div className="mt-5 grid gap-5 md:grid-cols-[1.4fr_1fr]">
              <div>
                <div className="mb-2 flex items-center justify-between text-sm">
                  <span className="font-medium text-[#334155]">Progres Fisik Lapangan</span>
                  <span className={cn("font-bold tabular-nums", progressOk ? "text-[#065F46]" : "text-[#0A1F3A]")}>
                    {m.progress}%{" "}
                    <span className="font-normal text-[#475569]">/ syarat minimum {m.required_progress}%</span>
                  </span>
                </div>
                <ProgressBar value={m.progress} marker={m.required_progress} tone={progressOk ? "emerald" : "amber"} />
                {!prevPaid && idx > 0 && (
                  <p className="mt-3 flex items-center gap-2 text-xs font-medium text-[#475569]">
                    <FontAwesomeIcon icon={faLock} className="h-3 w-3" />
                    Menunggu tahapan sebelumnya selesai dibayar (aturan urutan pencairan)
                  </p>
                )}
              </div>
              <div>
                <p className="mb-2 text-sm font-medium text-[#334155]">Kelengkapan Dokumen Wajib</p>
                <div className="flex flex-wrap gap-1.5">
                  {m.required_doc_types.length === 0 && <span className="text-xs text-[#475569]">Tidak ada</span>}
                  {m.required_doc_types.map((t) => {
                    const ok = haveTypes.has(t);
                    return (
                      <span
                        key={t}
                        className={cn(
                          "inline-flex items-center gap-1.5 rounded-md border px-2.5 py-1 text-xs font-semibold",
                          ok
                            ? "border-[#A7F3D0] bg-[#ECFDF5] text-[#065F46]"
                            : "border-[#CBD5E1] bg-[#EEF1F4] text-[#475569]",
                        )}
                      >
                        <FontAwesomeIcon icon={ok ? faCircleCheck : faTriangleExclamation} className="h-3 w-3" />
                        {DOC_TYPE_LABEL[t] ?? t}
                      </span>
                    );
                  })}
                </div>
              </div>
            </div>

            {latest && (
              <Link
                href={`/payments/${latest.payment_id}`}
                className="mt-4 flex min-h-[44px] cursor-pointer items-center justify-between rounded-lg border border-[#CBD5E1] bg-[#F7F6F2] px-4 py-2.5 text-sm transition-colors hover:border-[#0F766E] hover:bg-[#F0FDFA]"
              >
                <span className="flex items-center gap-2 text-[#334155]">
                  <FontAwesomeIcon icon={faMoneyCheckDollar} className="h-3.5 w-3.5 text-[#0F766E]" />
                  Faktur <span className="font-mono font-semibold text-[#0A1F3A]">{latest.invoice_number}</span>
                  {msPayments.length > 1 && (
                    <span className="text-xs text-[#475569]">({msPayments.length} percobaan)</span>
                  )}
                </span>
                <span className="flex items-center gap-1.5 font-semibold text-[#0F766E]">
                  Pantau Pembayaran <FontAwesomeIcon icon={faArrowRight} className="h-3 w-3" />
                </span>
              </Link>
            )}
          </li>
        );
      })}
    </ol>
  );
}

/* --------------------------------- Documents -------------------------------- */

export function DocumentsPanel({
  documents,
  onUpload,
}: {
  documents: ProjectDocument[];
  onUpload?: () => void;
}) {
  const { role } = useAuth();
  const { toast } = useToast();
  const [downloading, setDownloading] = useState<string | null>(null);

  if (documents.length === 0) {
    return (
      <EmptyState
        icon={faFileLines}
        title="Belum Ada Dokumen Terdaftar"
        description="Dokumen persyaratan tahapan (faktur, laporan kemajuan, foto lapangan, BAST) akan tampil di sini."
        action={
          onUpload && (
            <Button icon={faCloudArrowUp} onClick={onUpload}>
              Unggah Dokumen
            </Button>
          )
        }
      />
    );
  }

  const download = async (d: ProjectDocument) => {
    setDownloading(d.sha256);
    try {
      await documentsApi.download(d.sha256, d.file_name);
    } catch (e) {
      toast("error", "Unduhan gagal", e instanceof ApiError ? describeCode(e.code) : String(e));
    } finally {
      setDownloading(null);
    }
  };

  const sorted = [...documents].sort(
    (a, b) => a.milestone_id.localeCompare(b.milestone_id) || a.registered_at_ms - b.registered_at_ms,
  );

  return (
    <div className="scrollbar-thin overflow-x-auto">
      <table className="w-full min-w-[760px] text-left text-sm">
        <thead className="border-b border-[#CBD5E1] bg-[#EEF1F4] text-xs font-semibold tracking-wide text-[#334155] uppercase">
          <tr>
            <th className="px-4 py-3">Dokumen</th>
            <th className="px-4 py-3">Tahap</th>
            <th className="px-4 py-3">Sidik Jari (SHA-256)</th>
            <th className="px-4 py-3">Blok</th>
            <th className="px-4 py-3">Terdaftar</th>
            {role && <th className="px-4 py-3 text-right">Berkas Asli</th>}
          </tr>
        </thead>
        <tbody className="divide-y divide-[#CBD5E1]">
          {sorted.map((d) => (
            <tr key={d.sha256} className="hover:bg-[#EEF1F4]/40">
              <td className="px-4 py-3.5">
                <div className="flex items-center gap-3">
                  <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg border border-[#CBD5E1] bg-[#EEF1F4] text-[#334155]">
                    <FontAwesomeIcon icon={d.mime.startsWith("image/") ? faImage : faFileLines} className="h-4 w-4" />
                  </span>
                  <div className="min-w-0">
                    <p className="max-w-[220px] truncate font-semibold text-[#0A1F3A]">{d.file_name}</p>
                    <p className="text-xs text-[#475569]">
                      {DOC_TYPE_LABEL[d.doc_type] ?? d.doc_type} · {formatBytes(d.size_bytes)}
                    </p>
                  </div>
                </div>
              </td>
              <td className="px-4 py-3.5">
                <Badge>{d.milestone_id}</Badge>
              </td>
              <td className="px-4 py-3.5">
                <Hash value={d.sha256} head={8} tail={6} />
              </td>
              <td className="px-4 py-3.5">
                <Link
                  href={`/explorer/blocks/${d.block_height}`}
                  className="font-mono font-semibold text-[#0F766E] hover:underline"
                >
                  #{d.block_height}
                </Link>
              </td>
              <td className="px-4 py-3.5 text-xs whitespace-nowrap text-[#475569] tabular-nums">
                {formatDateTime(d.registered_at_ms)}
              </td>
              {role && (
                <td className="px-4 py-3.5 text-right">
                  <Button
                    size="sm"
                    variant="secondary"
                    icon={faDownload}
                    loading={downloading === d.sha256}
                    onClick={() => download(d)}
                  >
                    Unduh
                  </Button>
                </td>
              )}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

/* --------------------------------- Payments --------------------------------- */

export function PaymentsPanel({ payments, project }: { payments: Payment[]; project: Project }) {
  if (payments.length === 0) {
    return (
      <EmptyState
        icon={faMoneyCheckDollar}
        title="Belum Ada Pencairan Dana"
        description="Pengajuan pencairan yang lolos pemeriksaan sistem akan muncul di sini beserta status transfer bank."
      />
    );
  }
  const milestoneName = (id: string) => project.milestones.find((m) => m.milestone_id === id)?.name ?? id;
  return (
    <div className="divide-y divide-[#CBD5E1]">
      {[...payments]
        .sort((a, b) => b.created_at_ms - a.created_at_ms)
        .map((p) => (
          <Link
            key={p.payment_id}
            href={`/payments/${p.payment_id}`}
            className="group flex min-h-[64px] cursor-pointer flex-wrap items-center gap-4 px-5 py-4 transition-colors hover:bg-[#F0FDFA]/60"
          >
            <span className="flex h-10 w-10 shrink-0 items-center justify-center rounded-lg border border-[#99F6E4] bg-[#F0FDFA] text-[#0F766E]">
              <FontAwesomeIcon icon={faMoneyCheckDollar} className="h-4 w-4" />
            </span>
            <div className="min-w-0 flex-1">
              <p className="font-heading font-semibold text-[#0A1F3A]">
                {p.milestone_id} · {milestoneName(p.milestone_id)}
              </p>
              <p className="text-xs text-[#475569] tabular-nums">
                <span className="font-mono font-medium text-[#334155]">{p.invoice_number}</span> ·{" "}
                {formatDateTime(p.created_at_ms)}
              </p>
            </div>
            <p className="font-mono font-bold text-[#0A1F3A] tabular-nums">{formatRupiah(p.amount)}</p>
            <PaymentStatusBadge status={p.status} />
            <FontAwesomeIcon icon={faArrowRight} className="h-3.5 w-3.5 text-[#475569] group-hover:text-[#0F766E]" />
          </Link>
        ))}
    </div>
  );
}

/* ---------------------------------- Reports --------------------------------- */

const CATEGORY_TONE: Record<string, "amber" | "sky" | "rose" | "slate"> = {
  QUALITY: "amber",
  DELAY: "sky",
  FRAUD: "rose",
  OTHER: "slate",
};

export function ReportsPanel({
  reports,
  projectId,
  onSubmitted,
}: {
  reports: CitizenReport[];
  projectId: string;
  onSubmitted?: () => void;
}) {
  return (
    <div className="grid gap-6 lg:grid-cols-[1.15fr_1fr]">
      <div>
        <h3 className="font-heading mb-3 text-base font-bold text-[#0A1F3A]">
          Daftar Laporan Masyarakat ({reports.length})
        </h3>
        {reports.length === 0 ? (
          <Card>
            <EmptyState
              icon={faBullhorn}
              title="Belum Ada Laporan Warga"
              description="Warga dapat melaporkan kualitas pekerjaan, keterlambatan, atau dugaan penyimpangan tanpa perlu masuk akun."
            />
          </Card>
        ) : (
          <ul className="space-y-3">
            {reports.map((r) => (
              <li key={r.report_id ?? r.id} className="rounded-xl border border-[#CBD5E1] bg-white p-4">
                <div className="flex flex-wrap items-center gap-2">
                  <Badge tone={CATEGORY_TONE[r.category] ?? "slate"}>
                    {REPORT_CATEGORY_LABEL[r.category] ?? r.category}
                  </Badge>
                  <span className="text-xs font-medium text-[#475569] tabular-nums">
                    {formatDateTime(r.created_at)}
                  </span>
                  {r.photo_sha256 && (
                    <span className="inline-flex items-center gap-1 text-xs font-medium text-[#334155]">
                      <FontAwesomeIcon icon={faImage} className="h-3 w-3 text-[#0F766E]" /> foto terlampir
                    </span>
                  )}
                </div>
                <p className="mt-2.5 text-sm whitespace-pre-line text-[#0A1F3A]">{r.description}</p>
                <div className="mt-3 flex flex-wrap gap-x-5 gap-y-1 border-t border-[#CBD5E1] pt-2.5 text-xs text-[#475569]">
                  <span>
                    Sidik jari isi: <Hash value={r.content_hash} head={8} tail={6} />
                  </span>
                  {r.tx_hash && (
                    <span>
                      Bukti di jaringan: <Hash value={r.tx_hash} href={`/explorer/tx/${r.tx_hash}`} head={8} tail={6} />
                    </span>
                  )}
                </div>
              </li>
            ))}
          </ul>
        )}
      </div>

      <Card className="self-start p-5">
        <h3 className="font-heading text-base font-bold text-[#0A1F3A]">Kirim Laporan Pengawasan Warga</h3>
        <p className="mt-1 mb-4 text-sm text-[#475569]">
          Tanpa login. Sidik jari laporan dan foto dicatat permanen agar tidak dapat dihapus atau diubah.
        </p>
        <InlineReportForm projectId={projectId} onSubmitted={onSubmitted} />
      </Card>
    </div>
  );
}
