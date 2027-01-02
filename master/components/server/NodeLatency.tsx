"use client";

import { C, MetricChart, niceMax } from "@/components/Charts";
import { useI18n } from "@/lib/i18n";
import type { PingTask } from "@/lib/types";
import { useLive } from "@/components/useLive";

interface Latency {
  tasks: PingTask[];
  byTask: Record<string, { ts: number; latencyMs: number; success: boolean }[]>;
}

const ms = (v: number) => `${v.toFixed(1)} ms`;

function latColor(v: number): string {
  if (v >= 250) return "text-destructive";
  if (v >= 120) return "text-warning";
  return "text-success";
}

// NodeLatency charts every ping task this node takes part in. A failed probe
// leaves a gap, and the legend says so when it was the latest one.
export function NodeLatency({ nodeId, query, pollMs }: { nodeId: string; query: string; pollMs: number }) {
  const { t } = useI18n();
  const { data } = useLive<Latency>(`/api/nodes/${encodeURIComponent(nodeId)}/latency${query}`, pollMs);
  const tasks = (data?.tasks ?? [])
    .filter((task) => data!.byTask[task.id]?.length)
    .sort((a, b) => a.name.localeCompare(b.name));
  if (tasks.length === 0) return null;

  return (
    <div>
      <h2 className="mb-2 mt-5 text-[15px] font-semibold tracking-tight">{t("ownLatency")}</h2>
      <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
        {tasks.map((task) => {
          const points = data!.byTask[task.id];
          const last = points[points.length - 1];
          const values = points.map((p) => (p.success ? p.latencyMs : null));
          return (
            <MetricChart
              key={task.id}
              id={`lat-${task.id}`}
              title={
                <span className="inline-flex flex-wrap items-baseline gap-x-2">
                  {task.name}
                  <span className="text-xs font-normal text-muted-foreground" title={task.target}>
                    {task.target}
                  </span>
                </span>
              }
              legend={
                last.success ? (
                  <span className={latColor(last.latencyMs)}>{ms(last.latencyMs)}</span>
                ) : (
                  <span className="text-destructive">{t("timeout")}</span>
                )
              }
              series={[{ data: values, color: C.cyan, area: true, name: task.name, format: ms }]}
              max={niceMax(values, 1)}
              format={(v) => `${Number(v.toFixed(1))} ms`}
              timestamps={points.map((p) => p.ts)}
            />
          );
        })}
      </div>
    </div>
  );
}
