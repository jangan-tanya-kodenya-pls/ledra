"use client";

import { useParams } from "next/navigation";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import {
  faArrowRight,
  faBuildingColumns,
  faCircleCheck,
  faEyeSlash,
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
import { Badge, ButtonLink, Card, ProgressBar } from "@/components/ui/primitives";
import { ErrorState, LoadingState } from "@/components/ui/feedback";
import { PaymentStatusBadge } from "@/components/ui/StatusBadge";
import { BudgetBar } from "@/components/project/ProjectCard";
import { InlineReportForm } from "@/components/project/InlineReportForm";

/** Mobile-first citizen landing page (target of project QR code: /p/:id & /public/projects/:id). */
export function PublicProject() {
  const { id } = useParams<{ id: string }>();
  const summary = useApi<PublicSummary>(`/public/projects/${id}`, { anonymous: true, refreshInterval: 15000 });
  const payments = useApi<Payment[]>(`/projects/${id}/payments`, { anonymous: true });

  if (summary.loading && !summary.data) return <LoadingState label="Memuat ringkasan publik…" className="py-32" />;
  if (summary.error && !summary.data) {
    return (
      <div className="mx-auto max-w-lg px-4 py-16">
        <Card>
          <ErrorState error={summary.error} onRetry={summary.refresh} />
        </Card>
      </div>
    );
  }

  const { project: p, total_reports, recent_reports } = summary.data!;
  const pays = payments.data ?? [];

  return (
    <div className="mx-auto max-w-2xl px-4 py-6 sm:py-10">
      <Card className="overflow-hidden">
        <div className="border-b border-[#CBD5E1] bg-[#0369A1] p-6 text-white">
          <div className="flex flex-wrap items-center justify-between gap-2 text-xs font-semibold text-[#E0F2FE]">
            <span className="inline-flex items-center gap-1.5">
              <FontAwesomeIcon icon={faShieldHalved} className="h-3.5 w-3.5" />
              Ringkasan Resmi Terverifikasi Jaringan
            </span>
            <span className="font-mono">
              {p.code} · TA {p.fiscal_year}
            </span>
          </div>
          <h1 className="font-heading mt-3 text-2xl leading-tight font-bold">{p.name}</h1>
          {p.frozen && (
            <span className="mt-3 inline-flex items-center gap-1.5 rounded-md bg-[#FEF2F2] px-2.5 py-1 text-xs font-semibold text-[#991B1B]">
              <FontAwesomeIcon icon={faSnowflake} className="h-3 w-3" />
              Proyek Sedang Diperiksa / Dibekukan Auditor
            </span>
          )}
        </div>
        <div className="space-y-2.5 p-5 text-sm text-[#334155]">
          <p className="flex items-center gap-2.5">
            <FontAwesomeIcon icon={faBuildingColumns} className="h-3.5 w-3.5 text-[#475569]" />
            <span>{p.agency}</span>
          </p>
          <p className="flex items-center gap-2.5">
            <FontAwesomeIcon icon={faLocationDot} className="h-3.5 w-3.5 text-[#475569]" />
            <span>{p.location}</span>
          </p>
          <p className="flex items-center gap-2.5">
            <FontAwesomeIcon icon={faUserTie} className="h-3.5 w-3.5 text-[#475569]" />
            <span>
              {p.contractor.name} · Rekening{" "}
              <span className="font-mono font-semibold text-[#0F172A]">{p.contractor.account_number}</span>
            </span>
          </p>
          {p.contractor.account_number.includes("*") && (
            <p className="flex items-center gap-2 text-xs text-[#475569]">
              <FontAwesomeIcon icon={faEyeSlash} className="h-3 w-3 shrink-0" />
              Sebagian nomor rekening disembunyikan untuk privasi publik.
            </p>
          )}
        </div>
      </Card>

      {/* 5-Second Financial Summary */}
      <Card className="mt-4 p-5">
        <h2 className="font-heading text-base font-bold text-[#0F172A]">Ringkasan Anggaran Proyek</h2>
        <div className="mt-3 grid grid-cols-2 gap-4">
          <div>
            <p className="text-xs font-medium text-[#475569]">Pagu Anggaran</p>
            <p className="font-heading text-lg font-bold text-[#0F172A] tabular-nums">
              {formatRupiah(p.budget_ceiling)}
            </p>
          </div>
          <div>
            <p className="text-xs font-medium text-[#475569]">Dana Sudah Cair</p>
            <p className="font-heading text-lg font-bold text-[#065F46] tabular-nums">{formatRupiah(p.paid)}</p>
          </div>
          <div>
            <p className="text-xs font-medium text-[#475569]">Sudah Dialokasikan</p>
            <p className="font-heading text-base font-bold text-[#92400E] tabular-nums">{formatRupiah(p.committed)}</p>
          </div>
          <div>
            <p className="text-xs font-medium text-[#475569]">Sisa Pagu</p>
            <p className="font-heading text-base font-bold text-[#0F172A] tabular-nums">{formatRupiah(p.remaining)}</p>
          </div>
        </div>
        <div className="mt-4">
          <BudgetBar project={p} />
        </div>
        <p className="mt-2.5 text-xs text-[#475569] tabular-nums">
          {percent(p.paid, p.budget_ceiling).toFixed(1)}% sudah dibayarkan ke rekening kontraktor.
        </p>
      </Card>

      {/* Milestones */}
      <Card className="mt-4 p-5">
        <h2 className="font-heading text-base font-bold text-[#0F172A]">Tahapan Pembangunan</h2>
        <ol className="mt-4 space-y-4">
          {[...p.milestones]
            .sort((a, b) => a.seq - b.seq)
            .map((m) => {
              const pay = pays.find((x) => x.payment_id === m.active_payment_id);
              return (
                <li key={m.milestone_id} className="border-b border-[#CBD5E1] pb-4 last:border-b-0 last:pb-0">
                  <div className="flex flex-wrap items-center justify-between gap-2 text-sm">
                    <span className="font-semibold text-[#0F172A]">
                      {m.seq}. {m.name}
                    </span>
                    {pay ? (
                      <PaymentStatusBadge status={pay.status} />
                    ) : (
                      <span className="font-mono text-xs font-semibold text-[#334155] tabular-nums">
                        {formatRupiah(m.amount)}
                      </span>
                    )}
                  </div>
                  <ProgressBar
                    value={m.progress}
                    marker={m.required_progress}
                    tone={m.progress >= m.required_progress ? "emerald" : "amber"}
                    size="sm"
                    className="mt-2"
                  />
                  <p className="mt-1.5 text-xs text-[#475569] tabular-nums">
                    Progres fisik {m.progress}% · syarat pencairan {m.required_progress}%
                  </p>
                </li>
              );
            })}
        </ol>
      </Card>

      {/* Citizen Reports List & Inline Form */}
      <Card className="mt-4 p-5">
        <div className="flex items-center justify-between">
          <h2 className="font-heading text-base font-bold text-[#0F172A]">Laporan Pengawasan Warga</h2>
          <Badge tone="slate">{total_reports} laporan</Badge>
        </div>
        {recent_reports.length === 0 ? (
          <p className="mt-3 text-sm text-[#475569]">
            Belum ada laporan warga. Sampaikan temuan Anda langsung lewat formulir di bawah ini.
          </p>
        ) : (
          <ul className="mt-3 space-y-2.5">
            {recent_reports.slice(0, 5).map((r) => (
              <li key={r.id} className="rounded-lg border border-[#CBD5E1] bg-[#F7F6F2] p-3 text-sm">
                <p className="text-xs font-semibold text-[#475569]">
                  {REPORT_CATEGORY_LABEL[r.category] ?? r.category} · {formatDate(r.created_at)}
                </p>
                <p className="mt-1 line-clamp-3 text-[#0F172A]">{r.description}</p>
              </li>
            ))}
          </ul>
        )}

        <div className="mt-5 border-t border-[#CBD5E1] pt-5">
          <h3 className="font-heading mb-3 text-sm font-bold text-[#0F172A]">Kirim Laporan Warga</h3>
          <InlineReportForm projectId={p.project_id} onSubmitted={() => void summary.refresh()} />
        </div>
      </Card>

      <div className="mt-6 grid gap-2.5 sm:grid-cols-2">
        <ButtonLink href="/verify" variant="secondary" icon={faFileCircleCheck}>
          Cek Keaslian Dokumen
        </ButtonLink>
        <ButtonLink href={`/projects/${p.project_id}`} variant="ghost" iconRight={faArrowRight}>
          Buka Halaman Detail Lengkap
        </ButtonLink>
      </div>
      <p className="mt-6 flex items-center justify-center gap-2 text-xs font-medium text-[#475569]">
        <FontAwesomeIcon icon={faCircleCheck} className="h-3.5 w-3.5 text-[#065F46]" />
        Seluruh angka dibaca langsung dari catatan resmi jaringan node
      </p>
    </div>
  );
}
