"use client";

import { useState } from "react";
import { BandwidthChart, C, ChartTip, Legend, MetricChart, niceByteMax, ValueAxis } from "@/components/Charts";
import type { HistoryPoint } from "@/lib/db";
import { axisBytes, axisRate, byteRate, datetime, ibytes } from "@/lib/format";
import { useI18n } from "@/lib/i18n";
import type { NodeDetail, NodeView, Traffic } from "@/lib/types";
import { cn } from "@/lib/utils";
import { ChartSkeleton, Panel, SignInNotice } from "./common";
import { NodeLatency } from "./NodeLatency";
import { ConnectionsChart } from "./OverviewTab";
import { useLive } from "@/components/useLive";

const TRAFFIC_POLL_MS = 60_000;

export function NetworkTab({
  node,
  points,
  detail,
  guest,
  query,
  pollMs,
}: {
  node: NodeView;
  points: HistoryPoint[];
  detail: NodeDetail | null; // null for guests and old nodes
  guest: boolean;
  query: string;
  pollMs: number;
}) {
  const { t } = useI18n();
  const { metrics: m } = node;
  const { data: traffic } = useLive<Traffic>(`/api/nodes/${encodeURIComponent(node.id)}/traffic`, TRAFFIC_POLL_MS);
  const nics = detail?.nics ?? [];
  const rates = (up: number, down: number) => (
    <Legend
      items={[
        { color: C.cyan, name: t("mUp"), value: byteRate(up) },
        { color: C.orange, name: t("mDown"), value: byteRate(down) },
      ]}
    />
  );

  return (
    <div className="space-y-3">
      <BandwidthChart
        title={
          <>
            {t("chBandwidth")}
            {nics.length === 1 && <span className="ml-2 text-xs font-normal text-muted-foreground">{nics[0]}</span>}
          </>
        }
        legend={rates(m.netUpSpeed, m.netDownSpeed)}
        up={points.map((p) => p.netUp)}
        down={points.map((p) => p.netDown)}
        names={[t("mUp"), t("mDown")]}
        timestamps={points.map((p) => p.ts)}
        fmt={axisRate}
      />
      {detail && nics.length > 1 && (
        <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
          {nics.map((name, i) => {
            const up = detail.points.map((p) => p.nics[i]?.up ?? null);
            const down = detail.points.map((p) => p.nics[i]?.down ?? null);
            const now = detail.current?.nics[i];
            return (
              <MetricChart
                key={name}
                id={`nic-${i}`}
                title={name}
                legend={rates(now?.up ?? 0, now?.down ?? 0)}
                series={[
                  { data: up, color: C.cyan, area: true, name: t("mUp"), format: byteRate },
                  { data: down, color: C.orange, name: t("mDown"), format: byteRate },
                ]}
                max={niceByteMax([...up, ...down], 1024)}
                format={axisRate}
                timestamps={detail.points.map((p) => p.ts)}
              />
            );
          })}
        </div>
      )}
      {traffic ? <TrafficPanels traffic={traffic} /> : <ChartSkeleton />}
      <ConnectionsChart id="net-conn" node={node} points={points} />
      {guest ? <SignInNotice /> : <NodeLatency nodeId={node.id} query={query} pollMs={pollMs} />}
    </div>
  );
}

const DAY_MS = 86_400_000;
const DAYS = 30;
const HEIGHT = 150;

function TrafficPanels({ traffic }: { traffic: Traffic }) {
  const { t } = useI18n();
  const [hover, setHover] = useState<number | null>(null);
  const byDay = new Map(traffic.days.map((d) => [d.day, d]));
  const days = Array.from({ length: DAYS }, (_, i) => {
    const day = datetime(Date.now() - (DAYS - 1 - i) * DAY_MS).slice(0, 10);
    return byDay.get(day) ?? { day, sent: 0, recv: 0 };
  });
  const today = days[DAYS - 1];
  const max = niceByteMax(days.map((d) => d.sent + d.recv), 1024);
  const row = "grid grid-cols-[1fr_repeat(3,minmax(4.25rem,auto))] gap-x-2 whitespace-nowrap";

  return (
    <div className="grid grid-cols-1 gap-3 lg:grid-cols-[2fr_1fr]">
      <Panel
        title={t("trafficDaily")}
        legend={
          <Legend
            items={[
              { color: C.cyan, name: `${t("today")} ${t("mUp")}`, value: ibytes(today.sent) },
              { color: C.orange, name: t("mDown"), value: ibytes(today.recv) },
            ]}
          />
        }
      >
        <ValueAxis max={max} format={axisBytes} height={HEIGHT}>
          <div className="relative" onMouseLeave={() => setHover(null)}>
            {[0, 50].map((top) => (
              <div key={top} className="absolute inset-x-0 border-t border-dashed border-border" style={{ top: `${top}%` }} />
            ))}
            <div className="relative flex items-end border-b border-border" style={{ height: HEIGHT }}>
              {days.map((d, i) => (
                <div
                  key={d.day}
                  className={cn("flex h-full flex-1 flex-col justify-end px-px sm:px-[3px]", hover === i && "bg-secondary/60")}
                  onMouseEnter={() => setHover(i)}
                  onTouchStart={() => setHover(i)}
                >
                  <div className="rounded-t-[2px]" style={{ height: `${(d.sent / max) * 100}%`, background: C.cyan }} />
                  <div style={{ height: `${(d.recv / max) * 100}%`, background: C.orange }} />
                </div>
              ))}
            </div>
            {hover !== null && (
              <ChartTip
                pos={((hover + 0.5) / DAYS) * 100}
                title={days[hover].day}
                rows={[
                  { color: C.cyan, name: t("mUp"), value: ibytes(days[hover].sent) },
                  { color: C.orange, name: t("mDown"), value: ibytes(days[hover].recv) },
                  { color: "transparent", name: t("trafficSum"), value: ibytes(days[hover].sent + days[hover].recv) },
                ]}
              />
            )}
          </div>
          <div className="mt-1.5 flex justify-between text-[10px] leading-3 text-muted-foreground tnum">
            {[0, 15, DAYS - 1].map((i) => (
              <span key={i}>{days[i].day.slice(5)}</span>
            ))}
          </div>
        </ValueAxis>
      </Panel>
      <Panel title={t("trafficMonthly")}>
        {traffic.months.length === 0 ? (
          <p className="text-sm text-muted-foreground">{t("trafficNone")}</p>
        ) : (
          <div className="text-xs tnum">
            <div className={cn(row, "pb-2 text-muted-foreground")}>
              <span>{t("month")}</span>
              <span className="text-right">{t("mUp")}</span>
              <span className="text-right">{t("mDown")}</span>
              <span className="text-right">{t("trafficSum")}</span>
            </div>
            {traffic.months.map((v) => (
              <div key={v.month} className={cn(row, "border-t border-border py-2")}>
                <span>
                  {v.month}
                  {!v.from.endsWith("-01") && (
                    <span className="block text-[10px] text-muted-foreground">{t("since", { d: v.from.slice(5) })}</span>
                  )}
                </span>
                <span className="text-right">{ibytes(v.sent, 1)}</span>
                <span className="text-right">{ibytes(v.recv, 1)}</span>
                <span className="text-right font-semibold">{ibytes(v.sent + v.recv, 1)}</span>
              </div>
            ))}
          </div>
        )}
      </Panel>
    </div>
  );
}
