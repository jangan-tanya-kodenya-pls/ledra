"use client";

import Link from "next/link";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import {
  faArrowRight,
  faBuildingColumns,
  faBullhorn,
  faCircleCheck,
  faLocationDot,
} from "@fortawesome/free-solid-svg-icons";
import type { Project } from "@/lib/types";
import { formatRupiahCompact, percent } from "@/lib/format";
import { Badge, Card, ProgressBar } from "@/components/ui/primitives";
import { FrozenBadge } from "@/components/ui/StatusBadge";

export function BudgetBar({ project, showLegend = true }: { project: Project; showLegend?: boolean }) {
  const paidPct = percent(project.paid, project.budget_ceiling);
  const committedPct = percent(project.committed - project.paid, project.budget_ceiling);
  return (
    <div>
      <div className="flex h-3 w-full overflow-hidden rounded-full bg-[#EEF1F4] border border-[#CBD5E1]">
        <div className="h-full bg-[#065F46] transition-all duration-200" style={{ width: `${paidPct}%` }} />
        <div
          className="h-full bg-[#D97706] transition-all duration-200"
          style={{ width: `${committedPct}%` }}
        />
      </div>
      {showLegend && (
        <div className="mt-2.5 flex flex-wrap items-center gap-x-5 gap-y-1 text-xs font-medium text-[#334155]">
          <span className="inline-flex items-center gap-1.5 tabular-nums">
            <span className="h-2.5 w-2.5 rounded-sm bg-[#065F46]" />
            Dana Sudah Cair: {formatRupiahCompact(project.paid)}
          </span>
          <span className="inline-flex items-center gap-1.5 tabular-nums">
            <span className="h-2.5 w-2.5 rounded-sm bg-[#D97706]" />
            Sedang Dialokasikan: {formatRupiahCompact(project.committed - project.paid)}
          </span>
        </div>
      )}
    </div>
  );
}

export function avgPhysicalProgress(project: Project): number {
  if (!project.milestones.length) return 0;
  const total = project.milestones.reduce((s, m) => s + m.progress, 0);
  return Math.round(total / project.milestones.length);
}

export function ProjectCard({ project }: { project: Project }) {
  const avgProgress = avgPhysicalProgress(project);
  const paidPct = percent(project.paid, project.budget_ceiling);
  const reportTotal = Object.values(project.report_count ?? {}).reduce((s, n) => s + n, 0);

  return (
    <Link
      href={`/projects/${project.project_id}`}
      className="group block h-full cursor-pointer rounded-xl focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[#0F766E]"
    >
      <Card className="flex h-full flex-col p-5 transition-colors duration-150 group-hover:border-[#0F766E]">
        <div className="flex items-start justify-between gap-2">
          <span className="rounded-md border border-[#CBD5E1] bg-[#EEF1F4] px-2.5 py-0.5 font-mono text-xs font-semibold text-[#0A1F3A]">
            {project.code} · TA {project.fiscal_year}
          </span>
          {project.frozen ? (
            <FrozenBadge />
          ) : (
            <Badge tone="emerald" icon={faCircleCheck}>
              Aktif
            </Badge>
          )}
        </div>

        <h3 className="font-heading mt-3 line-clamp-2 text-lg font-bold text-[#0A1F3A] group-hover:text-[#0F766E]">
          {project.name}
        </h3>

        <div className="mt-2 space-y-1 text-sm text-[#475569]">
          <p className="flex items-center gap-2 truncate">
            <FontAwesomeIcon icon={faBuildingColumns} className="h-3.5 w-3.5 shrink-0 text-[#475569]" />
            <span className="truncate">{project.agency}</span>
          </p>
          <p className="flex items-center gap-2 truncate">
            <FontAwesomeIcon icon={faLocationDot} className="h-3.5 w-3.5 shrink-0 text-[#475569]" />
            <span className="truncate">{project.location}</span>
          </p>
        </div>

        <div className="mt-auto space-y-4 border-t border-[#CBD5E1] pt-4">
          <div className="grid grid-cols-2 gap-3">
            <div>
              <p className="text-xs font-medium text-[#475569]">Pagu Anggaran</p>
              <p className="font-heading text-base font-bold text-[#0A1F3A] tabular-nums">
                {formatRupiahCompact(project.budget_ceiling)}
              </p>
            </div>
            <div>
              <p className="text-xs font-medium text-[#475569]">Dana Sudah Cair</p>
              <p className="font-heading text-base font-bold text-[#065F46] tabular-nums">
                {formatRupiahCompact(project.paid)}{" "}
                <span className="text-xs font-semibold text-[#334155]">({paidPct.toFixed(0)}%)</span>
              </p>
            </div>
          </div>

          <div>
            <div className="mb-1.5 flex items-center justify-between text-xs font-semibold text-[#334155]">
              <span>Progres Fisik Rata-rata</span>
              <span className="tabular-nums text-[#0A1F3A]">{avgProgress}%</span>
            </div>
            <ProgressBar value={avgProgress} tone={avgProgress >= 100 ? "emerald" : "sky"} size="sm" />
          </div>

          <div className="flex items-center justify-between border-t border-[#CBD5E1] pt-3 text-sm">
            <span className="inline-flex items-center gap-1.5 text-xs font-semibold text-[#475569] tabular-nums">
              <FontAwesomeIcon icon={faBullhorn} className="h-3.5 w-3.5 text-[#0F766E]" />
              {reportTotal} laporan warga
            </span>
            <span className="inline-flex items-center gap-1.5 text-sm font-semibold text-[#0F766E]">
              Lihat Detail <FontAwesomeIcon icon={faArrowRight} className="h-3 w-3" />
            </span>
          </div>
        </div>
      </Card>
    </Link>
  );
}
