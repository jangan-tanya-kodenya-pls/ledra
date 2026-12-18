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
        title="Audit Anomali & Penolakan Aturan"
        description="Seluruh transaksi yang ditolak aturan smart contract tetap tercatat permanen on-chain tanpa masking nomor rekening."
      />

      <div className="grid gap-6 lg:grid-cols-[1fr_2fr]">
        <div className="space-y-6">
          <Card>
            <CardHeader
              icon={faChartPie}
              title="Pelanggaran Terbanyak"
              subtitle={`${formatNumber(rejections.data?.length ?? 0)} transaksi ditolak`}
            />
            <div className="space-y-3 p-5">
              {codeCounts.length === 0 && <p className="text-sm text-[#475569]">Belum ada penolakan tercatat.</p>}
              {codeCounts.map(([code, n]) => {
                const rule = DISBURSEMENT_RULES.find((r) => r.code === code)?.rule;
                return (
                  <div key={code}>
                    <div className="mb-1 flex items-center justify-between gap-2 text-xs">
                      <span className="truncate font-medium text-[#0A1F3A]" title={describeCode(code)}>
                        {rule && <span className="mr-1.5 font-mono font-bold text-[#991B1B]">{rule}</span>}
                        {describeCode(code)}
                      </span>
                      <span className="font-bold text-[#0A1F3A] tabular-nums">{n}</span>
                    </div>
                    <div className="h-2 rounded-full bg-[#EEF1F4]">
                      <div className="h-full rounded-full bg-[#991B1B]" style={{ width: `${(n / maxCount) * 100}%` }} />
                    </div>
                  </div>
                );
              })}
            </div>
          </Card>

          <Card>
            <CardHeader icon={faSnowflake} title="Proyek Sedang Dibekukan" />
            <ul className="divide-y divide-[#CBD5E1]">
              {frozen.length === 0 && <li className="p-5 text-sm text-[#475569]">Tidak ada proyek yang dibekukan.</li>}
              {frozen.map((p) => (
                <li key={p.project_id} className="p-4">
                  <Link href={`/projects/${p.project_id}`} className="font-heading text-sm font-bold text-[#0A1F3A] hover:text-[#0F766E] hover:underline">
                    {p.name}
                  </Link>
                  <p className="mt-0.5 text-xs text-[#475569]">{p.freeze_reason}</p>
                </li>
              ))}
            </ul>
          </Card>
        </div>

        <div>
          <Card className="mb-4 flex flex-col gap-3 p-3.5 sm:flex-row">
            <Select value={projectId} onChange={(e) => setProjectId(e.target.value)}>
              <option value="">Semua Proyek</option>
              {(projects.data?.items ?? []).map((p) => (
                <option key={p.project_id} value={p.project_id}>
                  {p.code} · {p.name}
                </option>
              ))}
            </Select>
            <Select value={type} onChange={(e) => setType(e.target.value)} className="sm:w-72">
              <option value="">Semua Jenis Transaksi</option>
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
                title="Tidak Ada Penolakan"
                description="Semua transaksi pada filter ini lolos validasi aturan sistem."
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
