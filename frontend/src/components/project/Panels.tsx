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
import { downloadFile, ApiError } from "@/lib/api";
import type { CitizenReport, Milestone, Payment, Project, ProjectDocument } from "@/lib/types";
import { DOC_TYPE_LABEL, REPORT_CATEGORY_LABEL, describeCode } from "@/lib/constants";
import { cn, formatBytes, formatDateTime, formatRupiah } from "@/lib/format";
import { useAuth } from "@/components/providers/AuthProvider";
import { useToast } from "@/components/providers/ToastProvider";
import { Badge, Button, ButtonLink, ProgressBar } from "@/components/ui/primitives";
import { EmptyState, Hash } from "@/components/ui/feedback";
import { PaymentStatusBadge } from "@/components/ui/StatusBadge";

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
              "rounded-2xl border bg-white p-5 transition",
              paid ? "border-emerald-200" : ready ? "border-sky-200" : "border-slate-200",
            )}
          >
            <div className="flex flex-wrap items-start gap-4">
              <span
                className={cn(
                  "flex h-11 w-11 shrink-0 items-center justify-center rounded-xl text-sm font-bold",
                  paid ? "bg-emerald-600 text-white" : "bg-slate-100 text-slate-600",
                )}
              >
                {paid ? <FontAwesomeIcon icon={faCircleCheck} className="h-5 w-5" /> : m.milestone_id}
              </span>
              <div className="min-w-0 flex-1">
                <div className="flex flex-wrap items-center gap-2">
                  <h3 className="font-semibold text-slate-900">{m.name}</h3>
                  {latest && <PaymentStatusBadge status={latest.status} />}
                  {!latest && ready && (
                    <Badge tone="sky" icon={faHandHoldingDollar}>
                      Siap dicairkan
                    </Badge>
                  )}
                </div>
                <p className="mt-0.5 text-sm text-slate-500">
                  Termin ke-{m.seq} · <span className="font-semibold text-slate-800">{formatRupiah(m.amount)}</span>
                </p>
              </div>
              {isAdmin && (
                <div className="flex flex-wrap gap-2">
                  <Button size="sm" variant="secondary" icon={faChartLine} onClick={() => onAction("progress", m)}>
                    Progres
                  </Button>
                  <Button size="sm" variant="secondary" icon={faCloudArrowUp} onClick={() => onAction("upload", m)}>
                    Dokumen
                  </Button>
                  <Button
                    size="sm"
                    variant={ready ? "primary" : "secondary"}
                    icon={faHandHoldingDollar}
                    onClick={() => onAction("disburse", m)}
                  >
                    Cairkan
                  </Button>
                </div>
              )}
            </div>

            <div className="mt-5 grid gap-5 md:grid-cols-[1.4fr_1fr]">
              <div>
                <div className="mb-2 flex items-center justify-between text-sm">
                  <span className="text-slate-600">Progres fisik</span>
                  <span className={cn("font-semibold tabular-nums", progressOk ? "text-emerald-700" : "text-slate-900")}>
                    {m.progress}%{" "}
                    <span className="font-normal text-slate-400">/ syarat {m.required_progress}%</span>
                  </span>
                </div>
                <ProgressBar value={m.progress} marker={m.required_progress} tone={progressOk ? "emerald" : "amber"} />
                {!prevPaid && idx > 0 && (
                  <p className="mt-3 flex items-center gap-2 text-xs text-slate-500">
                    <FontAwesomeIcon icon={faLock} className="h-3 w-3" />
                    Menunggu termin sebelumnya dibayar (R08)
                  </p>
                )}
              </div>
              <div>
                <p className="mb-2 text-sm text-slate-600">Dokumen wajib</p>
                <div className="flex flex-wrap gap-1.5">
                  {m.required_doc_types.length === 0 && <span className="text-xs text-slate-400">Tidak ada</span>}
                  {m.required_doc_types.map((t) => (
                    <span
                      key={t}
                      className={cn(
                        "inline-flex items-center gap-1.5 rounded-full px-2.5 py-1 text-xs font-medium",
                        haveTypes.has(t) ? "bg-emerald-50 text-emerald-700" : "bg-slate-100 text-slate-500",
                      )}
                    >
                      <FontAwesomeIcon icon={haveTypes.has(t) ? faCircleCheck : faTriangleExclamation} className="h-3 w-3" />
                      {DOC_TYPE_LABEL[t] ?? t}
                    </span>
                  ))}
                </div>
              </div>
            </div>

            {latest && (
              <Link
                href={`/payments/${latest.payment_id}`}
                className="mt-4 flex items-center justify-between rounded-xl bg-slate-50 px-4 py-2.5 text-sm transition hover:bg-slate-100"
              >
                <span className="flex items-center gap-2 text-slate-600">
                  <FontAwesomeIcon icon={faMoneyCheckDollar} className="h-3.5 w-3.5" />
                  Invoice <span className="font-mono text-slate-800">{latest.invoice_number}</span>
                  {msPayments.length > 1 && <span className="text-xs text-slate-400">({msPayments.length} percobaan)</span>}
                </span>
                <span className="flex items-center gap-1.5 font-medium text-emerald-700">
                  Detail <FontAwesomeIcon icon={faArrowRight} className="h-3 w-3" />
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
        title="Belum ada dokumen"
        description="Dokumen persyaratan termin (invoice, laporan, foto progres, BAST) akan tampil di sini."
        action={
          onUpload && (
            <Button icon={faCloudArrowUp} onClick={onUpload}>
              Unggah dokumen
            </Button>
          )
        }
      />
    );
  }

  const download = async (d: ProjectDocument) => {
    setDownloading(d.sha256);
    try {
      await downloadFile(`/documents/${d.sha256}`, d.file_name);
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
      <table className="w-full min-w-[760px] text-sm">
        <thead className="text-left text-xs font-semibold tracking-wide text-slate-500 uppercase">
          <tr className="border-b border-slate-100">
            <th className="py-3 pr-4">Dokumen</th>
            <th className="py-3 pr-4">Termin</th>
            <th className="py-3 pr-4">SHA-256</th>
            <th className="py-3 pr-4">Block</th>
            <th className="py-3 pr-4">Terdaftar</th>
            {role && <th className="py-3" />}
          </tr>
        </thead>
        <tbody className="divide-y divide-slate-100">
          {sorted.map((d) => (
            <tr key={d.sha256}>
              <td className="py-3 pr-4">
                <div className="flex items-center gap-3">
                  <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg bg-slate-100 text-slate-500">
                    <FontAwesomeIcon icon={d.mime.startsWith("image/") ? faImage : faFileLines} className="h-4 w-4" />
                  </span>
                  <div className="min-w-0">
                    <p className="max-w-[220px] truncate font-medium text-slate-900">{d.file_name}</p>
                    <p className="text-xs text-slate-500">
                      {DOC_TYPE_LABEL[d.doc_type] ?? d.doc_type} · {formatBytes(d.size_bytes)}
                    </p>
                  </div>
                </div>
              </td>
              <td className="py-3 pr-4">
                <Badge>{d.milestone_id}</Badge>
              </td>
              <td className="py-3 pr-4">
                <Hash value={d.sha256} head={8} tail={6} />
              </td>
              <td className="py-3 pr-4">
                <Link href={`/explorer/blocks/${d.block_height}`} className="font-mono text-emerald-700 hover:underline">
                  #{d.block_height}
                </Link>
              </td>
              <td className="py-3 pr-4 text-xs whitespace-nowrap text-slate-500">{formatDateTime(d.registered_at_ms)}</td>
              {role && (
                <td className="py-3 text-right">
                  <Button
                    size="sm"
                    variant="ghost"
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
        title="Belum ada pembayaran"
        description="Pencairan yang lolos smart contract akan muncul di sini beserta status transfer bank."
      />
    );
  }
  const milestoneName = (id: string) => project.milestones.find((m) => m.milestone_id === id)?.name ?? id;
  return (
    <div className="divide-y divide-slate-100">
      {[...payments]
        .sort((a, b) => b.created_at_ms - a.created_at_ms)
        .map((p) => (
          <Link
            key={p.payment_id}
            href={`/payments/${p.payment_id}`}
            className="group flex flex-wrap items-center gap-4 py-4 transition hover:bg-slate-50/60"
          >
            <span className="flex h-10 w-10 items-center justify-center rounded-xl bg-emerald-50 text-emerald-700">
              <FontAwesomeIcon icon={faMoneyCheckDollar} className="h-4 w-4" />
            </span>
            <div className="min-w-0 flex-1">
              <p className="font-semibold text-slate-900">
                {p.milestone_id} · {milestoneName(p.milestone_id)}
              </p>
              <p className="text-xs text-slate-500">
                <span className="font-mono">{p.invoice_number}</span> · {formatDateTime(p.created_at_ms)}
              </p>
            </div>
            <p className="font-semibold text-slate-900 tabular-nums">{formatRupiah(p.amount)}</p>
            <PaymentStatusBadge status={p.status} />
            <FontAwesomeIcon icon={faArrowRight} className="h-3 w-3 text-slate-300 group-hover:text-emerald-600" />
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

export function ReportsPanel({ reports, projectId }: { reports: CitizenReport[]; projectId: string }) {
  return (
    <div>
      <div className="mb-4 flex justify-end">
        <ButtonLink href={`/report?project=${projectId}`} icon={faBullhorn} size="sm">
          Kirim laporan
        </ButtonLink>
      </div>
      {reports.length === 0 ? (
        <EmptyState
          icon={faBullhorn}
          title="Belum ada laporan warga"
          description="Warga dapat melaporkan kualitas, keterlambatan, atau dugaan penyimpangan tanpa login."
        />
      ) : (
        <ul className="space-y-3">
          {reports.map((r) => (
            <li key={r.report_id ?? r.id} className="rounded-xl border border-slate-200 p-4">
              <div className="flex flex-wrap items-center gap-2">
                <Badge tone={CATEGORY_TONE[r.category] ?? "slate"}>{REPORT_CATEGORY_LABEL[r.category] ?? r.category}</Badge>
                <span className="text-xs text-slate-500">{formatDateTime(r.created_at)}</span>
                {r.photo_sha256 && (
                  <span className="inline-flex items-center gap-1 text-xs text-slate-500">
                    <FontAwesomeIcon icon={faImage} className="h-3 w-3" /> foto terlampir
                  </span>
                )}
              </div>
              <p className="mt-2 text-sm whitespace-pre-line text-slate-800">{r.description}</p>
              <div className="mt-3 flex flex-wrap gap-x-5 gap-y-1 text-xs text-slate-500">
                <span>
                  Content hash <Hash value={r.content_hash} head={8} tail={6} />
                </span>
                {r.tx_hash && (
                  <span>
                    Tx <Hash value={r.tx_hash} href={`/explorer/tx/${r.tx_hash}`} head={8} tail={6} />
                  </span>
                )}
              </div>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
