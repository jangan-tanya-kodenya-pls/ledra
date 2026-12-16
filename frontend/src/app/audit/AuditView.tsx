"use client";

import { useMemo, useState } from "react";
import Link from "next/link";
import { faBan, faChartPie, faMagnifyingGlassChart, faSnowflake } from "@fortawesome/free-solid-svg-icons";
import type { Paged, Project, TxLocation } from "@/lib/types";
import { DISBURSEMENT_RULES, TX_TYPE_LABEL, describeCode } from "@/lib/constants";
import { formatNumber } from "@/lib/format";
import { useApi } from "@/hooks/useApi";
import { RequireRole } from "@/components/ui/RequireRole";
import { Card, CardHeader, PageHeader, Select, Skeleton } from "@/components/ui/primitives";
import { EmptyState, ErrorState } from "@/components/ui/feedback";
import { TxTimeline } from "@/components/explorer/TxTimeline";

export function AuditView() {
  return (
    <RequireRole roles={["ADMIN", "AUDITOR"]}>
      <Audit />
    </RequireRole>
  );
}

function Audit() {
  const [projectId, setProjectId] = useState("");
  const [type, setType] = useState("");
  const projects = useApi<Paged<Project>>("/projects", { query: { limit: 100 } });
  const rejections = useApi<TxLocation[]>("/audit/rejections", {
    query: { project_id: projectId || undefined },
    refreshInterval: 5000,
  });

  const items = useMemo(
    () =>
      [...(rejections.data ?? [])]
        .filter((r) => (type ? r.tx.type === type : true))
        .sort((a, b) => b.block_height - a.block_height || b.tx_index - a.tx_index),
    [rejections.data, type],
  );

  const codeCounts = useMemo(() => {
    const m = new Map<string, number>();
    for (const r of rejections.data ?? []) for (const c of r.receipt.codes) m.set(c, (m.get(c) ?? 0) + 1);
    return [...m.entries()].sort((a, b) => b[1] - a[1]);
  }, [rejections.data]);
  const maxCount = codeCounts[0]?.[1] ?? 1;

  const types = useMemo(
    () => Array.from(new Set((rejections.data ?? []).map((r) => r.tx.type))),
    [rejections.data],
  );
  const frozen = (projects.data?.items ?? []).filter((p) => p.frozen);

  return (
    <div className="mx-auto max-w-7xl px-4 py-10 sm:px-6 lg:px-8">
      <PageHeader
        icon={faMagnifyingGlassChart}
        title="Audit & Penolakan"
        description="Seluruh transaksi yang ditolak smart contract tetap tercatat on-chain. Gunakan halaman ini untuk menelusuri pola pelanggaran."
      />

      <div className="grid gap-6 lg:grid-cols-[1fr_2fr]">
        <div className="space-y-6">
          <Card>
            <CardHeader icon={faChartPie} title="Pelanggaran terbanyak" subtitle={`${formatNumber(rejections.data?.length ?? 0)} transaksi ditolak`} />
            <div className="space-y-3 p-5">
              {codeCounts.length === 0 && <p className="text-sm text-slate-500">Belum ada penolakan.</p>}
              {codeCounts.map(([code, n]) => {
                const rule = DISBURSEMENT_RULES.find((r) => r.code === code)?.rule;
                return (
                  <div key={code}>
                    <div className="mb-1 flex items-center justify-between gap-2 text-xs">
                      <span className="truncate text-slate-700" title={describeCode(code)}>
                        {rule && <span className="mr-1.5 font-mono font-semibold text-slate-500">{rule}</span>}
                        {describeCode(code)}
                      </span>
                      <span className="font-semibold text-slate-900">{n}</span>
                    </div>
                    <div className="h-1.5 rounded-full bg-slate-100">
                      <div className="h-full rounded-full bg-rose-500" style={{ width: `${(n / maxCount) * 100}%` }} />
                    </div>
                  </div>
                );
              })}
            </div>
          </Card>

          <Card>
            <CardHeader icon={faSnowflake} title="Proyek dibekukan" />
            <ul className="divide-y divide-slate-100">
              {frozen.length === 0 && <li className="p-5 text-sm text-slate-500">Tidak ada proyek yang dibekukan.</li>}
              {frozen.map((p) => (
                <li key={p.project_id} className="p-4">
                  <Link href={`/projects/${p.project_id}`} className="text-sm font-semibold text-slate-900 hover:text-emerald-700">
                    {p.name}
                  </Link>
                  <p className="mt-0.5 text-xs text-slate-500">{p.freeze_reason}</p>
                </li>
              ))}
            </ul>
          </Card>
        </div>

        <div>
          <Card className="mb-4 flex flex-col gap-3 p-3 sm:flex-row">
            <Select value={projectId} onChange={(e) => setProjectId(e.target.value)}>
              <option value="">Semua proyek</option>
              {(projects.data?.items ?? []).map((p) => (
                <option key={p.project_id} value={p.project_id}>
                  {p.code} · {p.name}
                </option>
              ))}
            </Select>
            <Select value={type} onChange={(e) => setType(e.target.value)} className="sm:w-64">
              <option value="">Semua jenis transaksi</option>
              {types.map((t) => (
                <option key={t} value={t}>
                  {TX_TYPE_LABEL[t] ?? t}
                </option>
              ))}
            </Select>
          </Card>

          {rejections.loading && !rejections.data ? (
            <div className="space-y-3">
              {[0, 1, 2].map((i) => (
                <Skeleton key={i} className="h-32" />
              ))}
            </div>
          ) : rejections.error && !rejections.data ? (
            <Card>
              <ErrorState error={rejections.error} onRetry={rejections.refresh} />
            </Card>
          ) : items.length === 0 ? (
            <Card>
              <EmptyState
                icon={faBan}
                title="Tidak ada penolakan"
                description="Semua transaksi pada filter ini lolos validasi smart contract."
              />
            </Card>
          ) : (
            <TxTimeline items={items} showProject={!projectId} />
          )}
        </div>
      </div>
    </div>
  );
}
