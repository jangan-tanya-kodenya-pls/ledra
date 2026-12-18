"use client";

import { useState } from "react";
import { useRouter } from "next/navigation";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import {
  faChevronLeft,
  faChevronRight,
  faCircleCheck,
  faCrown,
  faCubes,
  faMagnifyingGlass,
  faServer,
  faShieldHalved,
  faTriangleExclamation,
  faUserCheck,
  faUserClock,
  faUsersViewfinder,
} from "@fortawesome/free-solid-svg-icons";
import { ApiError, explorerApi } from "@/lib/api";
import type {
  Block,
  ExplorerVerifyResponse,
  NodeStatus,
  Paged,
  ValidatorsResponse,
} from "@/lib/types";
import { cn, formatNumber, isHex64, shortHash } from "@/lib/format";
import { useApi } from "@/hooks/useApi";
import { useToast } from "@/components/providers/ToastProvider";
import {
  Badge,
  Button,
  Card,
  CardHeader,
  Input,
  PageHeader,
  Select,
  Skeleton,
} from "@/components/ui/primitives";
import { Alert, ErrorState } from "@/components/ui/feedback";
import { NodeGrid } from "@/components/explorer/NodeGrid";
import { ConveyorBelt, type InspectorSelection } from "@/components/explorer/ConveyorBelt";
import { BlockInspectorDrawer } from "@/components/explorer/BlockInspectorDrawer";

const PAGE = 20;

function ValidatorsPanel({
  data,
  error,
}: {
  data?: ValidatorsResponse;
  error?: ApiError;
}) {
  if (error?.status === 404) return null;
  if (!data) return error ? null : <Skeleton className="h-44" />;

  const voteEntries = Object.entries(data.votes ?? {});
  const hasApplications = data.applications.length > 0 || voteEntries.length > 0;

  return (
    <Card>
      <CardHeader
        icon={faUsersViewfinder}
        title="Daftar Validator Jaringan (On-Chain)"
        subtitle={`Setiap blok sah membutuhkan persetujuan kuorum minimal ${data.quorum} dari ${data.validators.length} validator aktif.`}
      />
      <div className={cn("grid gap-6 p-5", hasApplications ? "lg:grid-cols-2" : "grid-cols-1")}>
        <div>
          <p className="mb-3 text-xs font-semibold tracking-wide text-[#475569] uppercase">
            Lembaga Validator Aktif ({data.validators.length})
          </p>
          <ul className={cn("grid gap-2.5", !hasApplications && "sm:grid-cols-2 lg:grid-cols-3")}>
            {data.validators.map((v) => (
              <li
                key={v.id}
                className="flex items-center gap-3 rounded-xl border border-[#CBD5E1] bg-white p-3.5"
              >
                <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg border border-[#A7F3D0] bg-[#ECFDF5] text-[#065F46]">
                  <FontAwesomeIcon icon={faUserCheck} className="h-4 w-4" />
                </span>
                <div className="min-w-0 flex-1">
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="font-heading text-sm font-semibold text-[#0A1F3A]">{v.id}</span>
                    {data.slot_leader === v.id && (
                      <Badge tone="amber" icon={faCrown}>
                        Leader Saat Ini
                      </Badge>
                    )}
                  </div>
                  <p className="mt-0.5 truncate text-xs text-[#475569]">
                    {v.organization || "Validator Genesis"} ·{" "}
                    <span className="font-mono">{shortHash(v.public_key, 8, 6)}</span>
                  </p>
                </div>
              </li>
            ))}
          </ul>
        </div>

        {hasApplications && (
          <div>
            <p className="mb-3 text-xs font-semibold tracking-wide text-[#475569] uppercase">
              Antrean Pendaftaran Validator Baru
            </p>
            {data.applications.length > 0 && (
              <ul className="space-y-2.5">
                {data.applications.map((a) => {
                  const voters = data.votes?.[`ADD:${a.id}`] ?? [];
                  return (
                    <li
                      key={a.id}
                      className="rounded-xl border border-[#FDE68A] bg-[#FFFBEB] p-3.5"
                    >
                      <div className="flex items-center gap-3">
                        <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg bg-white text-[#92400E]">
                          <FontAwesomeIcon icon={faUserClock} className="h-4 w-4" />
                        </span>
                        <div className="min-w-0 flex-1">
                          <p className="text-sm font-semibold text-[#0A1F3A]">{a.id}</p>
                          <p className="truncate text-xs text-[#475569]">{a.organization || a.url}</p>
                        </div>
                        <span className="text-xs font-bold text-[#92400E] tabular-nums">
                          {voters.length}/{data.quorum} suara
                        </span>
                      </div>
                    </li>
                  );
                })}
              </ul>
            )}
            {voteEntries.length > 0 && (
              <div className="mt-4 rounded-lg border border-[#CBD5E1] bg-[#EEF1F4] p-3">
                <p className="mb-1.5 text-xs font-semibold tracking-wide text-[#334155] uppercase">
                  Suara Tercatat
                </p>
                <ul className="space-y-1 text-xs text-[#334155]">
                  {voteEntries.map(([k, voters]) => (
                    <li key={k} className="font-mono">
                      {k} ← {voters.join(", ")}
                    </li>
                  ))}
                </ul>
              </div>
            )}
          </div>
        )}
      </div>
    </Card>
  );
}

function ChainIntegrityVerifier({ nodes }: { nodes: NodeStatus[] }) {
  const availableNodes = nodes.length > 0 ? nodes.map((n) => n.node_id) : ["node1", "node2", "node3"];
  const [selectedNode, setSelectedNode] = useState("");
  const effectiveNode = selectedNode && availableNodes.includes(selectedNode) ? selectedNode : availableNodes[0];

  const [verifying, setVerifying] = useState(false);
  const [result, setResult] = useState<ExplorerVerifyResponse | null>(null);
  const [error, setError] = useState<string | null>(null);

  const runVerify = async () => {
    setVerifying(true);
    setError(null);
    try {
      const r = await explorerApi.verify(effectiveNode);
      setResult(r);
    } catch (e) {
      setResult(null);
      setError(e instanceof ApiError ? e.message : String(e));
    } finally {
      setVerifying(false);
    }
  };

  return (
    <Card>
      <CardHeader
        icon={faShieldHalved}
        title="Periksa Keaslian Ledger (Anti-Manipulasi)"
        subtitle="Membaca seluruh blok dari Blok #0 langsung dari penyimpanan node, menguji ulang seluruh hash, tanda tangan Ed25519, dan aturan smart contract."
      />
      <div className="p-5 space-y-4">
        <div className="flex flex-col gap-3 sm:flex-row sm:items-end">
          <div className="sm:w-64">
            <label htmlFor="verify-node-select" className="mb-1.5 block text-sm font-semibold text-[#0A1F3A]">
              Pilih Node Validator
            </label>
            <Select
              id="verify-node-select"
              value={effectiveNode}
              onChange={(e) => {
                setSelectedNode(e.target.value);
                setResult(null);
                setError(null);
              }}
            >
              {availableNodes.map((id) => (
                <option key={id} value={id}>
                  {id}
                </option>
              ))}
            </Select>
          </div>
          <Button icon={faShieldHalved} loading={verifying} onClick={runVerify}>
            Verifikasi Seluruh Rantai dari Penyimpanan
          </Button>
        </div>

        {result && result.valid && (
          <Alert tone="success" icon={faCircleCheck} title="Integritas Jaringan Terverifikasi Utuh">
            <p className="tabular-nums">
              Seluruh catatan dari Blok #0 hingga Blok #{formatNumber(result.height)} pada node{" "}
              <span className="font-mono font-semibold">{result.node}</span> terverifikasi utuh dan belum pernah diubah.
            </p>
          </Alert>
        )}

        {result && !result.valid && (
          <Alert tone="danger" icon={faTriangleExclamation} title="Peringatan: Manipulasi Data Terdeteksi">
            <p className="font-semibold tabular-nums">
              Terdeteksi perubahan tidak sah pada Blok #{result.first_invalid_height ?? "?"} ({result.error || "Ketidakcocokan hash/tanda tangan"})!
            </p>
          </Alert>
        )}

        {error && (
          <Alert tone="danger" icon={faTriangleExclamation} title="Gagal Memeriksa Node">
            {error}
          </Alert>
        )}
      </div>
    </Card>
  );
}

export function ExplorerView() {
  const router = useRouter();
  const { toast } = useToast();
  const [page, setPage] = useState(0);
  const [query, setQuery] = useState("");
  const [paused, setPaused] = useState(false);
  const [selection, setSelection] = useState<InspectorSelection>(null);

  const pollMs = !paused && page === 0 ? 4000 : undefined;
  const blocks = useApi<Paged<Block>>("/explorer/blocks", {
    query: { limit: PAGE, offset: page * PAGE },
    refreshInterval: pollMs,
  });
  const nodes = useApi<NodeStatus[]>("/explorer/nodes", {
    refreshInterval: paused ? undefined : 4000,
  });
  const validators = useApi<ValidatorsResponse>("/explorer/validators", {
    refreshInterval: paused ? undefined : 4000,
  });

  const lastUpdatedMs = blocks.updatedAt ?? 0;

  const total = blocks.data?.total ?? 0;
  const pages = Math.max(1, Math.ceil(total / PAGE));

  const search = (e: React.FormEvent) => {
    e.preventDefault();
    const q = query.trim().replace(/^#/, "");
    if (!q) return;
    if (/^\d+$/.test(q)) router.push(`/explorer/blocks/${q}`);
    else if (isHex64(q)) router.push(`/explorer/tx/${q.toLowerCase()}`);
    else toast("error", "Format tidak dikenali", "Masukkan nomor blok (mis. 12) atau hash transaksi (64 karakter hex).");
  };

  const items = blocks.data?.items ?? [];
  const nodeList = nodes.data ?? [];

  return (
    <div className="mx-auto max-w-7xl px-4 py-10 sm:px-6 lg:px-8">
      <PageHeader
        icon={faCubes}
        title="Live Explorer & Pemeriksa Integritas"
        description="Pantau antrean pengesahan, rantai blok permanen, kesehatan node validator, dan uji keaslian ledger langsung dari penyimpanan."
      />

      {/* Search bar */}
      <form onSubmit={search} className="mb-8 flex flex-col gap-2.5 sm:flex-row">
        <div className="relative flex-1">
          <FontAwesomeIcon
            icon={faMagnifyingGlass}
            className="absolute top-1/2 left-4 h-4 w-4 -translate-y-1/2 text-[#475569]"
          />
          <Input
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder="Cari nomor blok (mis. 12) atau hash transaksi / ID pembayaran (64 hex)…"
            className="pl-11 font-mono"
          />
        </div>
        <Button type="submit" size="md" icon={faMagnifyingGlass}>
          Telusuri
        </Button>
      </form>

      {/* Conveyor Belt */}
      <div className="mb-4">
        {blocks.error && !blocks.data ? (
          <Card>
            <ErrorState error={blocks.error} onRetry={blocks.refresh} />
          </Card>
        ) : (
          <ConveyorBelt
            blocks={items}
            nodes={nodeList}
            validators={validators.data}
            paused={paused}
            onTogglePause={() => setPaused((p) => !p)}
            lastUpdatedMs={lastUpdatedMs}
            onSelect={setSelection}
            loading={blocks.loading && !blocks.data}
          />
        )}
      </div>

      {/* Pagination for blocks */}
      <div className="mt-3 mb-10 flex flex-wrap items-center justify-between gap-3 px-1 text-sm">
        <span className="font-medium text-[#334155] tabular-nums">
          Halaman {page + 1} dari {pages} · Total {formatNumber(total)} blok tercatat
        </span>
        <div className="flex gap-2">
          <Button
            size="sm"
            variant="secondary"
            icon={faChevronLeft}
            disabled={page === 0}
            onClick={() => setPage((p) => p - 1)}
          >
            Blok Lebih Baru
          </Button>
          <Button
            size="sm"
            variant="secondary"
            iconRight={faChevronRight}
            disabled={page + 1 >= pages}
            onClick={() => setPage((p) => p + 1)}
          >
            Blok Lebih Lama
          </Button>
        </div>
      </div>

      {/* Integrity Verification Panel */}
      <section className="mb-10">
        <ChainIntegrityVerifier nodes={nodeList} />
      </section>

      {/* Network Nodes */}
      <section id="nodes" className="mb-10 scroll-mt-24">
        <div className="mb-4 flex items-center gap-2">
          <FontAwesomeIcon icon={faServer} className="h-4 w-4 text-[#0F766E]" />
          <h2 className="font-heading text-lg font-bold text-[#0A1F3A]">Status Node Jaringan</h2>
        </div>
        <NodeGrid nodesOverride={nodes.data} />
      </section>

      {/* Validators */}
      <section>
        <ValidatorsPanel data={validators.data} error={validators.error} />
      </section>

      {/* Dual-Layer Drawer */}
      <BlockInspectorDrawer selection={selection} onClose={() => setSelection(null)} />
    </div>
  );
}
