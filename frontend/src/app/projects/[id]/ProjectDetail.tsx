"use client";

import { useCallback, useState } from "react";
import { useParams } from "next/navigation";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import {
  faArrowLeft,
  faBuildingColumns,
  faBullhorn,
  faCalendar,
  faClockRotateLeft,
  faCloudArrowUp,
  faFileLines,
  faFlagCheckered,
  faHandHoldingDollar,
  faLocationDot,
  faLockOpen,
  faMoneyCheckDollar,
  faQrcode,
  faSnowflake,
  faUserTie,
  faEyeSlash,
} from "@fortawesome/free-solid-svg-icons";
import type { Milestone, Payment, Project, ProjectDocument, ProjectReportsResponse, TxLocation } from "@/lib/types";
import { cn, formatDate, formatRupiah, percent } from "@/lib/format";
import { useApi } from "@/hooks/useApi";
import { useAuth } from "@/components/providers/AuthProvider";
import { Button, ButtonLink, Card, KeyValue, Skeleton } from "@/components/ui/primitives";
import { Alert, EmptyState, ErrorState, Hash, LoadingState } from "@/components/ui/feedback";
import { FrozenBadge } from "@/components/ui/StatusBadge";
import { BudgetBar } from "@/components/project/ProjectCard";
import {
  DocumentsPanel,
  MilestonesPanel,
  PaymentsPanel,
  ReportsPanel,
  type MilestoneAction,
} from "@/components/project/Panels";
import {
  DisbursementModal,
  FreezeModal,
  ProgressModal,
  QrModal,
  UploadDocumentModal,
} from "@/components/project/ActionModals";
import { TxTimeline } from "@/components/explorer/TxTimeline";

type Tab = "milestones" | "documents" | "payments" | "reports" | "audit";
type ModalState =
  | { kind: "progress" | "upload" | "disburse"; milestone: Milestone | null }
  | { kind: "freeze" | "qr" }
  | null;

function AuditTrail({ projectId }: { projectId: string }) {
  const trail = useApi<TxLocation[]>(`/audit/projects/${projectId}/trail`, { refreshInterval: 5000 });
  if (trail.loading && !trail.data) return <LoadingState />;
  if (trail.error && !trail.data) return <ErrorState error={trail.error} onRetry={trail.refresh} />;
  const items = [...(trail.data ?? [])].sort((a, b) => b.block_height - a.block_height || b.tx_index - a.tx_index);
  if (!items.length) return <EmptyState icon={faClockRotateLeft} title="Belum ada transaksi" />;
  return <TxTimeline items={items} />;
}

export function ProjectDetail() {
  const { id } = useParams<{ id: string }>();
  const { role, isAdmin, isAuditor } = useAuth();

  const project = useApi<Project>(`/projects/${id}`, { refreshInterval: 4000 });
  const documents = useApi<ProjectDocument[]>(`/projects/${id}/documents`, { refreshInterval: 8000 });
  const payments = useApi<Payment[]>(`/projects/${id}/payments`, { refreshInterval: 3000 });
  const reports = useApi<ProjectReportsResponse>(`/projects/${id}/reports`, { query: { limit: 50 }, refreshInterval: 10000 });

  const [tab, setTab] = useState<Tab>("milestones");
  const [modal, setModal] = useState<ModalState>(null);
  const close = useCallback(() => setModal(null), []);

  const refreshAll = useCallback(() => {
    void project.refresh();
    void documents.refresh();
    void payments.refresh();
  }, [project, documents, payments]);

  if (project.loading && !project.data) return <LoadingState label="Memuat proyek…" className="py-32" />;
  if (project.error && !project.data) {
    return (
      <div className="mx-auto max-w-3xl px-4 py-16">
        <Card>
          <ErrorState error={project.error} onRetry={project.refresh} />
        </Card>
        <div className="mt-4 text-center">
          <ButtonLink href="/projects" variant="ghost" icon={faArrowLeft}>
            Kembali ke daftar proyek
          </ButtonLink>
        </div>
      </div>
    );
  }

  const p = project.data!;
  const docs = documents.data ?? [];
  const pays = payments.data ?? [];
  const reps = reports.data?.items ?? [];
  const totalReports = Object.values(p.report_count).reduce((s, n) => s + n, 0);

  const tabs: Array<{ key: Tab; label: string; icon: typeof faFileLines; count?: number; hidden?: boolean }> = [
    { key: "milestones", label: "Termin", icon: faFlagCheckered, count: p.milestones.length },
    { key: "documents", label: "Dokumen", icon: faFileLines, count: docs.length },
    { key: "payments", label: "Pembayaran", icon: faMoneyCheckDollar, count: pays.length },
    { key: "reports", label: "Laporan Warga", icon: faBullhorn, count: totalReports },
    { key: "audit", label: "Audit Trail", icon: faClockRotateLeft, hidden: !role },
  ];

  const onMilestoneAction = (action: MilestoneAction, m: Milestone) => setModal({ kind: action, milestone: m });
  const masked = !role;

  return (
    <div className="mx-auto max-w-7xl px-4 py-8 sm:px-6 lg:px-8">
      <ButtonLink href="/projects" variant="ghost" size="sm" icon={faArrowLeft} className="mb-4 -ml-2">
        Daftar proyek
      </ButtonLink>

      {/* Header */}
      <div className="flex flex-col gap-5 lg:flex-row lg:items-start lg:justify-between">
        <div className="min-w-0">
          <div className="flex flex-wrap items-center gap-2">
            <span className="rounded-md bg-slate-900 px-2 py-0.5 font-mono text-xs font-semibold text-white">{p.code}</span>
            {p.frozen ? <FrozenBadge /> : <span className="text-xs font-semibold text-emerald-700">● Aktif</span>}
          </div>
          <h1 className="mt-3 text-2xl font-bold tracking-tight text-slate-900 sm:text-3xl">{p.name}</h1>
          <div className="mt-3 flex flex-wrap gap-x-5 gap-y-2 text-sm text-slate-600">
            <span className="inline-flex items-center gap-2">
              <FontAwesomeIcon icon={faBuildingColumns} className="h-3.5 w-3.5 text-slate-400" />
              {p.agency}
            </span>
            <span className="inline-flex items-center gap-2">
              <FontAwesomeIcon icon={faLocationDot} className="h-3.5 w-3.5 text-slate-400" />
              {p.location}
            </span>
            <span className="inline-flex items-center gap-2">
              <FontAwesomeIcon icon={faCalendar} className="h-3.5 w-3.5 text-slate-400" />
              TA {p.fiscal_year} · dicatat {formatDate(p.created_at_ms)}
            </span>
          </div>
        </div>
        <div className="flex flex-wrap gap-2">
          <Button variant="secondary" icon={faQrcode} onClick={() => setModal({ kind: "qr" })}>
            QR Publik
          </Button>
          {isAuditor && (
            <Button
              variant={p.frozen ? "primary" : "danger"}
              icon={p.frozen ? faLockOpen : faSnowflake}
              onClick={() => setModal({ kind: "freeze" })}
            >
              {p.frozen ? "Buka pembekuan" : "Bekukan"}
            </Button>
          )}
          {isAdmin && (
            <>
              <Button variant="secondary" icon={faCloudArrowUp} onClick={() => setModal({ kind: "upload", milestone: null })}>
                Unggah dokumen
              </Button>
              <Button icon={faHandHoldingDollar} onClick={() => setModal({ kind: "disburse", milestone: null })}>
                Ajukan pencairan
              </Button>
            </>
          )}
        </div>
      </div>

      {p.frozen && (
        <Alert tone="info" icon={faSnowflake} title="Proyek sedang dibekukan auditor" className="mt-6">
          {p.freeze_reason || "Tanpa alasan tercatat."} Seluruh pengajuan pencairan akan ditolak hingga pembekuan dibuka.
        </Alert>
      )}

      {/* Budget + contractor */}
      <div className="mt-8 grid gap-4 lg:grid-cols-[1.6fr_1fr]">
        <Card className="p-6">
          <div className="grid gap-6 sm:grid-cols-3">
            <div className="sm:col-span-3">
              <p className="text-sm text-slate-500">Pagu anggaran</p>
              <p className="mt-1 text-2xl font-bold text-slate-900 tabular-nums">{formatRupiah(p.budget_ceiling)}</p>
            </div>
            <div>
              <p className="text-sm text-slate-500">Dibayar</p>
              <p className="mt-1 text-lg font-semibold text-emerald-700 tabular-nums">{formatRupiah(p.paid)}</p>
            </div>
            <div>
              <p className="text-sm text-slate-500">Dalam proses</p>
              <p className="mt-1 text-lg font-semibold text-amber-600 tabular-nums">{formatRupiah(p.committed - p.paid)}</p>
            </div>
            <div>
              <p className="text-sm text-slate-500">Sisa pagu</p>
              <p className="mt-1 text-lg font-semibold text-slate-900 tabular-nums">{formatRupiah(p.remaining)}</p>
            </div>
          </div>
          <div className="mt-6">
            <BudgetBar project={p} />
            <p className="mt-3 text-xs text-slate-500">
              {percent(p.committed, p.budget_ceiling).toFixed(1)}% pagu telah dikomitmenkan. Nilai{" "}
              <span className="font-mono">committed</span> naik saat pencairan diotorisasi dan kembali turun bila transfer
              gagal.
            </p>
          </div>
        </Card>
        <Card className="p-6">
          <div className="flex items-center gap-3">
            <span className="flex h-10 w-10 items-center justify-center rounded-xl bg-slate-100 text-slate-600">
              <FontAwesomeIcon icon={faUserTie} className="h-4 w-4" />
            </span>
            <div className="min-w-0">
              <p className="text-xs text-slate-500">Kontraktor</p>
              <p className="truncate font-semibold text-slate-900">{p.contractor.name}</p>
            </div>
          </div>
          <dl className="mt-5 grid grid-cols-2 gap-4">
            <KeyValue label="Kode bank">{p.contractor.bank_code}</KeyValue>
            <KeyValue label="No. rekening">
              <span className="font-mono">{p.contractor.account_number}</span>
            </KeyValue>
            <KeyValue label="Atas nama" className="col-span-2">
              {p.contractor.account_name}
            </KeyValue>
          </dl>
          {masked && (
            <p className="mt-4 flex items-center gap-2 text-xs text-slate-500">
              <FontAwesomeIcon icon={faEyeSlash} className="h-3 w-3" />
              Nomor rekening dimasking untuk publik.
            </p>
          )}
          <div className="mt-4 border-t border-slate-100 pt-3 text-xs text-slate-500">
            Project ID <Hash value={p.project_id} head={8} tail={6} />
          </div>
        </Card>
      </div>

      {/* Tabs */}
      <div className="mt-8">
        <div className="scrollbar-thin flex gap-1 overflow-x-auto border-b border-slate-200">
          {tabs
            .filter((t) => !t.hidden)
            .map((t) => (
              <button
                key={t.key}
                type="button"
                onClick={() => setTab(t.key)}
                className={cn(
                  "-mb-px flex items-center gap-2 border-b-2 px-4 py-3 text-sm font-medium whitespace-nowrap transition",
                  tab === t.key
                    ? "border-emerald-600 text-emerald-800"
                    : "border-transparent text-slate-500 hover:border-slate-300 hover:text-slate-800",
                )}
              >
                <FontAwesomeIcon icon={t.icon} className="h-3.5 w-3.5" />
                {t.label}
                {t.count !== undefined && (
                  <span
                    className={cn(
                      "rounded-full px-1.5 py-px text-[11px] font-semibold",
                      tab === t.key ? "bg-emerald-100 text-emerald-800" : "bg-slate-100 text-slate-500",
                    )}
                  >
                    {t.count}
                  </span>
                )}
              </button>
            ))}
        </div>

        <div className="pt-6">
          {tab === "milestones" &&
            (payments.loading && !payments.data ? (
              <Skeleton className="h-64" />
            ) : (
              <MilestonesPanel project={p} documents={docs} payments={pays} onAction={onMilestoneAction} />
            ))}
          {tab === "documents" && (
            <Card className="px-5">
              <DocumentsPanel
                documents={docs}
                onUpload={isAdmin ? () => setModal({ kind: "upload", milestone: null }) : undefined}
              />
            </Card>
          )}
          {tab === "payments" && (
            <Card className="px-5">
              <PaymentsPanel payments={pays} project={p} />
            </Card>
          )}
          {tab === "reports" && <ReportsPanel reports={reps} projectId={p.project_id} />}
          {tab === "audit" && role && <AuditTrail projectId={p.project_id} />}
        </div>
      </div>

      {/* Modals */}
      <ProgressModal
        open={modal?.kind === "progress"}
        onClose={close}
        project={p}
        milestone={modal && "milestone" in modal ? modal.milestone : null}
        documents={docs}
        onDone={refreshAll}
      />
      <UploadDocumentModal
        open={modal?.kind === "upload"}
        onClose={close}
        project={p}
        milestone={modal && "milestone" in modal ? modal.milestone : null}
        documents={docs}
        onDone={refreshAll}
      />
      <DisbursementModal
        open={modal?.kind === "disburse"}
        onClose={close}
        project={p}
        milestone={modal && "milestone" in modal ? modal.milestone : null}
        documents={docs}
        onDone={refreshAll}
      />
      <FreezeModal open={modal?.kind === "freeze"} onClose={close} project={p} onDone={refreshAll} />
      <QrModal open={modal?.kind === "qr"} onClose={close} project={p} />
    </div>
  );
}
