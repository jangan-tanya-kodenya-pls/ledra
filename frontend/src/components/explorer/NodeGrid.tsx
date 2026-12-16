"use client";

import { useState } from "react";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import {
  faCircleCheck,
  faCodeFork,
  faCrown,
  faServer,
  faShieldHalved,
  faTriangleExclamation,
} from "@fortawesome/free-solid-svg-icons";
import { api, ApiError } from "@/lib/api";
import type { NodeStatus, VerifyChainResult } from "@/lib/types";
import { cn, formatNumber, shortHash } from "@/lib/format";
import { useApi } from "@/hooks/useApi";
import { Badge, Button, Card, Skeleton } from "@/components/ui/primitives";
import { ErrorState } from "@/components/ui/feedback";

export function useNodes(refreshInterval = 3000) {
  return useApi<NodeStatus[]>("/explorer/nodes", { refreshInterval });
}

function NodeCard({ node, maxHeight, verifiable }: { node: NodeStatus; maxHeight: number; verifiable: boolean }) {
  const [verifying, setVerifying] = useState(false);
  const [result, setResult] = useState<VerifyChainResult | null>(null);
  const [error, setError] = useState<string | null>(null);

  const verify = async () => {
    setVerifying(true);
    setError(null);
    try {
      const r = await api<VerifyChainResult>("/explorer/verify", { query: { node: node.node_id } });
      setResult(r);
    } catch (e) {
      setResult(null);
      setError(e instanceof ApiError ? e.message : String(e));
    } finally {
      setVerifying(false);
    }
  };

  const lagging = node.online && maxHeight - node.height > 1;

  return (
    <Card
      className={cn(
        "relative overflow-hidden p-5",
        !node.online && "bg-slate-50",
        node.fork_detected && "border-rose-300",
      )}
    >
      {node.leader && node.online && (
        <div className="absolute top-0 right-0 rounded-bl-xl bg-amber-400 px-2.5 py-1 text-[10px] font-bold tracking-wide text-amber-950 uppercase">
          <FontAwesomeIcon icon={faCrown} className="mr-1 h-2.5 w-2.5" />
          Leader slot
        </div>
      )}
      <div className="flex items-center gap-3">
        <span
          className={cn(
            "flex h-10 w-10 items-center justify-center rounded-xl",
            node.online ? "bg-emerald-50 text-emerald-600" : "bg-slate-200 text-slate-400",
          )}
        >
          <FontAwesomeIcon icon={faServer} className="h-4 w-4" />
        </span>
        <div className="min-w-0">
          <p className="truncate font-semibold text-slate-900">{node.node_id}</p>
          {node.online ? (
            <Badge tone="emerald" pulse className="mt-0.5">
              Online
            </Badge>
          ) : (
            <Badge tone="slate" className="mt-0.5">
              Offline
            </Badge>
          )}
        </div>
      </div>

      <dl className="mt-4 grid grid-cols-2 gap-3 text-sm">
        <div>
          <dt className="text-xs text-slate-500">Height</dt>
          <dd className={cn("font-mono font-semibold", lagging ? "text-amber-600" : "text-slate-900")}>
            {node.online ? `#${formatNumber(node.height)}` : "-"}
          </dd>
        </div>
        <div className="min-w-0">
          <dt className="text-xs text-slate-500">Head hash</dt>
          <dd className="truncate font-mono text-xs text-slate-700" title={node.head_hash}>
            {node.online ? shortHash(node.head_hash, 6, 4) : "-"}
          </dd>
        </div>
      </dl>

      {node.fork_detected && (
        <p className="mt-3 flex items-center gap-2 rounded-lg bg-rose-50 px-2.5 py-1.5 text-xs font-medium text-rose-700">
          <FontAwesomeIcon icon={faCodeFork} className="h-3 w-3" />
          Fork terdeteksi
        </p>
      )}

      {verifiable && (
        <div className="mt-4 border-t border-slate-100 pt-3">
          {result ? (
            result.valid ? (
              <p className="flex items-center gap-2 text-xs font-medium text-emerald-700">
                <FontAwesomeIcon icon={faCircleCheck} className="h-3.5 w-3.5" />
                Chain valid hingga #{formatNumber(result.height)}
              </p>
            ) : (
              <div className="text-xs text-rose-700">
                <p className="flex items-center gap-2 font-semibold">
                  <FontAwesomeIcon icon={faTriangleExclamation} className="h-3.5 w-3.5" />
                  Tamper terdeteksi di block #{result.first_invalid_height}
                </p>
                {result.error && <p className="mt-1 font-mono break-all opacity-80">{result.error}</p>}
              </div>
            )
          ) : error ? (
            <p className="text-xs text-rose-600">{error}</p>
          ) : (
            <p className="text-xs text-slate-500">Verifikasi ulang hash, tanda tangan & kuorum seluruh block.</p>
          )}
          <Button
            size="sm"
            variant="secondary"
            icon={faShieldHalved}
            loading={verifying}
            disabled={!node.online}
            onClick={verify}
            className="mt-2 w-full"
          >
            Verifikasi chain
          </Button>
        </div>
      )}
    </Card>
  );
}

export function NodeGrid({
  verifiable = false,
  gridClassName = "grid gap-4 sm:grid-cols-2 lg:grid-cols-3",
}: {
  verifiable?: boolean;
  gridClassName?: string;
}) {
  const { data, error, loading, refresh } = useNodes();

  if (loading && !data)
    return (
      <div className={gridClassName}>
        {[0, 1, 2].map((i) => (
          <Skeleton key={i} className="h-40" />
        ))}
      </div>
    );
  if (error && !data)
    return (
      <Card>
        <ErrorState error={error} onRetry={refresh} />
      </Card>
    );

  const nodes = data ?? [];
  const maxHeight = Math.max(0, ...nodes.filter((n) => n.online).map((n) => n.height));

  return (
    <div className={gridClassName}>
      {nodes.map((n, i) => (
        <NodeCard key={`${n.node_id}-${i}`} node={n} maxHeight={maxHeight} verifiable={verifiable} />
      ))}
    </div>
  );
}
