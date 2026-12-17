"use client";

import { useParams } from "next/navigation";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import {
  faArrowRight,
  faBuildingColumns,
  faBullhorn,
  faCircleCheck,
  faFileCircleCheck,
  faLocationDot,
  faShieldHalved,
  faSnowflake,
  faUserTie,
} from "@fortawesome/free-solid-svg-icons";
import type { Payment, PublicSummary } from "@/lib/types";
import { REPORT_CATEGORY_LABEL } from "@/lib/constants";
import { formatDate, formatRupiah, percent } from "@/lib/format";
import { useApi } from "@/hooks/useApi";
import { ButtonLink, Card, ProgressBar } from "@/components/ui/primitives";
import { ErrorState, LoadingState } from "@/components/ui/feedback";
import { PaymentStatusBadge } from "@/components/ui/StatusBadge";
import { BudgetBar } from "@/components/project/ProjectCard";

/** Mobile-first citizen landing page (target of the project QR code). */
export function PublicProject() {
  const { id } = useParams<{ id: string }>();
  const summary = useApi<PublicSummary>(`/public/projects/${id}`, { anonymous: true, refreshInterval: 15000 });
  const payments = useApi<Payment[]>(`/projects/${id}/payments`, { anonymous: true });

  if (summary.loading && !summary.data) return <LoadingState className="py-32" />;
  if (summary.error && !summary.data)
    return (
      <div className="mx-auto max-w-lg px-4 py-16">
        <Card>
          <ErrorState error={summary.error} onRetry={summary.refresh} />
        </Card>
      </div>
    );

  const { project: p, total_reports, recent_reports } = summary.data!;
  const pays = payments.data ?? [];

  return (
    <div className="mx-auto max-w-lg px-4 py-6">
      <Card className="overflow-hidden">
        <div className="relative bg-gradient-to-br from-emerald-600 to-teal-700 p-6 text-white">
          <div className="bg-grid absolute inset-0 opacity-20 invert" />
          <div className="relative">
            <div className="flex items-center gap-2 text-xs font-semibold text-emerald-100">
              <FontAwesomeIcon icon={faShieldHalved} className="h-3 w-3" />
              Data terverifikasi blockchain
            </div>
            <h1 className="mt-3 text-2xl leading-tight font-bold">{p.name}</h1>
            <p className="mt-1 font-mono text-xs text-emerald-100">
              {p.code} · TA {p.fiscal_year}
            </p>
            {p.frozen && (
              <span className="mt-3 inline-flex items-center gap-1.5 rounded-full bg-white/20 px-2.5 py-1 text-xs font-semibold">
                <FontAwesomeIcon icon={faSnowflake} className="h-3 w-3" />
                Sedang dibekukan auditor
              </span>
            )}
          </div>
        </div>
        <div className="space-y-2 p-5 text-sm text-slate-600">
          <p className="flex items-center gap-2.5">
            <FontAwesomeIcon icon={faBuildingColumns} className="h-3.5 w-3.5 text-slate-400" />
            {p.agency}
          </p>
          <p className="flex items-center gap-2.5">
            <FontAwesomeIcon icon={faLocationDot} className="h-3.5 w-3.5 text-slate-400" />
            {p.location}
          </p>
          <p className="flex items-center gap-2.5">
            <FontAwesomeIcon icon={faUserTie} className="h-3.5 w-3.5 text-slate-400" />
            {p.contractor.name}
          </p>
        </div>
      </Card>

      <Card className="mt-4 p-5">
        <p className="text-sm text-slate-500">Pagu anggaran</p>
        <p className="text-2xl font-bold text-slate-900">{formatRupiah(p.budget_ceiling)}</p>
        <div className="mt-4">
          <BudgetBar project={p} />
        </div>
        <p className="mt-3 text-xs text-slate-500">
          {percent(p.paid, p.budget_ceiling).toFixed(1)}% sudah dibayarkan ke kontraktor.
        </p>
      </Card>

      <Card className="mt-4 p-5">
        <p className="font-semibold text-slate-900">Tahapan pekerjaan</p>
        <ol className="mt-4 space-y-4">
          {[...p.milestones]
            .sort((a, b) => a.seq - b.seq)
            .map((m) => {
              const pay = pays.find((x) => x.payment_id === m.active_payment_id);
              return (
                <li key={m.milestone_id}>
                  <div className="flex items-center justify-between gap-2 text-sm">
                    <span className="font-medium text-slate-800">
                      {m.seq}. {m.name}
                    </span>
                    {pay ? (
                      <PaymentStatusBadge status={pay.status} />
                    ) : (
                      <span className="text-xs text-slate-400">{formatRupiah(m.amount)}</span>
                    )}
                  </div>
                  <ProgressBar
                    value={m.progress}
                    marker={m.required_progress}
                    tone={m.progress >= m.required_progress ? "emerald" : "amber"}
                    size="sm"
                    className="mt-2"
                  />
                  <p className="mt-1 text-xs text-slate-500">
                    Progres {m.progress}% · syarat pencairan {m.required_progress}%
                  </p>
                </li>
              );
            })}
        </ol>
      </Card>

      <Card className="mt-4 p-5">
        <div className="flex items-center justify-between">
          <p className="font-semibold text-slate-900">Laporan warga</p>
          <span className="text-sm text-slate-500">{total_reports} laporan</span>
        </div>
        {recent_reports.length === 0 ? (
          <p className="mt-3 text-sm text-slate-500">Belum ada laporan. Jadilah yang pertama memantau proyek ini.</p>
        ) : (
          <ul className="mt-3 space-y-3">
            {recent_reports.slice(0, 5).map((r) => (
              <li key={r.id ?? r.report_id} className="rounded-xl bg-slate-50 p-3 text-sm">
                <p className="text-xs font-semibold text-slate-500">
                  {REPORT_CATEGORY_LABEL[r.category] ?? r.category} · {formatDate(r.created_at)}
                </p>
                <p className="mt-1 line-clamp-3 text-slate-700">{r.description}</p>
              </li>
            ))}
          </ul>
        )}
      </Card>

      <div className="mt-6 grid gap-2">
        <ButtonLink href={`/report?project=${p.project_id}`} size="lg" icon={faBullhorn}>
          Laporkan kondisi proyek
        </ButtonLink>
        <ButtonLink href="/verify" size="lg" variant="secondary" icon={faFileCircleCheck}>
          Verifikasi dokumen
        </ButtonLink>
        <ButtonLink href={`/projects/${p.project_id}`} variant="ghost" iconRight={faArrowRight}>
          Detail lengkap proyek
        </ButtonLink>
      </div>
      <p className="mt-6 flex items-center justify-center gap-2 text-xs text-slate-500">
        <FontAwesomeIcon icon={faCircleCheck} className="h-3 w-3 text-emerald-600" />
        Semua angka dibaca langsung dari ledger blockchain
      </p>
    </div>
  );
}
