"use client";

import { useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import {
  faArrowRight,
  faArrowRightArrowLeft,
  faArrowsUpDown,
  faChevronLeft,
  faChevronRight,
  faCircleCheck,
  faCircleXmark,
  faFileCircleCheck,
  faMagnifyingGlass,
  faServer,
  faTriangleExclamation,
} from "@fortawesome/free-solid-svg-icons";
import type { Block, NodeStatus, Paged, Project, ValidatorsResponse } from "@/lib/types";
import { cn, formatNumber, formatRupiahCompact, percent } from "@/lib/format";
import { useApi, useNow } from "@/hooks/useApi";
import { Button, ButtonLink, Card, Input, Skeleton } from "@/components/ui/primitives";
import { EmptyState, ErrorState } from "@/components/ui/feedback";
import { ProjectCard } from "@/components/project/ProjectCard";
import { ConfirmedBlockCube, ProspectiveBlockCube } from "@/components/explorer/BlockCube3D";

const HOME_PAGE_SIZE = 6;

function MetricCell({
  label,
  value,
  sub,
  loading,
}: {
  label: string;
  value: React.ReactNode;
  sub?: React.ReactNode;
  loading?: boolean;
}) {
  return (
    <div className="p-5">
      <p className="text-sm font-semibold text-[#334155]">{label}</p>
      {loading ? (
        <Skeleton className="mt-3 h-8 w-32" />
      ) : (
        <p className="font-heading mt-2 text-2xl font-bold tracking-tight text-[#0A1F3A] tabular-nums sm:text-3xl">
          {value}
        </p>
      )}
      {sub && <p className="mt-1 text-xs font-medium text-[#475569]">{sub}</p>}
    </div>
  );
}

export function HomeView() {
  const router = useRouter();
  const now = useNow(5000);
  const [searchQuery, setSearchQuery] = useState("");
  const [page, setPage] = useState(0);

  const allStatsProjects = useApi<Paged<Project>>("/projects", { query: { limit: 100 }, refreshInterval: 15000 });
  const pagedProjects = useApi<Paged<Project>>("/projects", {
    query: { limit: HOME_PAGE_SIZE, offset: page * HOME_PAGE_SIZE },
    refreshInterval: 15000,
  });
  const blocks = useApi<Paged<Block>>("/explorer/blocks", { query: { limit: 6, offset: 0 }, refreshInterval: 4000 });
  const nodes = useApi<NodeStatus[]>("/explorer/nodes", { refreshInterval: 4000 });
  const validators = useApi<ValidatorsResponse>("/explorer/validators", { refreshInterval: 10000 });

  const statItems = allStatsProjects.data?.items ?? [];
  const totalBudget = statItems.reduce((s, p) => s + p.budget_ceiling, 0);
  const totalPaid = statItems.reduce((s, p) => s + p.paid, 0);
  const headHeight = blocks.data?.items[0]?.height;

  const nodeList = nodes.data ?? [];
  const onlineCount = nodeList.filter((n) => n.online).length;
  const totalNodes = nodeList.length;

  const nodeBadge =
    totalNodes === 0
      ? {
          cls: "border-[#CBD5E1] bg-[#EEF1F4] text-[#334155]",
          icon: faServer,
          label: "Memeriksa Node",
        }
      : onlineCount === totalNodes
        ? {
            cls: "border-[#A7F3D0] bg-[#ECFDF5] text-[#065F46]",
            icon: faCircleCheck,
            label: `${onlineCount}/${totalNodes} Node Aktif`,
          }
        : onlineCount > 0
          ? {
              cls: "border-[#FDE68A] bg-[#FFFBEB] text-[#92400E]",
              icon: faTriangleExclamation,
              label: `${onlineCount}/${totalNodes} Node Aktif`,
            }
          : {
              cls: "border-[#FECACA] bg-[#FEF2F2] text-[#991B1B]",
              icon: faCircleXmark,
              label: `0/${totalNodes} Node Aktif`,
            };

  const projectList = pagedProjects.data?.items ?? [];
  const totalProjects = pagedProjects.data?.total ?? statItems.length;
  const totalPages = Math.max(1, Math.ceil(totalProjects / HOME_PAGE_SIZE));

  const submitSearch = (e: React.FormEvent) => {
    e.preventDefault();
    const q = searchQuery.trim();
    router.push(q ? `/projects?q=${encodeURIComponent(q)}` : "/projects");
  };

  return (
    <div className="mx-auto max-w-7xl px-4 py-8 sm:px-6 lg:px-8 lg:py-10">
      {/* Asymmetric Left-Aligned Civic Hero directly on warm paper canvas */}
      <section className="border-b border-[#CBD5E1] pb-8">
        <div className="grid items-start gap-8 lg:grid-cols-[1.35fr_1fr]">
          <div>
            <h1 className="font-heading text-3xl leading-tight font-bold tracking-tight text-[#0A1F3A] sm:text-4xl lg:text-[2.5rem]">
              Pantau Anggaran &amp; Pembangunan Publik Secara Terbuka
            </h1>
            <p className="mt-4 max-w-2xl text-base leading-relaxed text-[#334155]">
              Setiap rupiah pencairan dana proyek diperiksa otomatis oleh aturan sistem sebelum bank mentransfer dana ke
              kontraktor, dan seluruh riwayat persetujuan maupun penolakan dapat diverifikasi langsung oleh masyarakat.
            </p>

            {/* Primary Search Action */}
            <form onSubmit={submitSearch} className="mt-6 flex flex-col gap-2.5 sm:flex-row">
              <div className="relative flex-1">
                <FontAwesomeIcon
                  icon={faMagnifyingGlass}
                  className="absolute top-1/2 left-3.5 h-4 w-4 -translate-y-1/2 text-[#475569]"
                />
                <Input
                  value={searchQuery}
                  onChange={(e) => setSearchQuery(e.target.value)}
                  placeholder="Cari nama proyek, kode, instansi, atau lokasi…"
                  aria-label="Cari proyek anggaran"
                  className="pl-10"
                />
              </div>
              <Button type="submit" icon={faMagnifyingGlass}>
                Cari Proyek
              </Button>
            </form>

            {/* Secondary Document Verification Action separated from search form */}
            <div className="mt-4 flex flex-wrap items-center gap-4 text-sm">
              <Link
                href="/verify"
                className="inline-flex min-h-[44px] cursor-pointer items-center gap-2 font-semibold text-[#0F766E] hover:text-[#115E59] hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[#0F766E]"
              >
                <FontAwesomeIcon icon={faFileCircleCheck} className="h-4 w-4" />
                Cek Keaslian Dokumen (PDF/Foto)
              </Link>
              <Link
                href="/report"
                className="inline-flex min-h-[44px] cursor-pointer items-center gap-1.5 font-semibold text-[#334155] hover:text-[#0A1F3A] hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[#0F766E]"
              >
                Kirim Laporan Warga
                <FontAwesomeIcon icon={faArrowRight} className="h-3 w-3" />
              </Link>
            </div>
          </div>

          {/* Right Panel: Live Network Ledger Integrity Summary */}
          <Card className="p-5">
            <div className="flex items-center justify-between gap-2 border-b border-[#CBD5E1] pb-3">
              <span className="font-heading text-sm font-bold text-[#0A1F3A]">Status Jaringan Pengawas</span>
              <span
                className={cn(
                  "inline-flex items-center gap-1.5 rounded-md border px-2.5 py-1 text-xs font-semibold tabular-nums",
                  nodeBadge.cls,
                )}
              >
                <FontAwesomeIcon icon={nodeBadge.icon} className="h-3 w-3" />
                {nodeBadge.label}
              </span>
            </div>
            <dl className="mt-4 grid grid-cols-2 gap-4 text-sm">
              <div>
                <dt className="text-xs font-medium text-[#475569]">Tinggi Blok Terkini</dt>
                <dd className="mt-1 font-mono text-xl font-bold text-[#0A1F3A] tabular-nums">
                  {headHeight !== undefined ? `#${formatNumber(headHeight)}` : "-"}
                </dd>
              </div>
              <div>
                <dt className="text-xs font-medium text-[#475569]">Kuorum Pengesahan</dt>
                <dd className="mt-1 font-heading text-xl font-bold text-[#0A1F3A] tabular-nums">
                  {validators.data
                    ? `${validators.data.quorum}/${validators.data.validators.length}`
                    : totalNodes > 0
                      ? `${Math.floor(totalNodes / 2) + 1}/${totalNodes}`
                      : "-"}
                </dd>
              </div>
              <div className="col-span-2 border-t border-[#CBD5E1] pt-3">
                <dt className="text-xs font-medium text-[#475569]">Node Pemimpin Giliran Saat Ini</dt>
                <dd className="mt-1 flex items-center justify-between gap-2">
                  <span className="font-mono text-sm font-semibold text-[#0A1F3A]">
                    {validators.data?.slot_leader || nodeList.find((n) => n.leader)?.node_id || "-"}
                  </span>
                  <Link
                    href="/explorer"
                    className="inline-flex items-center gap-1 text-xs font-semibold text-[#0F766E] hover:underline"
                  >
                    Uji Keaslian Ledger
                    <FontAwesomeIcon icon={faArrowRight} className="h-3 w-3" />
                  </Link>
                </dd>
              </div>
            </dl>
          </Card>
        </div>
      </section>

      {/* Unified 4-Column Metric Strip */}
      <section aria-label="Ringkasan angka anggaran" className="mt-8">
        <div className="grid divide-y divide-[#CBD5E1] rounded-xl border border-[#CBD5E1] bg-white sm:grid-cols-2 sm:divide-x sm:divide-y-0 lg:grid-cols-4">
          <MetricCell
            label="Total Proyek Terdaftar"
            value={formatNumber(totalProjects)}
            sub={`${statItems.filter((p) => p.frozen).length} proyek sedang dibekukan`}
            loading={allStatsProjects.loading && !allStatsProjects.data}
          />
          <MetricCell
            label="Total Pagu Anggaran"
            value={formatRupiahCompact(totalBudget)}
            sub="Akumulasi batas anggaran terdaftar"
            loading={allStatsProjects.loading && !allStatsProjects.data}
          />
          <MetricCell
            label="Total Dana Sudah Cair"
            value={formatRupiahCompact(totalPaid)}
            sub={`${percent(totalPaid, totalBudget).toFixed(1)}% dari total pagu telah dibayar`}
            loading={allStatsProjects.loading && !allStatsProjects.data}
          />
          <MetricCell
            label="Kesehatan Jaringan"
            value={totalNodes > 0 ? `${onlineCount}/${totalNodes} Node` : "-"}
            sub={headHeight !== undefined ? `Blok terkini #${formatNumber(headHeight)}` : "Menghubungi node…"}
            loading={nodes.loading && !nodes.data}
          />
        </div>
      </section>

      {/* Live 3D Block Strip (no info card header, button moved below) */}
      <section aria-label="Blok terbaru di jaringan" className="mt-10">
        {blocks.error && !blocks.data ? (
          <Card>
            <ErrorState error={blocks.error} onRetry={blocks.refresh} />
          </Card>
        ) : blocks.loading && !blocks.data ? (
          <div className="flex gap-5 overflow-x-auto rounded-xl border border-[#CBD5E1] bg-[#EEF2F6] p-6">
            {[0, 1, 2, 3, 4, 5].map((i) => (
              <Skeleton key={i} className="h-[244px] w-[200px] shrink-0" />
            ))}
          </div>
        ) : (
          <div className="rounded-xl border border-[#CBD5E1] bg-[#EEF2F6] px-5 py-6 sm:px-6">
            <div className="scrollbar-thin flex items-end gap-5 overflow-x-auto pb-2">
              {/* Prospective Next Block Cube */}
              <ProspectiveBlockCube
                size="lg"
                height={(headHeight ?? 0) + 1}
                slotLeader={
                  validators.data?.slot_leader ||
                  nodeList.find((n) => n.leader && n.online)?.node_id ||
                  "-"
                }
                quorum={
                  validators.data?.quorum ??
                  Math.floor(Math.max(1, validators.data?.validators.length ?? totalNodes) / 2) + 1
                }
                validatorCount={validators.data?.validators.length ?? totalNodes}
                href="/explorer"
              />

              {/* Vertical Dashed Divider */}
              <div
                className="flex shrink-0 flex-col items-center justify-between self-stretch px-1.5 py-1"
                title="Antrean pengesahan menuju rantai blok permanen"
              >
                <span className="flex h-6 w-6 items-center justify-center rounded-full border border-[#CBD5E1] bg-white text-[#0F766E]">
                  <FontAwesomeIcon icon={faArrowsUpDown} className="h-3 w-3" />
                </span>
                <div className="my-1.5 flex-1 border-l-2 border-dashed border-[#0F766E]/65" />
                <span className="flex h-6 w-6 items-center justify-center rounded-full border border-[#CBD5E1] bg-white text-[#0F766E]">
                  <FontAwesomeIcon icon={faArrowRightArrowLeft} className="h-3 w-3" />
                </span>
              </div>

              {/* Confirmed 3D Block Cubes */}
              {(blocks.data?.items ?? []).map((b, idx) => (
                <ConfirmedBlockCube
                  key={b.hash}
                  block={b}
                  validatorCount={validators.data?.validators.length ?? totalNodes}
                  validators={validators.data}
                  now={now}
                  size="lg"
                  animateIn={idx === 0}
                  href={`/explorer/blocks/${b.height}`}
                />
              ))}
            </div>
          </div>
        )}

        <div className="mt-4 flex justify-end">
          <ButtonLink href="/explorer" variant="secondary" iconRight={faArrowRight}>
            Buka Live Explorer Lengkap
          </ButtonLink>
        </div>
      </section>

      {/* Public Projects List with Pagination */}
      <section className="mt-10">
        <div className="mb-5 flex flex-wrap items-end justify-between gap-4">
          <div>
            <h2 className="font-heading text-2xl font-bold text-[#0A1F3A]">Daftar Proyek Anggaran Publik</h2>
            <p className="mt-1 text-sm text-[#475569]">
              Pilih proyek untuk melihat pagu, progres fisik lapangan, dokumen resmi, serta mengirim laporan warga.
            </p>
          </div>
          <ButtonLink href="/projects" variant="secondary" iconRight={faArrowRight}>
            Filter &amp; Cari Semua Proyek
          </ButtonLink>
        </div>

        {pagedProjects.loading && !pagedProjects.data ? (
          <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
            {[0, 1, 2].map((i) => (
              <Skeleton key={i} className="h-64" />
            ))}
          </div>
        ) : pagedProjects.error && !pagedProjects.data ? (
          <Card>
            <ErrorState error={pagedProjects.error} onRetry={pagedProjects.refresh} />
          </Card>
        ) : projectList.length === 0 ? (
          <Card>
            <EmptyState
              title="Belum Ada Proyek Terdaftar"
              description="Proyek yang didaftarkan oleh Admin Instansi akan langsung muncul di sini."
            />
          </Card>
        ) : (
          <>
            <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
              {projectList.map((p) => (
                <ProjectCard key={p.project_id} project={p} />
              ))}
            </div>
            {totalPages > 1 && (
              <div className="mt-6 flex flex-wrap items-center justify-between gap-3 border-t border-[#CBD5E1] pt-4 text-sm">
                <span className="font-medium text-[#334155] tabular-nums">
                  Halaman {page + 1} dari {totalPages} ({formatNumber(totalProjects)} proyek)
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
                    disabled={page + 1 >= totalPages}
                    onClick={() => setPage((p) => p + 1)}
                  >
                    Berikutnya
                  </Button>
                </div>
              </div>
            )}
          </>
        )}
      </section>

      {/* Citizen Action Editorial Band (no outer card, no uppercase eyebrow) */}
      <section className="mt-12 border-t border-[#CBD5E1] pt-8">
        <div className="flex flex-col gap-6 lg:flex-row lg:items-center lg:justify-between">
          <div className="max-w-2xl">
            <h2 className="font-heading text-xl font-bold text-[#0A1F3A] sm:text-2xl">
              Temukan Kejanggalan Lapangan atau Ingin Memeriksa Keaslian Berkas?
            </h2>
            <p className="mt-2 text-sm text-[#334155]">
              Warga dapat melaporkan kualitas atau keterlambatan proyek tanpa perlu masuk akun. Kontak pelapor disimpan terpisah dan tidak pernah dipublikasikan.
            </p>
          </div>
          <div className="flex flex-wrap gap-3">
            <ButtonLink href="/report" size="md">
              Kirim Laporan Warga
            </ButtonLink>
            <ButtonLink href="/verify" size="md" variant="secondary" icon={faFileCircleCheck}>
              Verifikasi Berkas PDF/Foto
            </ButtonLink>
          </div>
        </div>
      </section>
    </div>
  );
}
