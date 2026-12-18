"use client";

import { useCallback, useState } from "react";
import {
  faBan,
  faCircleCheck,
  faClockRotateLeft,
  faFileLines,
  faLockOpen,
  faShieldHalved,
  faSnowflake,
} from "@fortawesome/free-solid-svg-icons";
import type { Paged, Project, ProjectDocument, TxLocation } from "@/lib/types";
import { formatRupiah } from "@/lib/format";
import { useApi } from "@/hooks/useApi";
import { RequireRole } from "@/components/ui/RequireRole";
import { Badge, Button, Card, CardHeader, PageHeader, Select, Skeleton } from "@/components/ui/primitives";
import { Alert, EmptyState, ErrorState } from "@/components/ui/feedback";
import { FrozenBadge } from "@/components/ui/StatusBadge";
import { DocumentsPanel } from "@/components/project/Panels";
import { FreezeModal } from "@/components/project/ActionModals";
import { TxTimeline } from "@/components/explorer/TxTimeline";

export function AuditorWorkspace() {
  return (
    <RequireRole roles={["AUDITOR"]}>
      <AuditorInner />
    </RequireRole>
  );
}

function AuditorInner() {
  const projects = useApi<Paged<Project>>("/projects", { query: { limit: 100 }, refreshInterval: 8000 });
  const list = projects.data?.items ?? [];
  const [selectedId, setSelectedId] = useState("");
  const activeId = selectedId && list.some((p) => p.project_id === selectedId) ? selectedId : (list[0]?.project_id ?? "");
  const activeProject = list.find((p) => p.project_id === activeId);

  const documents = useApi<ProjectDocument[]>(activeId ? `/projects/${activeId}/documents` : null, {
    refreshInterval: 8000,
  });
  const trail = useApi<TxLocation[]>(activeId ? `/audit/projects/${activeId}/trail` : null, {
    refreshInterval: 5000,
  });
  const rejections = useApi<TxLocation[]>("/audit/rejections", {
    query: { project_id: activeId || undefined },
    refreshInterval: 5000,
  });

  const [freezeOpen, setFreezeOpen] = useState(false);
  const refreshAll = useCallback(() => {
    void projects.refresh();
    void documents.refresh();
    void trail.refresh();
    void rejections.refresh();
  }, [projects, documents, trail, rejections]);

  const trailItems = [...(trail.data ?? [])].sort((a, b) => b.block_height - a.block_height || b.tx_index - a.tx_index);
  const rejectionItems = [...(rejections.data ?? [])].sort(
    (a, b) => b.block_height - a.block_height || b.tx_index - a.tx_index,
  );

  return (
    <div className="mx-auto max-w-7xl px-4 py-10 sm:px-6 lg:px-8">
      <PageHeader
        icon={faShieldHalved}
        title="Workspace Auditor Pengawas"
        description="Periksa audit trail penuh tanpa masking rekening, unduh berkas asli, telusuri penolakan aturan sistem, dan bekukan proyek jika ditemukan anomali."
      />

      {projects.loading && !projects.data ? (
        <Skeleton className="h-48" />
      ) : projects.error && !projects.data ? (
        <Card>
          <ErrorState error={projects.error} onRetry={projects.refresh} />
        </Card>
      ) : list.length === 0 ? (
        <Card>
          <EmptyState icon={faShieldHalved} title="Belum Ada Proyek untuk Diaudit" />
        </Card>
      ) : (
        <div className="space-y-6">
          {/* Project selector + Freeze control */}
          <Card className="p-5">
            <div className="flex flex-col gap-4 lg:flex-row lg:items-end lg:justify-between">
              <div className="flex-1 max-w-xl">
                <label htmlFor="auditor-project-select" className="mb-1.5 block text-sm font-semibold text-[#0A1F3A]">
                  Pilih Proyek yang Diaudit
                </label>
                <Select
                  id="auditor-project-select"
                  value={activeId}
                  onChange={(e) => setSelectedId(e.target.value)}
                >
                  {list.map((p) => (
                    <option key={p.project_id} value={p.project_id}>
                      {p.code} · {p.name} ({p.frozen ? "Dibekukan" : "Aktif"})
                    </option>
                  ))}
                </Select>
              </div>
              {activeProject && (
                <Button
                  variant={activeProject.frozen ? "primary" : "danger"}
                  icon={activeProject.frozen ? faLockOpen : faSnowflake}
                  onClick={() => setFreezeOpen(true)}
                >
                  {activeProject.frozen ? "Buka Pembekuan Proyek" : "Bekukan Proyek"}
                </Button>
              )}
            </div>

            {activeProject && (
              <div className="mt-5 border-t border-[#CBD5E1] pt-5 space-y-4">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div>
                    <h2 className="font-heading text-lg font-bold text-[#0A1F3A]">{activeProject.name}</h2>
                    <p className="text-sm text-[#475569]">
                      Pagu: <span className="font-mono font-bold text-[#0A1F3A]">{formatRupiah(activeProject.budget_ceiling)}</span> ·{" "}
                      Rekening resmi (unmasked):{" "}
                      <span className="font-mono font-semibold text-[#0A1F3A]">
                        {activeProject.contractor.bank_code} / {activeProject.contractor.account_number}
                      </span>{" "}
                      ({activeProject.contractor.account_name})
                    </p>
                  </div>
                  {activeProject.frozen ? (
                    <FrozenBadge />
                  ) : (
                    <Badge tone="emerald" icon={faCircleCheck}>
                      Aktif
                    </Badge>
                  )}
                </div>

                {activeProject.frozen && (
                  <Alert tone="danger" icon={faSnowflake} title="Status Saat Ini: Proyek Dibekukan">
                    Alasan pembekuan: <strong>{activeProject.freeze_reason || "-"}</strong>. Pengajuan pencairan baru ditolak dan transfer tertunda ditahan worker.
                  </Alert>
                )}
              </div>
            )}
          </Card>

          {activeProject && (
            <>
              {/* Original Documents (Downloadable by Auditor) */}
              <Card className="overflow-hidden">
                <CardHeader
                  icon={faFileLines}
                  title={`Berkas Proyek Asli (${documents.data?.length ?? 0})`}
                  subtitle="Unduh berkas asli dari penyimpanan server melalui autentikasi Auditor dan cocokkan dengan hash on-chain."
                />
                <DocumentsPanel documents={documents.data ?? []} />
              </Card>

              <div className="grid gap-6 lg:grid-cols-2">
                {/* Audit Trail */}
                <Card>
                  <CardHeader
                    icon={faClockRotateLeft}
                    title={`Audit Trail Lengkap (${trailItems.length})`}
                    subtitle="Seluruh transaksi proyek (termasuk yang ditolak & perpindahan status bank), tanpa masking rekening."
                  />
                  <div className="p-5">
                    {trail.loading && !trail.data ? (
                      <Skeleton className="h-40" />
                    ) : trail.error && !trail.data ? (
                      <ErrorState error={trail.error} onRetry={trail.refresh} />
                    ) : trailItems.length === 0 ? (
                      <EmptyState icon={faClockRotateLeft} title="Belum Ada Catatan Transaksi" />
                    ) : (
                      <TxTimeline items={trailItems} />
                    )}
                  </div>
                </Card>

                {/* Rejections / Anomalies */}
                <Card>
                  <CardHeader
                    icon={faBan}
                    title={`Anomali & Penolakan Aturan (${rejectionItems.length})`}
                    subtitle="Daftar percobaan transaksi proyek ini yang ditolak oleh aturan smart contract."
                  />
                  <div className="p-5">
                    {rejections.loading && !rejections.data ? (
                      <Skeleton className="h-40" />
                    ) : rejections.error && !rejections.data ? (
                      <ErrorState error={rejections.error} onRetry={rejections.refresh} />
                    ) : rejectionItems.length === 0 ? (
                      <EmptyState
                        icon={faCircleCheck}
                        title="Tidak Ada Penolakan pada Proyek Ini"
                        description="Semua pengajuan di proyek ini memenuhi aturan smart contract."
                      />
                    ) : (
                      <TxTimeline items={rejectionItems} />
                    )}
                  </div>
                </Card>
              </div>

              <FreezeModal
                open={freezeOpen}
                onClose={() => setFreezeOpen(false)}
                project={activeProject}
                onDone={refreshAll}
              />
            </>
          )}
        </div>
      )}
    </div>
  );
}
