"use client";

import Link from "next/link";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import {
  faArrowRight,
  faBuildingColumns,
  faBullhorn,
  faCircleCheck,
  faCubes,
  faFileArrowUp,
  faFileCircleCheck,
  faFolderTree,
  faGavel,
  faHandHoldingDollar,
  faLayerGroup,
  faMoneyBillTransfer,
  faScaleBalanced,
  faShieldHalved,
} from "@fortawesome/free-solid-svg-icons";
import type { Block, Paged, Project } from "@/lib/types";
import { APP_NAME } from "@/lib/constants";
import { formatNumber, formatRupiahCompact, percent, shortHash } from "@/lib/format";
import { useApi } from "@/hooks/useApi";
import { ButtonLink, Card, CardHeader, Skeleton } from "@/components/ui/primitives";
import { EmptyState, ErrorState } from "@/components/ui/feedback";
import { ProjectCard } from "@/components/project/ProjectCard";
import { BlockRow } from "@/components/explorer/BlockList";
import { NodeGrid } from "@/components/explorer/NodeGrid";

function ChainVisual({ blocks }: { blocks: Block[] | undefined }) {
  const items = (blocks ?? []).slice(0, 4).reverse();
  return (
    <div className="relative">
      <div className="absolute -inset-6 rounded-[2rem] bg-gradient-to-br from-emerald-400/20 via-teal-300/10 to-transparent blur-2xl" />
      <div className="relative rounded-3xl border border-white/60 bg-white/70 p-5 shadow-xl shadow-emerald-900/10 backdrop-blur">
        <div className="mb-4 flex items-center justify-between">
          <p className="text-sm font-semibold text-slate-900">Ledger langsung</p>
          <span className="inline-flex items-center gap-1.5 text-xs font-medium text-emerald-700">
            <span className="relative flex h-2 w-2">
              <span className="absolute inline-flex h-full w-full animate-ping rounded-full bg-emerald-400 opacity-75" />
              <span className="relative inline-flex h-2 w-2 rounded-full bg-emerald-500" />
            </span>
            Live
          </span>
        </div>
        <div className="space-y-2">
          {items.length === 0
            ? [0, 1, 2, 3].map((i) => <Skeleton key={i} className="h-16" />)
            : items.map((b, idx) => (
                <div key={b.hash} className="relative">
                  {idx > 0 && <div className="absolute -top-2 left-7 h-2 w-0.5 bg-emerald-300" />}
                  <Link
                    href={`/explorer/blocks/${b.height}`}
                    className="block-in flex items-center gap-3 rounded-xl border border-slate-100 bg-white p-3 transition hover:border-emerald-200"
                  >
                    <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg bg-gradient-to-br from-emerald-500 to-teal-600 font-mono text-xs font-bold text-white">
                      {b.height}
                    </span>
                    <div className="min-w-0 flex-1">
                      <p className="truncate font-mono text-xs text-slate-700">{shortHash(b.hash, 12, 8)}</p>
                      <p className="mt-0.5 text-[11px] text-slate-500">
                        prev {shortHash(b.prev_hash, 6, 4)} · {b.signatures.length} tanda tangan
                      </p>
                    </div>
                    <span className="rounded-full bg-slate-100 px-2 py-0.5 text-[11px] font-medium text-slate-600">
                      {b.transactions.length} tx
                    </span>
                  </Link>
                </div>
              ))}
        </div>
      </div>
    </div>
  );
}

function Stat({
  icon,
  label,
  value,
  sub,
  loading,
}: {
  icon: typeof faCubes;
  label: string;
  value: React.ReactNode;
  sub?: React.ReactNode;
  loading?: boolean;
}) {
  return (
    <Card className="p-5">
      <div className="flex items-center gap-3">
        <span className="flex h-10 w-10 items-center justify-center rounded-xl bg-emerald-50 text-emerald-700">
          <FontAwesomeIcon icon={icon} className="h-4 w-4" />
        </span>
        <p className="text-sm font-medium text-slate-500">{label}</p>
      </div>
      {loading ? (
        <Skeleton className="mt-4 h-8 w-32" />
      ) : (
        <p className="mt-4 text-2xl font-bold tracking-tight text-slate-900 sm:text-3xl">{value}</p>
      )}
      {sub && <p className="mt-1 text-xs text-slate-500">{sub}</p>}
    </Card>
  );
}

const STEPS = [
  {
    icon: faFolderTree,
    title: "Proyek & termin dicatat",
    body: "Admin mendaftarkan proyek, pagu, rekening kontraktor, dan syarat tiap termin sebagai transaksi on-chain.",
  },
  {
    icon: faFileArrowUp,
    title: "Bukti diunggah",
    body: "Invoice, laporan & foto progres di-hash SHA-256. Hash-nya terkunci di blockchain dan bisa diverifikasi siapa pun.",
  },
  {
    icon: faGavel,
    title: "Smart contract memvalidasi",
    body: "14 aturan (R00–R13) dieksekusi identik oleh semua validator: pagu, urutan termin, progres, dokumen, rekening.",
  },
  {
    icon: faMoneyBillTransfer,
    title: "Dana dicairkan & dicatat",
    body: "Pengajuan yang lolos diotorisasi dan ditransfer ke bank. Status transfer kembali dicatat di blockchain.",
  },
];

export function HomeView() {
  const projects = useApi<Paged<Project>>("/projects", { query: { limit: 100 }, refreshInterval: 15000 });
  const blocks = useApi<Paged<Block>>("/explorer/blocks", { query: { limit: 6 }, refreshInterval: 3000 });

  const items = projects.data?.items ?? [];
  const totalBudget = items.reduce((s, p) => s + p.budget_ceiling, 0);
  const totalPaid = items.reduce((s, p) => s + p.paid, 0);
  const totalCommitted = items.reduce((s, p) => s + p.committed, 0);
  const headHeight = blocks.data?.items[0]?.height;

  return (
    <>
      {/* Hero */}
      <section className="relative overflow-hidden border-b border-slate-200/70 bg-gradient-to-b from-emerald-50/80 via-white to-[#f6f8f7]">
        <div className="bg-grid absolute inset-0 [mask-image:radial-gradient(ellipse_at_top,black_30%,transparent_75%)]" />
        <div className="relative mx-auto grid max-w-7xl items-center gap-12 px-4 py-16 sm:px-6 lg:grid-cols-[1.15fr_1fr] lg:px-8 lg:py-24">
          <div>
            <span className="inline-flex items-center gap-2 rounded-full border border-emerald-200 bg-white/80 px-3 py-1 text-xs font-semibold text-emerald-800 shadow-sm">
              <FontAwesomeIcon icon={faShieldHalved} className="h-3 w-3" />
              Permissioned blockchain · multi-lembaga
            </span>
            <h1 className="mt-5 text-4xl leading-[1.1] font-bold tracking-tight text-slate-900 sm:text-5xl lg:text-6xl">
              Setiap rupiah anggaran,{" "}
              <span className="bg-gradient-to-r from-emerald-600 to-teal-600 bg-clip-text text-transparent">
                tercatat & bisa diverifikasi.
              </span>
            </h1>
            <p className="mt-5 max-w-xl text-lg text-slate-600">
              {APP_NAME} mencatat pengajuan hingga pembayaran dana proyek pemerintah di ledger yang tidak dapat diubah.
              Pencairan hanya terjadi bila lolos smart contract, dan penolakan pun tetap tercatat sebagai jejak audit.
            </p>
            <div className="mt-8 flex flex-wrap gap-3">
              <ButtonLink href="/projects" size="lg" iconRight={faArrowRight}>
                Telusuri Proyek
              </ButtonLink>
              <ButtonLink href="/verify" size="lg" variant="secondary" icon={faFileCircleCheck}>
                Verifikasi Dokumen
              </ButtonLink>
            </div>
            <div className="mt-8 flex flex-wrap gap-x-6 gap-y-2 text-sm text-slate-600">
              {["Ledger append-only", "Konsensus kuorum mayoritas", "Rekening publik dimasking"].map((t) => (
                <span key={t} className="inline-flex items-center gap-2">
                  <FontAwesomeIcon icon={faCircleCheck} className="h-3.5 w-3.5 text-emerald-600" />
                  {t}
                </span>
              ))}
            </div>
          </div>
          <ChainVisual blocks={blocks.data?.items} />
        </div>
      </section>

      <div className="mx-auto max-w-7xl px-4 sm:px-6 lg:px-8">
        {/* Stats */}
        <section className="-mt-px grid gap-4 py-10 sm:grid-cols-2 lg:grid-cols-4">
          <Stat
            icon={faLayerGroup}
            label="Proyek tercatat"
            value={formatNumber(projects.data?.total ?? items.length)}
            sub={`${items.filter((p) => p.frozen).length} sedang dibekukan`}
            loading={projects.loading && !projects.data}
          />
          <Stat
            icon={faBuildingColumns}
            label="Total pagu"
            value={formatRupiahCompact(totalBudget)}
            sub={`${percent(totalCommitted, totalBudget).toFixed(1)}% sudah terserap`}
            loading={projects.loading && !projects.data}
          />
          <Stat
            icon={faHandHoldingDollar}
            label="Sudah dibayarkan"
            value={formatRupiahCompact(totalPaid)}
            sub="Transfer berstatus PAID"
            loading={projects.loading && !projects.data}
          />
          <Stat
            icon={faCubes}
            label="Tinggi blockchain"
            value={headHeight !== undefined ? `#${formatNumber(headHeight)}` : "-"}
            sub={`${formatNumber(blocks.data?.total ?? 0)} block tervalidasi`}
            loading={blocks.loading && !blocks.data}
          />
        </section>

        {/* How it works */}
        <section className="py-6">
          <div className="mb-8 max-w-2xl">
            <p className="text-sm font-semibold text-emerald-700">Cara kerja</p>
            <h2 className="mt-1 text-2xl font-bold tracking-tight text-slate-900 sm:text-3xl">
              Dari pengajuan hingga transfer, semuanya terekam
            </h2>
          </div>
          <div className="grid gap-4 md:grid-cols-2 lg:grid-cols-4">
            {STEPS.map((s, i) => (
              <Card key={s.title} className="relative p-6">
                <span className="absolute top-5 right-5 font-mono text-4xl font-bold text-slate-100">0{i + 1}</span>
                <span className="relative flex h-11 w-11 items-center justify-center rounded-xl bg-slate-900 text-white">
                  <FontAwesomeIcon icon={s.icon} className="h-4 w-4" />
                </span>
                <h3 className="relative mt-5 font-semibold text-slate-900">{s.title}</h3>
                <p className="relative mt-2 text-sm leading-relaxed text-slate-600">{s.body}</p>
              </Card>
            ))}
          </div>
        </section>

        {/* Projects */}
        <section className="py-12">
          <div className="mb-6 flex flex-wrap items-end justify-between gap-4">
            <div>
              <p className="text-sm font-semibold text-emerald-700">Proyek</p>
              <h2 className="mt-1 text-2xl font-bold tracking-tight text-slate-900">Proyek terbaru</h2>
            </div>
            <ButtonLink href="/projects" variant="secondary" iconRight={faArrowRight}>
              Semua proyek
            </ButtonLink>
          </div>
          {projects.loading && !projects.data ? (
            <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
              {[0, 1, 2].map((i) => (
                <Skeleton key={i} className="h-64" />
              ))}
            </div>
          ) : projects.error && !projects.data ? (
            <Card>
              <ErrorState error={projects.error} onRetry={projects.refresh} />
            </Card>
          ) : items.length === 0 ? (
            <Card>
              <EmptyState
                title="Belum ada proyek"
                description="Proyek yang dibuat admin akan muncul di sini setelah tercatat di blockchain."
              />
            </Card>
          ) : (
            <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
              {[...items]
                .sort((a, b) => b.created_at_ms - a.created_at_ms)
                .slice(0, 6)
                .map((p) => (
                  <ProjectCard key={p.project_id} project={p} />
                ))}
            </div>
          )}
        </section>

        {/* Network */}
        <section className="grid gap-6 py-6 lg:grid-cols-[1fr_1.2fr]">
          <div>
            <div className="mb-6">
              <p className="text-sm font-semibold text-emerald-700">Jaringan</p>
              <h2 className="mt-1 text-2xl font-bold tracking-tight text-slate-900">Validator lintas lembaga</h2>
              <p className="mt-2 text-sm text-slate-600">
                Leader bergiliran (round-robin). Block baru sah setelah ditandatangani mayoritas validator aktif.
              </p>
            </div>
            <NodeGrid gridClassName="grid gap-3 sm:grid-cols-3 lg:grid-cols-1" />
          </div>
          <Card className="self-start">
            <CardHeader
              title="Block terbaru"
              icon={faCubes}
              action={
                <Link href="/explorer" className="text-sm font-medium text-emerald-700 hover:text-emerald-900">
                  Explorer <FontAwesomeIcon icon={faArrowRight} className="ml-1 h-3 w-3" />
                </Link>
              }
            />
            {blocks.error && !blocks.data ? (
              <ErrorState error={blocks.error} onRetry={blocks.refresh} />
            ) : (
              <div className="divide-y divide-slate-100">
                {(blocks.data?.items ?? []).map((b) => (
                  <BlockRow key={b.hash} block={b} />
                ))}
                {!blocks.data && [0, 1, 2, 3].map((i) => <Skeleton key={i} className="m-4 h-12" />)}
              </div>
            )}
          </Card>
        </section>

        {/* Citizen CTA */}
        <section className="py-12">
          <div className="relative overflow-hidden rounded-3xl bg-slate-900 px-6 py-12 sm:px-12">
            <div className="bg-grid absolute inset-0 opacity-20 invert" />
            <div className="absolute -top-24 -right-24 h-72 w-72 rounded-full bg-emerald-500/30 blur-3xl" />
            <div className="relative grid items-center gap-8 lg:grid-cols-[1.5fr_1fr]">
              <div>
                <h2 className="text-2xl font-bold tracking-tight text-white sm:text-3xl">
                  Melihat kejanggalan di lapangan?
                </h2>
                <p className="mt-3 max-w-xl text-slate-300">
                  Kirim laporan warga tanpa login. Isi laporan di-hash dan buktinya tercatat di blockchain, sementara
                  kontak Anda tidak pernah dipublikasikan.
                </p>
              </div>
              <div className="flex flex-wrap gap-3 lg:justify-end">
                <ButtonLink href="/report" size="lg" icon={faBullhorn}>
                  Kirim Laporan
                </ButtonLink>
                <ButtonLink
                  href="/verify"
                  size="lg"
                  variant="secondary"
                  icon={faFileCircleCheck}
                  className="bg-white/10 text-white ring-white/20 hover:bg-white/20 hover:text-white"
                >
                  Cek Dokumen
                </ButtonLink>
              </div>
            </div>
            <div className="relative mt-8 flex flex-wrap gap-x-6 gap-y-2 text-sm text-slate-400">
              <span className="inline-flex items-center gap-2">
                <FontAwesomeIcon icon={faScaleBalanced} className="h-3.5 w-3.5 text-emerald-400" />
                Laporan tidak bisa dihapus
              </span>
              <span className="inline-flex items-center gap-2">
                <FontAwesomeIcon icon={faShieldHalved} className="h-3.5 w-3.5 text-emerald-400" />
                Kontak pelapor tidak masuk chain
              </span>
            </div>
          </div>
        </section>
      </div>
    </>
  );
}
