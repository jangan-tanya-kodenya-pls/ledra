"use client";

import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import {
  faCircleCheck,
  faCircleXmark,
  faCodeFork,
  faCrown,
  faServer,
} from "@fortawesome/free-solid-svg-icons";
import type { NodeStatus } from "@/lib/types";
import { cn, formatNumber, shortHash } from "@/lib/format";
import { useApi } from "@/hooks/useApi";
import { Badge, Card, Skeleton } from "@/components/ui/primitives";
import { ErrorState } from "@/components/ui/feedback";

export function useNodes(refreshInterval: number | undefined = 4000) {
  return useApi<NodeStatus[]>("/explorer/nodes", { refreshInterval });
}

function NodeCard({ node, maxHeight }: { node: NodeStatus; maxHeight: number }) {
  const lagging = node.online && maxHeight - node.height > 1;

  return (
    <Card
      className={cn(
        "relative overflow-hidden p-5",
        !node.online && "bg-[#EEF1F4]/70",
        node.fork_detected && "border-[#FECACA]",
      )}
    >
      {node.leader && node.online && (
        <div className="absolute top-0 right-0 rounded-bl-lg border-b border-l border-[#FDE68A] bg-[#FFFBEB] px-2.5 py-1 text-xs font-bold tracking-wide text-[#92400E] uppercase">
          <FontAwesomeIcon icon={faCrown} className="mr-1 h-2.5 w-2.5" />
          Pemimpin Giliran
        </div>
      )}
      <div className="min-w-0">
        <p className="font-heading flex items-center gap-2 truncate text-base font-semibold text-[#0A1F3A]">
          <FontAwesomeIcon
            icon={faServer}
            className={cn("h-4 w-4 shrink-0", node.online ? "text-[#065F46]" : "text-[#475569]")}
          />
          <span className="truncate">{node.node_id}</span>
        </p>
        <div className="mt-2">
          {node.online ? (
            <Badge tone="emerald" icon={faCircleCheck}>
              Aktif (Online)
            </Badge>
          ) : (
            <Badge tone="rose" icon={faCircleXmark}>
              Tidak Terjangkau
            </Badge>
          )}
        </div>
      </div>

      <dl className="mt-4 grid grid-cols-2 gap-3 text-sm">
        <div>
          <dt className="text-xs font-medium text-[#475569]">Tinggi Blok</dt>
          <dd className={cn("font-mono font-bold tabular-nums", lagging ? "text-[#92400E]" : "text-[#0A1F3A]")}>
            {node.online ? `#${formatNumber(node.height)}` : "-"}
          </dd>
        </div>
        <div className="min-w-0">
          <dt className="text-xs font-medium text-[#475569]">Hash Terakhir</dt>
          <dd className="truncate font-mono text-xs text-[#334155]" title={node.head_hash}>
            {node.online ? shortHash(node.head_hash, 6, 4) : "-"}
          </dd>
        </div>
      </dl>

      {node.fork_detected && (
        <p className="mt-3 flex items-center gap-2 rounded-lg border border-[#FECACA] bg-[#FEF2F2] px-2.5 py-1.5 text-xs font-semibold text-[#991B1B]">
          <FontAwesomeIcon icon={faCodeFork} className="h-3 w-3" />
          Percabangan (fork) terdeteksi
        </p>
      )}
    </Card>
  );
}

export function NodeGrid({
  nodesOverride,
  gridClassName = "grid gap-4 sm:grid-cols-2 lg:grid-cols-3",
}: {
  nodesOverride?: NodeStatus[];
  gridClassName?: string;
}) {
  const hook = useNodes(nodesOverride ? undefined : 4000);
  const data = nodesOverride ?? hook.data;

  if (!nodesOverride && hook.loading && !data) {
    return (
      <div className={gridClassName}>
        {[0, 1, 2].map((i) => (
          <Skeleton key={i} className="h-36" />
        ))}
      </div>
    );
  }
  if (!nodesOverride && hook.error && !data) {
    return (
      <Card>
        <ErrorState error={hook.error} onRetry={hook.refresh} />
      </Card>
    );
  }

  const nodes = data ?? [];
  const maxHeight = Math.max(0, ...nodes.filter((n) => n.online).map((n) => n.height));

  return (
    <div className={gridClassName}>
      {nodes.map((n, i) => (
        <NodeCard key={`${n.node_id}-${i}`} node={n} maxHeight={maxHeight} />
      ))}
    </div>
  );
}
