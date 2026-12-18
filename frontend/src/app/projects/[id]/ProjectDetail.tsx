"use client";

import { useCallback, useState } from "react";
import Link from "next/link";
import { useParams } from "next/navigation";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import {
  faArrowLeft,
  faBuildingColumns,
  faBullhorn,
  faCalendar,
  faCheck,
  faCircleCheck,
  faCloudArrowUp,
  faCopy,
  faCubes,
  faDownload,
  faEyeSlash,
  faFileCircleCheck,
  faFileLines,
  faFlagCheckered,
  faHandHoldingDollar,
  faLocationDot,
  faLockOpen,
  faMoneyCheckDollar,
  faQrcode,
  faShieldHalved,
  faSnowflake,
} from "@fortawesome/free-solid-svg-icons";
import { projectsApi } from "@/lib/api";
import type { Milestone, Payment, Project, ProjectDocument, ProjectReportsResponse, TxLocation } from "@/lib/types";
import { cn, formatDate, formatRupiah, percent } from "@/lib/format";
import { useApi } from "@/hooks/useApi";
import { useAuth } from "@/components/providers/AuthProvider";
import { Badge, Button, ButtonLink, Card, CardHeader, KeyValue, Skeleton } from "@/components/ui/primitives";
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

type Tab = "milestones" | "documents" | "payments" | "reports" | "blockchain";
type ModalState =
  | { kind: "progress" | "upload" | "disburse"; milestone: Milestone | null }
  | { kind: "freeze" | "qr" }
  | null;

function AuditTrail({ projectId }: { projectId: string }) {
  const trail = useApi<TxLocation[]>(`/audit/projects/${projectId}/trail`, { refreshInterval: 5000 });
  if (trail.loading && !trail.data) return <LoadingState label="Memuat jejak transaksi proyek…" />;
  if (trail.error && !trail.data) return <ErrorState error={trail.error} onRetry={trail.refresh} />;
  const items = [...(trail.data ?? [])].sort((a, b) => b.block_height - a.block_height || b.tx_index - a.tx_index);
  if (!items.length) return <EmptyState icon={faCubes} title="Belum Ada Transaksi Tercatat" />;
  return <TxTimeline items={items} />;
}

export function ProjectDetail() {
  const { id } = useParams<{ id: string }>();
  const { role, isAdmin, isAuditor } = useAuth();

  const project = useApi<Project>(`/projects/${id}`, { refreshInterval: 4000 });
  const documents = useApi<ProjectDocument[]>(`/projects/${id}/documents`, { refreshInterval: 8000 });
  const payments = useApi<Payment[]>(`/projects/${id}/payments`, { refreshInterval: 3000 });
  const reports = useApi<ProjectReportsResponse>(`/projects/${id}/reports`, {
    query: { limit: 50 },
    refreshInterval: 10000,
  });

  const [tab, setTab] = useState<Tab>("milestones");
  const [modal, setModal] = useState<ModalState>(null);
  const [copiedLink, setCopiedLink] = useState(false);
  const close = useCallback(() => setModal(null), []);

  const refreshAll = useCallback(() => {
    void project.refresh();
    void documents.refresh();
    void payments.refresh();
    void reports.refresh();
  }, [project, documents, payments, reports]);

  if (project.loading && !project.data) return <LoadingState label="Memuat data proyek…" className="py-32" />;
  if (project.error && !project.data) {
    return (
      <div className="mx-auto max-w-3xl px-4 py-16">
        <Card>
          <ErrorState error={project.error} onRetry={project.refresh} />
        </Card>
        <div className="mt-4 text-center">
          <ButtonLink href="/projects" variant="ghost" icon={faArrowLeft}>
            Kembali ke Daftar Proyek
          </ButtonLink>
        </div>
      </div>
    );
  }

  const p = project.data!;
  const docs = documents.data ?? [];
  const pays = payments.data ?? [];
  const reps = reports.data?.items ?? [];
  const totalReports = Object.values(p.report_count ?? {}).reduce((s, n) => s + n, 0);
  const isMasked = p.contractor.account_number.includes("*");

  const tabs: Array<{ key: Tab; label: string; icon: typeof faFileLines; count?: number }> = [
    { key: "milestones", label: "Tahapan Pekerjaan", icon: faFlagCheckered, count: p.milestones.length },
    { key: "documents", label: "Dokumen Resmi", icon: faFileLines, count: docs.length },
    { key: "payments", label: "Riwayat Pencairan", icon: faMoneyCheckDollar, count: pays.length },
    { key: "reports", label: "Laporan Warga", icon: faBullhorn, count: totalReports },
    { key: "blockchain", label: "Lihat Bukti Blockchain", icon: faShieldHalved },
  ];

  const onMilestoneAction = (action: MilestoneAction, m: Milestone) => setModal({ kind: action, milestone: m });

  const copyPublicUrl = async () => {
    try {
      await navigator.clipboard.writeText(`${window.location.origin}/p/${p.project_id}`);
      setCopiedLink(true);
      window.setTimeout(() => setCopiedLink(false), 1800);
    } catch {}
  };

  return (
    <div className="mx-auto max-w-7xl px-4 py-8 sm:px-6 lg:px-8">
      <ButtonLink href="/projects" variant="ghost" size="sm" icon={faArrowLeft} className="-ml-2 mb-4">
        Daftar Proyek
      </ButtonLink>

      {/* Header */}
      <div className="flex flex-col gap-5 border-b border-[#CBD5E1] pb-6 lg:flex-row lg:items-start lg:justify-between">
        <div className="min-w-0">
          <div className="flex flex-wrap items-center gap-2">
            <span className="rounded-md border border-[#CBD5E1] bg-[#EEF1F4] px-2.5 py-0.5 font-mono text-xs font-semibold text-[#0A1F3A]">
              {p.code}
            </span>
            {p.frozen ? (
              <FrozenBadge />
            ) : (
              <Badge tone="emerald" icon={faCircleCheck}>
                Proyek Aktif
              </Badge>
            )}
          </div>
          <h1 className="font-heading mt-3 text-2xl font-bold tracking-tight text-[#0A1F3A] sm:text-3xl">{p.name}</h1>
          <div className="mt-3 flex flex-wrap gap-x-5 gap-y-2 text-sm text-[#334155]">
            <span className="inline-flex items-center gap-2">
              <FontAwesomeIcon icon={faBuildingColumns} className="h-3.5 w-3.5 text-[#475569]" />
              {p.agency}
            </span>
            <span className="inline-flex items-center gap-2">
              <FontAwesomeIcon icon={faLocationDot} className="h-3.5 w-3.5 text-[#475569]" />
              {p.location}
            </span>
            <span className="inline-flex items-center gap-2">
              <FontAwesomeIcon icon={faCalendar} className="h-3.5 w-3.5 text-[#475569]" />
              TA {p.fiscal_year} · didaftarkan {formatDate(p.created_at_ms)}
            </span>
          </div>
        </div>

        <div className="flex flex-wrap gap-2">
          <Button variant="secondary" icon={faQrcode} onClick={() => setModal({ kind: "qr" })}>
            QR Warga
          </Button>
          {isAuditor && (
            <Button
              variant={p.frozen ? "primary" : "danger"}
              icon={p.frozen ? faLockOpen : faSnowflake}
              onClick={() => setModal({ kind: "freeze" })}
            >
              {p.frozen ? "Buka Pembekuan" : "Bekukan Proyek"}
            </Button>
          )}
          {isAdmin && (
            <>
              <Button variant="secondary" icon={faCloudArrowUp} onClick={() => setModal({ kind: "upload", milestone: null })}>
                Unggah Dokumen
              </Button>
              <Button icon={faHandHoldingDollar} onClick={() => setModal({ kind: "disburse", milestone: null })}>
                Ajukan Pencairan
              </Button>
            </>
          )}
        </div>
      </div>

      {p.frozen && (
        <Alert tone="danger" icon={faSnowflake} title="Proyek Sedang Diperiksa / Dibekukan Auditor" className="mt-6">
          {p.freeze_reason || "Tanpa alasan tercatat."} Pengajuan pencairan baru ditolak dan transfer bank yang tertunda ditahan hingga pembekuan dibuka.
        </Alert>
      )}

      {/* 5-Second Financial Summary + Contractor Info */}
      <div className="mt-6 grid gap-4 lg:grid-cols-[1.6fr_1fr]">
        <Card className="p-6">
          <div className="grid gap-5 sm:grid-cols-2 lg:grid-cols-4">
            <div>
              <p className="text-xs font-semibold tracking-wide text-[#475569] uppercase">Pagu Anggaran</p>
              <p className="font-heading mt-1 text-xl font-bold text-[#0A1F3A] tabular-nums">
                {formatRupiah(p.budget_ceiling)}
              </p>
            </div>
            <div>
              <p className="text-xs font-semibold tracking-wide text-[#475569] uppercase">Sudah Dialokasikan</p>
              <p className="font-heading mt-1 text-xl font-bold text-[#92400E] tabular-nums">
                {formatRupiah(p.committed)}
              </p>
            </div>
            <div>
              <p className="text-xs font-semibold tracking-wide text-[#475569] uppercase">Dana Sudah Cair</p>
              <p className="font-heading mt-1 text-xl font-bold text-[#065F46] tabular-nums">
                {formatRupiah(p.paid)}
              </p>
            </div>
            <div>
              <p className="text-xs font-semibold tracking-wide text-[#475569] uppercase">Sisa Pagu</p>
              <p className="font-heading mt-1 text-xl font-bold text-[#0A1F3A] tabular-nums">
                {formatRupiah(p.remaining)}
              </p>
            </div>
          </div>
          <div className="mt-6">
            <BudgetBar project={p} />
            <p className="mt-2.5 text-xs text-[#475569] tabular-nums">
              {percent(p.paid, p.budget_ceiling).toFixed(1)}% sudah cair ke rekening kontraktor ·{" "}
              {percent(p.committed, p.budget_ceiling).toFixed(1)}% total teralokasi dari pagu.
            </p>
          </div>
        </Card>

        <Card className="p-6">
          <div className="min-w-0">
            <p className="text-xs font-semibold tracking-wide text-[#475569] uppercase">Kontraktor Resmi</p>
            <p className="font-heading mt-0.5 truncate text-lg font-bold text-[#0A1F3A]">{p.contractor.name}</p>
          </div>
          <dl className="mt-5 grid grid-cols-2 gap-4">
            <KeyValue label="Kode Bank">{p.contractor.bank_code}</KeyValue>
            <KeyValue label="Nomor Rekening">
              <span className="font-mono font-semibold">{p.contractor.account_number}</span>
            </KeyValue>
            <KeyValue label="Atas Nama Rekening" className="col-span-2">
              {p.contractor.account_name}
            </KeyValue>
          </dl>
          {isMasked && (
            <p className="mt-4 flex items-start gap-2 rounded-lg border border-[#99F6E4] bg-[#F0FDFA] p-3 text-xs text-[#115E59]">
              <FontAwesomeIcon icon={faEyeSlash} className="mt-0.5 h-3.5 w-3.5 shrink-0" />
              <span>
                Sebagian nomor rekening disembunyikan untuk privasi publik. Masuk sebagai Admin/Auditor untuk melihat nomor penuh.
              </span>
            </p>
          )}
        </Card>
      </div>

      {/* Progressive Disclosure Tabs */}
      <div className="mt-8">
        <div className="scrollbar-thin flex gap-1 overflow-x-auto border-b border-[#CBD5E1]">
          {tabs.map((t) => (
            <button
              key={t.key}
              type="button"
              onClick={() => setTab(t.key)}
              className={cn(
                "-mb-px flex min-h-[44px] cursor-pointer items-center gap-2 border-b-2 px-4 py-3 text-sm font-semibold whitespace-nowrap transition-colors",
                tab === t.key
                  ? "border-[#0F766E] text-[#0F766E]"
                  : "border-transparent text-[#475569] hover:border-[#CBD5E1] hover:text-[#0A1F3A]",
              )}
            >
              <FontAwesomeIcon icon={t.icon} className="h-3.5 w-3.5" />
              {t.label}
              {t.count !== undefined && (
                <span
                  className={cn(
                    "rounded-md px-2 py-0.5 text-xs font-bold tabular-nums",
                    tab === t.key ? "bg-[#F0FDFA] text-[#0F766E]" : "bg-[#EEF1F4] text-[#475569]",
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
            <Card className="overflow-hidden">
              <DocumentsPanel
                documents={docs}
                onUpload={isAdmin ? () => setModal({ kind: "upload", milestone: null }) : undefined}
              />
            </Card>
          )}
          {tab === "payments" && (
            <Card className="overflow-hidden">
              <PaymentsPanel payments={pays} project={p} />
            </Card>
          )}
          {tab === "reports" && (
            <ReportsPanel reports={reps} projectId={p.project_id} onSubmitted={refreshAll} />
          )}
          {tab === "blockchain" && (
            <div className="space-y-6">
              <div className="grid gap-6 lg:grid-cols-[1.2fr_1fr]">
                <Card>
                  <CardHeader
                    icon={faShieldHalved}
                    title="Identitas & Verifikasi Kriptografi Proyek"
                    subtitle="Lapisan bukti kriptografi untuk audit independen."
                  />
                  <dl className="space-y-4 p-5">
                    <KeyValue label="ID Proyek On-Chain">
                      <Hash value={p.project_id} full />
                    </KeyValue>
                    <div className="flex flex-wrap gap-2 pt-2">
                      <ButtonLink href="/verify" variant="secondary" size="sm" icon={faFileCircleCheck}>
                        Uji Sidik Jari Dokumen
                      </ButtonLink>
                      <ButtonLink href="/explorer" variant="secondary" size="sm" icon={faCubes}>
                        Buka Live Explorer
                      </ButtonLink>
                    </div>
                  </dl>
                </Card>

                <Card>
                  <CardHeader icon={faQrcode} title="QR Code Transparansi Papan Proyek" />
                  <div className="flex flex-wrap items-center gap-5 p-5">
                    <div className="rounded-lg border border-[#CBD5E1] bg-white p-2">
                      {/* eslint-disable-next-line @next/next/no-img-element */}
                      <img
                        src={projectsApi.qrUrl(p.project_id)}
                        alt={`QR Code proyek ${p.code}`}
                        width={112}
                        height={112}
                        className="h-28 w-28"
                      />
                    </div>
                    <div className="min-w-0 flex-1 space-y-2.5">
                      <p className="text-xs text-[#475569]">
                        Pindai untuk membuka ringkasan proyek ramah seluler dan mengirim laporan warga.
                      </p>
                      <div className="flex flex-wrap gap-2">
                        <a
                          href={projectsApi.qrUrl(p.project_id)}
                          download={`qr-${p.code}.png`}
                          className="inline-flex min-h-[44px] cursor-pointer items-center gap-2 rounded-lg bg-[#0F766E] px-3.5 text-xs font-semibold text-white hover:bg-[#115E59]"
                        >
                          <FontAwesomeIcon icon={faDownload} className="h-3.5 w-3.5" />
                          Unduh PNG
                        </a>
                        <Button size="sm" variant="secondary" icon={copiedLink ? faCheck : faCopy} onClick={copyPublicUrl}>
                          {copiedLink ? "Tersalin" : "Salin Tautan"}
                        </Button>
                      </div>
                    </div>
                  </div>
                </Card>
              </div>

              {role ? (
                <div>
                  <h3 className="font-heading mb-4 text-lg font-bold text-[#0A1F3A]">
                    Audit Trail Lengkap Proyek (Unmasked)
                  </h3>
                  <AuditTrail projectId={p.project_id} />
                </div>
              ) : (
                <Alert tone="info" icon={faShieldHalved} title="Audit Trail Lengkap Khusus Petugas">
                  Audit trail penuh tanpa masking nomor rekening tersedia saat Anda masuk sebagai Admin atau Auditor. Warga tetap dapat memantau setiap blok dan transaksi proyek ini di{" "}
                  <Link href="/explorer" className="font-semibold underline">
                    Live Explorer
                  </Link>
                  .
                </Alert>
              )}
            </div>
          )}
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
