"use client";

import { useMemo, useState } from "react";
import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import {
  faChevronLeft,
  faChevronRight,
  faCircleCheck,
  faFolderTree,
  faList,
  faMagnifyingGlass,
  faPlus,
  faTableCells,
} from "@fortawesome/free-solid-svg-icons";
import type { Paged, Project } from "@/lib/types";
import { cn, formatNumber, formatRupiah, percent } from "@/lib/format";
import { useApi } from "@/hooks/useApi";
import { useAuth } from "@/components/providers/AuthProvider";
import { Button, ButtonLink, Card, Input, PageHeader, ProgressBar, Select, Skeleton } from "@/components/ui/primitives";
import { Badge } from "@/components/ui/primitives";
import { EmptyState, ErrorState } from "@/components/ui/feedback";
import { FrozenBadge } from "@/components/ui/StatusBadge";
import { BudgetBar, ProjectCard, avgPhysicalProgress } from "@/components/project/ProjectCard";

type Filter = "all" | "active" | "frozen";
type Sort = "newest" | "budget" | "absorbed";

const PAGE_LIMIT = 12;

export function ProjectsView() {
  const search = useSearchParams();
  const { isAdmin } = useAuth();
  const [page, setPage] = useState(0);
  const { data, error, loading, refresh } = useApi<Paged<Project>>("/projects", {
    query: { limit: PAGE_LIMIT, offset: page * PAGE_LIMIT },
    refreshInterval: 10000,
  });

  const [q, setQ] = useState(search.get("q") ?? "");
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
        if (sort === "absorbed") return percent(b.paid, b.budget_ceiling) - percent(a.paid, a.budget_ceiling);
        return b.created_at_ms - a.created_at_ms;
      });
  }, [items, q, filter, sort, year]);

  const total = data?.total ?? (items?.length ?? 0);
  const pages = Math.max(1, Math.ceil(total / PAGE_LIMIT));

  return (
    <div className="mx-auto max-w-7xl px-4 py-10 sm:px-6 lg:px-8">
      <PageHeader
        icon={faFolderTree}
        title="Daftar Proyek Anggaran Publik"
        description="Telusuri pagu anggaran, realisasi dana sudah cair, progres fisik lapangan, dan status pengawasan tiap proyek."
        actions={
          isAdmin && (
            <ButtonLink href="/projects/new" icon={faPlus}>
              Daftarkan Proyek Baru
            </ButtonLink>
          )
        }
      />

      <Card className="mb-6 flex flex-col gap-3 p-3.5 lg:flex-row lg:items-center">
        <div className="relative min-w-0 flex-1">
          <FontAwesomeIcon
            icon={faMagnifyingGlass}
            className="absolute top-1/2 left-3.5 h-3.5 w-3.5 -translate-y-1/2 text-[#475569]"
          />
          <Input
            placeholder="Cari nama proyek, kode, dinas, lokasi, atau kontraktor…"
            value={q}
            onChange={(e) => setQ(e.target.value)}
            className="pl-9"
          />
        </div>
        <div className="flex flex-wrap items-center gap-2 lg:shrink-0 lg:flex-nowrap">
          <div className="flex rounded-lg border border-[#CBD5E1] bg-[#EEF1F4] p-1">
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
                  "min-h-[36px] cursor-pointer rounded-md px-3 text-sm font-semibold transition-colors",
                  filter === k ? "bg-white text-[#0A1F3A]" : "text-[#475569] hover:text-[#0A1F3A]",
                )}
              >
                {label}
              </button>
            ))}
          </div>
          <Select value={year} onChange={(e) => setYear(e.target.value)} className="w-auto!">
            <option value="">Semua Tahun</option>
            {years.map((y) => (
              <option key={y} value={y}>
                TA {y}
              </option>
            ))}
          </Select>
          <Select value={sort} onChange={(e) => setSort(e.target.value as Sort)} className="w-auto!">
            <option value="newest">Terbaru</option>
            <option value="budget">Pagu Terbesar</option>
            <option value="absorbed">Realisasi Cair Tertinggi</option>
          </Select>
          <div className="flex rounded-lg border border-[#CBD5E1] bg-[#EEF1F4] p-1">
            {(
              [
                ["grid", faTableCells, "Tampilan kartu"],
                ["table", faList, "Tampilan tabel"],
              ] as const
            ).map(([k, icon, label]) => (
              <button
                key={k}
                type="button"
                onClick={() => setView(k)}
                aria-label={label}
                className={cn(
                  "inline-flex min-h-[36px] min-w-[36px] cursor-pointer items-center justify-center rounded-md transition-colors",
                  view === k ? "bg-white text-[#0A1F3A]" : "text-[#475569] hover:text-[#0A1F3A]",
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
            title={items?.length ? "Tidak Ada Proyek yang Cocok" : "Belum Ada Proyek Terdaftar"}
            description={items?.length ? "Ubah kata kunci pencarian atau filter status." : "Proyek baru akan tampil di sini."}
            action={
              isAdmin && !items?.length ? (
                <ButtonLink href="/projects/new" icon={faPlus}>
                  Daftarkan Proyek Pertama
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
            <table className="w-full min-w-[820px] text-left text-sm">
              <thead className="border-b border-[#CBD5E1] bg-[#EEF1F4] text-xs font-semibold tracking-wide text-[#334155] uppercase">
                <tr>
                  <th className="px-5 py-3">Proyek</th>
                  <th className="px-5 py-3">Instansi &amp; Lokasi</th>
                  <th className="px-5 py-3 text-right">Pagu Anggaran</th>
                  <th className="w-52 px-5 py-3">Dana Cair &amp; Progres Fisik</th>
                  <th className="px-5 py-3">Status</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-[#CBD5E1]">
                {filtered.map((p) => {
                  const avg = avgPhysicalProgress(p);
                  return (
                    <tr key={p.project_id} className="hover:bg-[#EEF1F4]/50">
                      <td className="px-5 py-3.5">
                        <Link
                          href={`/projects/${p.project_id}`}
                          className="font-heading cursor-pointer font-semibold text-[#0A1F3A] hover:text-[#0F766E] hover:underline"
                        >
                          {p.name}
                        </Link>
                        <p className="font-mono text-xs text-[#475569]">
                          {p.code} · TA {p.fiscal_year}
                        </p>
                      </td>
                      <td className="px-5 py-3.5 text-[#334155]">
                        {p.agency}
                        <p className="text-xs text-[#475569]">{p.location}</p>
                      </td>
                      <td className="px-5 py-3.5 text-right font-mono font-semibold whitespace-nowrap text-[#0A1F3A] tabular-nums">
                        {formatRupiah(p.budget_ceiling)}
                      </td>
                      <td className="px-5 py-3.5 space-y-2">
                        <BudgetBar project={p} showLegend={false} />
                        <div className="flex justify-between text-xs text-[#475569] tabular-nums">
                          <span>Cair {percent(p.paid, p.budget_ceiling).toFixed(0)}%</span>
                          <span>Fisik {avg}%</span>
                        </div>
                        <ProgressBar value={avg} tone="sky" size="sm" />
                      </td>
                      <td className="px-5 py-3.5">
                        {p.frozen ? (
                          <FrozenBadge />
                        ) : (
                          <Badge tone="emerald" icon={faCircleCheck}>
                            Aktif
                          </Badge>
                        )}
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        </Card>
      )}

      {pages > 1 && (
        <div className="mt-6 flex flex-wrap items-center justify-between gap-3 rounded-xl border border-[#CBD5E1] bg-white px-5 py-3 text-sm">
          <span className="font-medium text-[#334155] tabular-nums">
            Halaman {page + 1} dari {pages} · Total {formatNumber(total)} proyek
          </span>
          <div className="flex gap-2">
            <Button
              size="sm"
              variant="secondary"
              icon={faChevronLeft}
              disabled={page === 0}
              onClick={() => setPage((p) => p - 1)}
            >
              Sebelumnya
            </Button>
            <Button
              size="sm"
              variant="secondary"
              iconRight={faChevronRight}
              disabled={page + 1 >= pages}
              onClick={() => setPage((p) => p + 1)}
            >
              Berikutnya
            </Button>
          </div>
        </div>
      )}
    </div>
  );
}
