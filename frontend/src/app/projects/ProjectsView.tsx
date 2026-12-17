"use client";

import { useMemo, useState } from "react";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import { faFolderTree, faMagnifyingGlass, faPlus, faTableCells, faList } from "@fortawesome/free-solid-svg-icons";
import Link from "next/link";
import type { Paged, Project } from "@/lib/types";
import { cn, formatRupiah, percent } from "@/lib/format";
import { useApi } from "@/hooks/useApi";
import { useAuth } from "@/components/providers/AuthProvider";
import { ButtonLink, Card, Input, PageHeader, Select, Skeleton } from "@/components/ui/primitives";
import { EmptyState, ErrorState } from "@/components/ui/feedback";
import { FrozenBadge } from "@/components/ui/StatusBadge";
import { BudgetBar, ProjectCard } from "@/components/project/ProjectCard";

type Filter = "all" | "active" | "frozen";
type Sort = "newest" | "budget" | "absorbed";

export function ProjectsView() {
  const { isAdmin } = useAuth();
  const { data, error, loading, refresh } = useApi<Paged<Project>>("/projects", {
    query: { limit: 100 },
    refreshInterval: 10000,
  });
  const [q, setQ] = useState("");
  const [filter, setFilter] = useState<Filter>("all");
  const [sort, setSort] = useState<Sort>("newest");
  const [year, setYear] = useState("");
  const [view, setView] = useState<"grid" | "table">("grid");

  const items = data?.items;
  const years = useMemo(
    () => Array.from(new Set((items ?? []).map((p) => p.fiscal_year))).sort((a, b) => b - a),
    [items],
  );

  const filtered = useMemo(() => {
    const term = q.trim().toLowerCase();
    return (items ?? [])
      .filter((p) => (filter === "all" ? true : filter === "frozen" ? p.frozen : !p.frozen))
      .filter((p) => (year ? String(p.fiscal_year) === year : true))
      .filter((p) =>
        term
          ? [p.name, p.code, p.agency, p.location, p.contractor.name].some((s) => s.toLowerCase().includes(term))
          : true,
      )
      .sort((a, b) => {
        if (sort === "budget") return b.budget_ceiling - a.budget_ceiling;
        if (sort === "absorbed")
          return percent(b.committed, b.budget_ceiling) - percent(a.committed, a.budget_ceiling);
        return b.created_at_ms - a.created_at_ms;
      });
  }, [items, q, filter, sort, year]);

  return (
    <div className="mx-auto max-w-7xl px-4 py-10 sm:px-6 lg:px-8">
      <PageHeader
        icon={faFolderTree}
        title="Daftar Proyek"
        description="Seluruh proyek yang tercatat di blockchain beserta pagu, serapan, dan status pencairannya."
        actions={
          isAdmin && (
            <ButtonLink href="/projects/new" icon={faPlus}>
              Proyek Baru
            </ButtonLink>
          )
        }
      />

      <Card className="mb-6 flex flex-col gap-3 p-3 lg:flex-row lg:items-center">
        <div className="relative flex-1">
          <FontAwesomeIcon
            icon={faMagnifyingGlass}
            className="absolute top-1/2 left-3 h-3.5 w-3.5 -translate-y-1/2 text-slate-400"
          />
          <Input
            placeholder="Cari nama, kode, instansi, lokasi, atau kontraktor…"
            value={q}
            onChange={(e) => setQ(e.target.value)}
            className="pl-9"
          />
        </div>
        <div className="flex flex-wrap gap-2">
          <div className="flex rounded-lg bg-slate-100 p-1">
            {(
              [
                ["all", "Semua"],
                ["active", "Aktif"],
                ["frozen", "Dibekukan"],
              ] as const
            ).map(([k, label]) => (
              <button
                key={k}
                type="button"
                onClick={() => setFilter(k)}
                className={cn(
                  "rounded-md px-3 py-1.5 text-sm font-medium transition",
                  filter === k ? "bg-white text-slate-900 shadow-sm" : "text-slate-500 hover:text-slate-800",
                )}
              >
                {label}
              </button>
            ))}
          </div>
          <Select value={year} onChange={(e) => setYear(e.target.value)} className="w-auto">
            <option value="">Semua tahun</option>
            {years.map((y) => (
              <option key={y} value={y}>
                TA {y}
              </option>
            ))}
          </Select>
          <Select value={sort} onChange={(e) => setSort(e.target.value as Sort)} className="w-auto">
            <option value="newest">Terbaru</option>
            <option value="budget">Pagu terbesar</option>
            <option value="absorbed">Serapan tertinggi</option>
          </Select>
          <div className="flex rounded-lg bg-slate-100 p-1">
            {(
              [
                ["grid", faTableCells],
                ["table", faList],
              ] as const
            ).map(([k, icon]) => (
              <button
                key={k}
                type="button"
                onClick={() => setView(k)}
                aria-label={k === "grid" ? "Tampilan kartu" : "Tampilan tabel"}
                className={cn(
                  "rounded-md px-2.5 py-1.5 transition",
                  view === k ? "bg-white text-slate-900 shadow-sm" : "text-slate-500 hover:text-slate-800",
                )}
              >
                <FontAwesomeIcon icon={icon} className="h-3.5 w-3.5" />
              </button>
            ))}
          </div>
        </div>
      </Card>

      {loading && !data ? (
        <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
          {Array.from({ length: 6 }, (_, i) => (
            <Skeleton key={i} className="h-64" />
          ))}
        </div>
      ) : error && !data ? (
        <Card>
          <ErrorState error={error} onRetry={refresh} />
        </Card>
      ) : filtered.length === 0 ? (
        <Card>
          <EmptyState
            title={items?.length ? "Tidak ada proyek yang cocok" : "Belum ada proyek"}
            description={items?.length ? "Ubah kata kunci atau filter pencarian." : "Proyek baru akan tampil di sini."}
            action={
              isAdmin && !items?.length ? (
                <ButtonLink href="/projects/new" icon={faPlus}>
                  Buat proyek pertama
                </ButtonLink>
              ) : undefined
            }
          />
        </Card>
      ) : view === "grid" ? (
        <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
          {filtered.map((p) => (
            <ProjectCard key={p.project_id} project={p} />
          ))}
        </div>
      ) : (
        <Card className="overflow-hidden">
          <div className="scrollbar-thin overflow-x-auto">
            <table className="w-full min-w-[800px] text-sm">
              <thead className="bg-slate-50 text-left text-xs font-semibold tracking-wide text-slate-500 uppercase">
                <tr>
                  <th className="px-5 py-3">Proyek</th>
                  <th className="px-5 py-3">Instansi</th>
                  <th className="px-5 py-3 text-right">Pagu</th>
                  <th className="w-56 px-5 py-3">Serapan</th>
                  <th className="px-5 py-3">Status</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {filtered.map((p) => (
                  <tr key={p.project_id} className="hover:bg-slate-50/60">
                    <td className="px-5 py-3.5">
                      <Link href={`/projects/${p.project_id}`} className="font-semibold text-slate-900 hover:text-emerald-700">
                        {p.name}
                      </Link>
                      <p className="font-mono text-xs text-slate-500">
                        {p.code} · TA {p.fiscal_year}
                      </p>
                    </td>
                    <td className="px-5 py-3.5 text-slate-600">
                      {p.agency}
                      <p className="text-xs text-slate-400">{p.location}</p>
                    </td>
                    <td className="px-5 py-3.5 text-right font-medium whitespace-nowrap text-slate-900">
                      {formatRupiah(p.budget_ceiling)}
                    </td>
                    <td className="px-5 py-3.5">
                      <BudgetBar project={p} showLegend={false} />
                      <p className="mt-1 text-xs text-slate-500">
                        {percent(p.committed, p.budget_ceiling).toFixed(1)}% terserap
                      </p>
                    </td>
                    <td className="px-5 py-3.5">
                      {p.frozen ? <FrozenBadge /> : <span className="text-xs font-medium text-emerald-700">Aktif</span>}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </Card>
      )}
    </div>
  );
}
