"use client";

import { useCallback, useState } from "react";
import {
  faBriefcase,
  faCircleCheck,
  faCloudArrowUp,
  faHandHoldingDollar,
  faPlus,
  faSnowflake,
} from "@fortawesome/free-solid-svg-icons";
import type { Milestone, Paged, Payment, Project, ProjectDocument } from "@/lib/types";
import { formatRupiah } from "@/lib/format";
import { useApi } from "@/hooks/useApi";
import { RequireRole } from "@/components/ui/RequireRole";
import { Badge, Button, ButtonLink, Card, CardHeader, PageHeader, Select, Skeleton } from "@/components/ui/primitives";
import { Alert, EmptyState, ErrorState } from "@/components/ui/feedback";
import { FrozenBadge } from "@/components/ui/StatusBadge";
import { BudgetBar } from "@/components/project/ProjectCard";
import {
  DocumentsPanel,
  MilestonesPanel,
  PaymentsPanel,
  type MilestoneAction,
} from "@/components/project/Panels";
import {
  DisbursementModal,
  ProgressModal,
  UploadDocumentModal,
} from "@/components/project/ActionModals";

type ModalState =
  | { kind: "progress" | "upload" | "disburse"; milestone: Milestone | null }
  | null;

export function AdminWorkspace() {
  return (
    <RequireRole roles={["ADMIN"]}>
      <AdminInner />
    </RequireRole>
  );
}

function AdminInner() {
  const projects = useApi<Paged<Project>>("/projects", { query: { limit: 100 }, refreshInterval: 8000 });
  const list = projects.data?.items ?? [];
  const [selectedId, setSelectedId] = useState("");
  const activeId = selectedId && list.some((p) => p.project_id === selectedId) ? selectedId : (list[0]?.project_id ?? "");
  const activeProject = list.find((p) => p.project_id === activeId);

  const documents = useApi<ProjectDocument[]>(activeId ? `/projects/${activeId}/documents` : null, {
    refreshInterval: 8000,
  });
  const payments = useApi<Payment[]>(activeId ? `/projects/${activeId}/payments` : null, {
    refreshInterval: 3000,
  });

  const [modal, setModal] = useState<ModalState>(null);
  const close = useCallback(() => setModal(null), []);

  const refreshAll = useCallback(() => {
    void projects.refresh();
    void documents.refresh();
    void payments.refresh();
  }, [projects, documents, payments]);

  const docs = documents.data ?? [];
  const pays = payments.data ?? [];
  const onMilestoneAction = (action: MilestoneAction, m: Milestone) => setModal({ kind: action, milestone: m });

  return (
    <div className="mx-auto max-w-7xl px-4 py-10 sm:px-6 lg:px-8">
      <PageHeader
        icon={faBriefcase}
        title="Workspace Admin Instansi"
        description="Daftarkan proyek baru, unggah dokumen persyaratan tahapan, perbarui progres fisik lapangan, dan ajukan pencairan 3 langkah."
        actions={
          <ButtonLink href="/projects/new" icon={faPlus}>
            Buat Proyek Baru
          </ButtonLink>
        }
      />

      {projects.loading && !projects.data ? (
        <Skeleton className="h-48" />
      ) : projects.error && !projects.data ? (
        <Card>
          <ErrorState error={projects.error} onRetry={projects.refresh} />
        </Card>
      ) : list.length === 0 ? (
        <Card>
          <EmptyState
            icon={faBriefcase}
            title="Belum Ada Proyek Terdaftar"
            description="Mulai dengan mendaftarkan proyek pertama beserta tahapan termin dan rekening kontraktor."
            action={
              <ButtonLink href="/projects/new" icon={faPlus}>
                Buat Proyek Pertama
              </ButtonLink>
            }
          />
        </Card>
      ) : (
        <div className="space-y-6">
          {/* Project selector & quick actions */}
          <Card className="p-5">
            <div className="flex flex-col gap-4 lg:flex-row lg:items-end lg:justify-between">
              <div className="flex-1 max-w-xl">
                <label htmlFor="admin-project-select" className="mb-1.5 block text-sm font-semibold text-[#0A1F3A]">
                  Pilih Proyek yang Dikelola
                </label>
                <Select
                  id="admin-project-select"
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
                <div className="flex flex-wrap gap-2">
                  <Button
                    variant="secondary"
                    icon={faCloudArrowUp}
                    onClick={() => setModal({ kind: "upload", milestone: null })}
                  >
                    Unggah Dokumen
                  </Button>
                  <Button
                    icon={faHandHoldingDollar}
                    onClick={() => setModal({ kind: "disburse", milestone: null })}
                  >
                    Ajukan Pencairan (Wizard 3 Langkah)
                  </Button>
                </div>
              )}
            </div>

            {activeProject && (
              <div className="mt-5 border-t border-[#CBD5E1] pt-5">
                {activeProject.frozen && (
                  <Alert tone="danger" icon={faSnowflake} title="Proyek Sedang Dibekukan Auditor" className="mb-4">
                    {activeProject.freeze_reason || "Proyek dibekukan."} Pengajuan pencairan baru dan pembaruan progres akan ditolak hingga pembekuan dibuka.
                  </Alert>
                )}

                <div className="flex flex-wrap items-center justify-between gap-2 mb-4">
                  <div>
                    <h2 className="font-heading text-lg font-bold text-[#0A1F3A]">{activeProject.name}</h2>
                    <p className="text-sm text-[#475569]">
                      Kontraktor: <span className="font-semibold text-[#0A1F3A]">{activeProject.contractor.name}</span> ·{" "}
                      Rekening penuh:{" "}
                      <span className="font-mono font-semibold text-[#0A1F3A]">
                        {activeProject.contractor.bank_code} / {activeProject.contractor.account_number}
                      </span>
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

                <div className="mb-4 grid gap-4 border-t border-[#CBD5E1] pt-4 sm:grid-cols-4">
                  <div>
                    <p className="text-xs font-medium text-[#475569]">Pagu Anggaran</p>
                    <p className="font-heading font-bold text-[#0A1F3A] tabular-nums">
                      {formatRupiah(activeProject.budget_ceiling)}
                    </p>
                  </div>
                  <div>
                    <p className="text-xs font-medium text-[#475569]">Sudah Dialokasikan</p>
                    <p className="font-heading font-bold text-[#92400E] tabular-nums">
                      {formatRupiah(activeProject.committed)}
                    </p>
                  </div>
                  <div>
                    <p className="text-xs font-medium text-[#475569]">Dana Sudah Cair</p>
                    <p className="font-heading font-bold text-[#065F46] tabular-nums">
                      {formatRupiah(activeProject.paid)}
                    </p>
                  </div>
                  <div>
                    <p className="text-xs font-medium text-[#475569]">Sisa Pagu</p>
                    <p className="font-heading font-bold text-[#0A1F3A] tabular-nums">
                      {formatRupiah(activeProject.remaining)}
                    </p>
                  </div>
                </div>
                <BudgetBar project={activeProject} />
              </div>
            )}
          </Card>

          {activeProject && (
            <>
              <section>
                <h3 className="font-heading mb-3 text-lg font-bold text-[#0A1F3A]">
                  Manajemen Tahapan Termin ({activeProject.milestones.length})
                </h3>
                <MilestonesPanel
                  project={activeProject}
                  documents={docs}
                  payments={pays}
                  onAction={onMilestoneAction}
                />
              </section>

              <div className="grid gap-6 lg:grid-cols-2">
                <Card className="overflow-hidden">
                  <CardHeader
                    title={`Dokumen Terdaftar (${docs.length})`}
                    action={
                      <Button
                        size="sm"
                        variant="secondary"
                        icon={faCloudArrowUp}
                        onClick={() => setModal({ kind: "upload", milestone: null })}
                      >
                        Unggah
                      </Button>
                    }
                  />
                  <DocumentsPanel documents={docs} />
                </Card>

                <Card className="overflow-hidden">
                  <CardHeader title={`Riwayat Pencairan (${pays.length})`} />
                  <PaymentsPanel payments={pays} project={activeProject} />
                </Card>
              </div>

              <ProgressModal
                open={modal?.kind === "progress"}
                onClose={close}
                project={activeProject}
                milestone={modal && "milestone" in modal ? modal.milestone : null}
                documents={docs}
                onDone={refreshAll}
              />
              <UploadDocumentModal
                open={modal?.kind === "upload"}
                onClose={close}
                project={activeProject}
                milestone={modal && "milestone" in modal ? modal.milestone : null}
                documents={docs}
                onDone={refreshAll}
              />
              <DisbursementModal
                open={modal?.kind === "disburse"}
                onClose={close}
                project={activeProject}
                milestone={modal && "milestone" in modal ? modal.milestone : null}
                documents={docs}
                onDone={refreshAll}
              />
            </>
          )}
        </div>
      )}
    </div>
  );
}
