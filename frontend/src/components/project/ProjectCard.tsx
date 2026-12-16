"use client";

import Link from "next/link";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import { faArrowRight, faBuildingColumns, faLocationDot, faFlagCheckered } from "@fortawesome/free-solid-svg-icons";
import type { Project } from "@/lib/types";
import { formatRupiahCompact, percent } from "@/lib/format";
import { Card } from "@/components/ui/primitives";
import { FrozenBadge } from "@/components/ui/StatusBadge";

export function BudgetBar({ project, showLegend = true }: { project: Project; showLegend?: boolean }) {
  const paidPct = percent(project.paid, project.budget_ceiling);
  const committedPct = percent(project.committed - project.paid, project.budget_ceiling);
  return (
    <div>
      <div className="flex h-2.5 w-full overflow-hidden rounded-full bg-slate-100">
        <div className="h-full bg-emerald-500 transition-all duration-700" style={{ width: `${paidPct}%` }} />
        <div
          className="h-full bg-[repeating-linear-gradient(45deg,var(--color-amber-400)_0_4px,var(--color-amber-300)_4px_8px)] transition-all duration-700"
          style={{ width: `${committedPct}%` }}
        />
      </div>
      {showLegend && (
        <div className="mt-2 flex flex-wrap items-center gap-x-4 gap-y-1 text-xs text-slate-500">
          <span className="inline-flex items-center gap-1.5">
            <span className="h-2 w-2 rounded-full bg-emerald-500" />
            Dibayar {formatRupiahCompact(project.paid)}
          </span>
          <span className="inline-flex items-center gap-1.5">
            <span className="h-2 w-2 rounded-full bg-amber-400" />
            Dalam proses {formatRupiahCompact(project.committed - project.paid)}
          </span>
        </div>
      )}
    </div>
  );
}

export function ProjectCard({ project }: { project: Project }) {
  const paidMilestones = project.milestones.filter((m) => m.active_payment_id).length;
  return (
    <Link href={`/projects/${project.project_id}`} className="group block h-full">
      <Card className="flex h-full flex-col p-5 transition group-hover:-translate-y-0.5 group-hover:border-emerald-200 group-hover:shadow-md group-hover:shadow-emerald-900/5">
        <div className="flex items-start justify-between gap-3">
          <span className="rounded-md bg-slate-100 px-2 py-0.5 font-mono text-xs font-semibold text-slate-600">
            {project.code}
          </span>
          {project.frozen ? (
            <FrozenBadge />
          ) : (
            <span className="text-xs font-medium text-slate-400">TA {project.fiscal_year}</span>
          )}
        </div>
        <h3 className="mt-3 line-clamp-2 text-base font-semibold text-slate-900 group-hover:text-emerald-800">
          {project.name}
        </h3>
        <div className="mt-2 space-y-1 text-sm text-slate-500">
          <p className="flex items-center gap-2 truncate">
            <FontAwesomeIcon icon={faBuildingColumns} className="h-3.5 w-3.5 shrink-0 text-slate-400" />
            <span className="truncate">{project.agency}</span>
          </p>
          <p className="flex items-center gap-2 truncate">
            <FontAwesomeIcon icon={faLocationDot} className="h-3.5 w-3.5 shrink-0 text-slate-400" />
            <span className="truncate">{project.location}</span>
          </p>
        </div>

        <div className="mt-auto pt-5">
          <div className="mb-2 flex items-end justify-between">
            <div>
              <p className="text-xs text-slate-500">Pagu anggaran</p>
              <p className="text-lg font-bold text-slate-900">{formatRupiahCompact(project.budget_ceiling)}</p>
            </div>
            <p className="flex items-center gap-1.5 text-xs font-medium text-slate-500">
              <FontAwesomeIcon icon={faFlagCheckered} className="h-3 w-3" />
              {paidMilestones}/{project.milestones.length} termin
            </p>
          </div>
          <BudgetBar project={project} showLegend={false} />
          <div className="mt-4 flex items-center justify-between text-sm">
            <span className="text-slate-500">
              Terserap{" "}
              <span className="font-semibold text-slate-800">
                {percent(project.committed, project.budget_ceiling).toFixed(0)}%
              </span>
            </span>
            <span className="flex items-center gap-1.5 font-medium text-emerald-700 opacity-0 transition group-hover:opacity-100">
              Detail <FontAwesomeIcon icon={faArrowRight} className="h-3 w-3" />
            </span>
          </div>
        </div>
      </Card>
    </Link>
  );
}
