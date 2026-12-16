"use client";

import { useState } from "react";
import { useRouter } from "next/navigation";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import {
  faChevronLeft,
  faChevronRight,
  faCubes,
  faMagnifyingGlass,
  faServer,
  faUserCheck,
  faUserClock,
  faUsersViewfinder,
  faCrown,
} from "@fortawesome/free-solid-svg-icons";
import type { Block, Paged, ValidatorsResponse } from "@/lib/types";
import { cn, formatNumber, isHex64, shortHash } from "@/lib/format";
import { useApi } from "@/hooks/useApi";
import { useToast } from "@/components/providers/ToastProvider";
import { Badge, Button, Card, CardHeader, Input, PageHeader, Skeleton } from "@/components/ui/primitives";
import { EmptyState, ErrorState } from "@/components/ui/feedback";
import { NodeGrid } from "@/components/explorer/NodeGrid";
import { BlockRow } from "@/components/explorer/BlockList";

const PAGE = 15;

function Validators() {
  const { data, error } = useApi<ValidatorsResponse>("/explorer/validators", { refreshInterval: 5000 });
  // Older gateways (main branch) do not expose this endpoint: hide the section.
  if (error?.status === 404) return null;
  if (!data) return error ? null : <Skeleton className="h-48" />;

  const voteEntries = Object.entries(data.votes ?? {});
  return (
    <Card>
      <CardHeader
        icon={faUsersViewfinder}
        title="Validator set on-chain"
        subtitle={`Kuorum ${data.quorum} dari ${data.validators.length} validator. Anggota baru masuk lewat persetujuan mayoritas.`}
      />
      <div className="grid gap-6 p-5 lg:grid-cols-2">
        <div>
          <p className="mb-3 text-xs font-semibold tracking-wide text-slate-500 uppercase">Anggota aktif</p>
          <ul className="space-y-2">
            {data.validators.map((v) => (
              <li key={v.id} className="flex items-center gap-3 rounded-xl border border-slate-200 p-3">
                <span className="flex h-9 w-9 items-center justify-center rounded-lg bg-emerald-50 text-emerald-700">
                  <FontAwesomeIcon icon={faUserCheck} className="h-4 w-4" />
                </span>
                <div className="min-w-0 flex-1">
                  <p className="flex items-center gap-2 text-sm font-semibold text-slate-900">
                    {v.id}
                    {data.slot_leader === v.id && (
                      <Badge tone="amber" icon={faCrown}>
                        Leader
                      </Badge>
                    )}
                  </p>
                  <p className="truncate text-xs text-slate-500">
                    {v.organization || "—"} · <span className="font-mono">{shortHash(v.public_key, 8, 6)}</span>
                  </p>
                </div>
              </li>
            ))}
          </ul>
        </div>
        <div>
          <p className="mb-3 text-xs font-semibold tracking-wide text-slate-500 uppercase">Pendaftar menunggu persetujuan</p>
          {data.applications.length === 0 ? (
            <p className="rounded-xl bg-slate-50 p-4 text-sm text-slate-500">Tidak ada pendaftar.</p>
          ) : (
            <ul className="space-y-2">
              {data.applications.map((a) => {
                const voters = data.votes?.[`ADD:${a.id}`] ?? [];
                return (
                  <li key={a.id} className="rounded-xl border border-amber-200 bg-amber-50/40 p-3">
                    <div className="flex items-center gap-3">
                      <span className="flex h-9 w-9 items-center justify-center rounded-lg bg-amber-100 text-amber-700">
                        <FontAwesomeIcon icon={faUserClock} className="h-4 w-4" />
                      </span>
                      <div className="min-w-0 flex-1">
                        <p className="text-sm font-semibold text-slate-900">{a.id}</p>
                        <p className="truncate text-xs text-slate-500">{a.organization || a.url}</p>
                      </div>
                      <span className="text-xs font-semibold text-amber-800">
                        {voters.length}/{data.quorum} suara
                      </span>
                    </div>
                    <div className="mt-2 h-1.5 rounded-full bg-amber-100">
                      <div
                        className="h-full rounded-full bg-amber-500"
                        style={{ width: `${Math.min(100, (voters.length / Math.max(1, data.quorum)) * 100)}%` }}
                      />
                    </div>
                  </li>
                );
              })}
            </ul>
          )}
          {voteEntries.length > 0 && (
            <div className="mt-4">
              <p className="mb-2 text-xs font-semibold tracking-wide text-slate-500 uppercase">Suara tercatat</p>
              <ul className="space-y-1 text-xs text-slate-600">
                {voteEntries.map(([k, voters]) => (
                  <li key={k} className="font-mono">
                    {k} ← {voters.join(", ")}
                  </li>
                ))}
              </ul>
            </div>
          )}
        </div>
      </div>
    </Card>
  );
}

export function ExplorerView() {
  const router = useRouter();
  const { toast } = useToast();
  const [page, setPage] = useState(0);
  const [query, setQuery] = useState("");

  const blocks = useApi<Paged<Block>>("/explorer/blocks", {
    query: { limit: PAGE, offset: page * PAGE },
    refreshInterval: page === 0 ? 3000 : undefined,
  });
  const total = blocks.data?.total ?? 0;
  const pages = Math.max(1, Math.ceil(total / PAGE));

  const search = (e: React.FormEvent) => {
    e.preventDefault();
    const q = query.trim().replace(/^#/, "");
    if (!q) return;
    if (/^\d+$/.test(q)) router.push(`/explorer/blocks/${q}`);
    else if (isHex64(q)) router.push(`/explorer/tx/${q.toLowerCase()}`);
    else toast("error", "Format tidak dikenali", "Masukkan nomor block atau hash transaksi (64 hex).");
  };

  const items = blocks.data?.items ?? [];

  return (
    <div className="mx-auto max-w-7xl px-4 py-10 sm:px-6 lg:px-8">
      <PageHeader
        icon={faCubes}
        title="Block Explorer"
        description="Telusuri setiap block, transaksi, dan receipt smart contract. Semua data dibaca langsung dari node validator."
      />

      <form onSubmit={search} className="mb-8">
        <Card className="flex flex-col gap-2 p-2 sm:flex-row">
          <div className="relative flex-1">
            <FontAwesomeIcon icon={faMagnifyingGlass} className="absolute top-1/2 left-4 h-4 w-4 -translate-y-1/2 text-slate-400" />
            <Input
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              placeholder="Cari nomor block (mis. 12) atau hash transaksi / payment ID…"
              className="h-12 pl-11 font-mono ring-0 focus:ring-0"
            />
          </div>
          <Button type="submit" size="lg" icon={faMagnifyingGlass}>
            Cari
          </Button>
        </Card>
      </form>

      <section id="nodes" className="mb-10 scroll-mt-24">
        <div className="mb-4 flex items-center gap-2">
          <FontAwesomeIcon icon={faServer} className="h-4 w-4 text-emerald-600" />
          <h2 className="text-lg font-semibold text-slate-900">Status node</h2>
        </div>
        <NodeGrid verifiable />
      </section>

      <section className="mb-10">
        <Validators />
      </section>

      <Card>
        <CardHeader
          icon={faCubes}
          title="Block"
          subtitle={total ? `${formatNumber(total)} block, terbaru di atas` : undefined}
          action={
            page === 0 && (
              <Badge tone="emerald" pulse>
                Live
              </Badge>
            )
          }
        />
        {blocks.loading && !blocks.data ? (
          <div className="space-y-2 p-5">
            {Array.from({ length: 6 }, (_, i) => (
              <Skeleton key={i} className="h-12" />
            ))}
          </div>
        ) : blocks.error && !blocks.data ? (
          <ErrorState error={blocks.error} onRetry={blocks.refresh} />
        ) : items.length === 0 ? (
          <EmptyState icon={faCubes} title="Belum ada block" />
        ) : (
          <div className="divide-y divide-slate-100">
            {items.map((b) => (
              <BlockRow key={b.hash} block={b} highlight />
            ))}
          </div>
        )}
        <div className="flex items-center justify-between border-t border-slate-100 px-5 py-3 text-sm">
          <span className="text-slate-500">
            Halaman {page + 1} dari {pages}
          </span>
          <div className="flex gap-2">
            <Button size="sm" variant="secondary" icon={faChevronLeft} disabled={page === 0} onClick={() => setPage((p) => p - 1)}>
              Lebih baru
            </Button>
            <Button
              size="sm"
              variant="secondary"
              iconRight={faChevronRight}
              disabled={page + 1 >= pages}
              onClick={() => setPage((p) => p + 1)}
              className={cn(page + 1 >= pages && "opacity-50")}
            >
              Lebih lama
            </Button>
          </div>
        </div>
      </Card>
    </div>
  );
}
