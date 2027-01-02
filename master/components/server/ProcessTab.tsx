"use client";

import { useState } from "react";
import { C, MetricChart, niceMax } from "@/components/Charts";
import { SegmentedControl } from "@/components/ui/segmented";
import type { HistoryPoint } from "@/lib/db";
import { datetime, ibytes, pct } from "@/lib/format";
import { useI18n } from "@/lib/i18n";
import type { NodeDetail, NodeView, ProcessInfo } from "@/lib/types";
import { cn } from "@/lib/utils";
import { Panel } from "./common";

// Nodes send their ten busiest and ten biggest programs, so either order is
// right only this far down.
const SHOWN = 10;

export function ProcessTab({
  node: { host, metrics: m },
  detail: { processes, processesAt },
  history,
}: {
  node: NodeView;
  detail: NodeDetail;
  history: HistoryPoint[];
}) {
  const { t } = useI18n();
  const [by, setBy] = useState<"cpu" | "memory">("cpu");
  const rows = [...processes].sort((a, b) => b[by] - a[by] || b.memory - a.memory).slice(0, SHOWN);
  const peak = (key: "cpu" | "memory") => Math.max(...rows.map((p) => p[key]), 1);
  const whole = (v: number) => String(Math.round(v));
  const value = (p: ProcessInfo, key: "cpu" | "memory", text: string, sub?: string) => (
    <td className="whitespace-nowrap py-2 pl-3 text-right text-[13px] tnum sm:pl-4 sm:text-sm">
      <span className={cn(key === by && "font-semibold")}>{text}</span>
      {sub && <span className="ml-1.5 hidden text-xs text-muted-foreground sm:inline">{sub}</span>}
      <div className="mt-1 h-1 rounded-full bg-secondary">
        <div
          className={cn("ml-auto h-full rounded-full", key === by ? "bg-primary" : "bg-muted-foreground/40")}
          style={{ width: `${(p[key] / peak(key)) * 100}%` }}
        />
      </div>
    </td>
  );

  return (
    <div className="space-y-3">
      <Panel
        title={
          <SegmentedControl
            value={by}
            onChange={setBy}
            size="sm"
            variant="card"
            options={[
              { value: "cpu", label: t("byCpu") },
              { value: "memory", label: t("byMemory") },
            ]}
          />
        }
        legend={
          <>
            {t("procCpuHint")}
            {processesAt > 0 && <span className="block">{t("updatedAt", { t: datetime(processesAt).slice(11) })}</span>}
          </>
        }
      >
        {rows.length === 0 ? (
          <p className="py-10 text-center text-sm text-muted-foreground">{t("procNone")}</p>
        ) : (
          <table className="w-full table-fixed text-sm">
            <thead className="text-xs text-muted-foreground">
              <tr>
                <th className="pb-2 text-left font-normal">{t("program")}</th>
                <th className="w-[22%] pb-2 text-right font-normal sm:w-[26%]">CPU</th>
                <th className="w-[27%] pb-2 text-right font-normal sm:w-[26%]">{t("memory")}</th>
              </tr>
            </thead>
            <tbody>
              {rows.map((p) => (
                <tr key={`${p.name}\n${p.container ?? ""}`} className="border-t border-border align-top">
                  <td className="py-2">
                    <div className="truncate font-medium" title={p.name}>
                      {p.name}
                      {p.count > 1 && <span className="ml-1.5 text-xs font-normal text-muted-foreground">×{p.count}</span>}
                    </div>
                    <div className="truncate text-xs text-muted-foreground" title={p.container}>
                      {[p.container, p.pid && `PID ${p.pid}`].filter(Boolean).join(" · ") || t("procMany", { n: p.count })}
                    </div>
                  </td>
                  {value(p, "cpu", pct(p.cpu))}
                  {value(p, "memory", ibytes(p.memory, 1), pct((p.memory / host.memTotal) * 100))}
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </Panel>
      <MetricChart
        id="proc-count"
        title={t("chProcesses")}
        legend={<span className="text-foreground">{m.procs}</span>}
        series={[
          { data: history.map((p) => p.procs ?? null), color: C.maroon, area: true, name: t("chProcesses"), format: whole },
        ]}
        max={niceMax(history.map((p) => p.procs ?? null), 10)}
        format={whole}
        timestamps={history.map((p) => p.ts)}
      />
    </div>
  );
}
