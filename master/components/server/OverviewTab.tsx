"use client";

import { C, Legend, MetricChart, niceByteMax, niceMax } from "@/components/Charts";
import type { HistoryPoint } from "@/lib/db";
import { axisPct, axisRate, byteRate, ibytes, pct } from "@/lib/format";
import { useI18n } from "@/lib/i18n";
import type { NodeView } from "@/lib/types";
import { TabLink, type Tab } from "./common";

const celsius = (v: number) => `${v.toFixed(1)}°C`;

// Everything at a glance. Each title opens the tab that breaks it down.
export function OverviewTab({
  node: { host, metrics: m },
  points,
  onOpen,
}: {
  node: NodeView;
  points: HistoryPoint[];
  onOpen: (tab: Tab) => void;
}) {
  const { t } = useI18n();
  const timestamps = points.map((p) => p.ts);
  const swapPct = (used: number) => (host.swapTotal > 0 ? (used / host.swapTotal) * 100 : 0);
  const gpus = m.gpus ?? [];
  const gpuSeries = [
    ...(gpus.some((g) => g.usage != null)
      ? [{ data: points.map((p) => p.gpu), color: C.green, area: true, name: t("gpuUsage"), format: pct }]
      : []),
    ...(gpus.some((g) => g.temp != null)
      ? [{ data: points.map((p) => p.gpuTemp ?? null), color: C.maroon, name: t("gpuTemp"), format: celsius }]
      : []),
  ];

  return (
    <div className="grid grid-cols-1 gap-3 md:grid-cols-2 lg:grid-cols-3">
      <MetricChart
        id="o-cpu"
        title={<TabLink onClick={() => onOpen("cpu")}>CPU</TabLink>}
        legend={<span className="text-foreground">{pct(m.cpuUsage)}</span>}
        series={[{ data: points.map((p) => p.cpu), color: C.blue, area: true, name: "CPU", format: pct }]}
        max={100}
        format={axisPct}
        timestamps={timestamps}
      />
      <MetricChart
        id="o-mem"
        title={<TabLink onClick={() => onOpen("memory")}>{t("chMemSwap")}</TabLink>}
        legend={
          <>
            <span className="text-foreground">
              {pct(m.memPercent)} / {pct(swapPct(m.swapUsed))}
            </span>
            <br />
            {ibytes(m.memUsed)} / {ibytes(host.memTotal)}
          </>
        }
        series={[
          { data: points.map((p) => p.memPct), color: C.purple, area: true, name: t("memory"), format: pct },
          { data: points.map((p) => swapPct(p.swapUsed)), color: C.cyan, name: "Swap", format: pct },
        ]}
        max={100}
        format={axisPct}
        timestamps={timestamps}
      />
      <MetricChart
        id="o-disk"
        title={<TabLink onClick={() => onOpen("disk")}>{t("disk")}</TabLink>}
        legend={
          <>
            <span className="text-foreground">{pct(m.diskPercent)}</span>
            <br />
            {ibytes(m.diskUsed)} / {ibytes(host.diskTotal)}
          </>
        }
        series={[{ data: points.map((p) => p.diskPct), color: C.green, area: true, name: t("disk"), format: pct }]}
        max={100}
        format={axisPct}
        timestamps={timestamps}
      />
      <MetricChart
        id="o-net"
        title={<TabLink onClick={() => onOpen("network")}>{t("tabNetwork")}</TabLink>}
        legend={
          <Legend
            items={[
              { color: C.cyan, name: t("mUp"), value: byteRate(m.netUpSpeed) },
              { color: C.orange, name: t("mDown"), value: byteRate(m.netDownSpeed) },
            ]}
          />
        }
        series={[
          { data: points.map((p) => p.netUp), color: C.cyan, area: true, name: t("mUp"), format: byteRate },
          { data: points.map((p) => p.netDown), color: C.orange, name: t("mDown"), format: byteRate },
        ]}
        max={niceByteMax(points.flatMap((p) => [p.netUp, p.netDown]), 1024)}
        format={axisRate}
        timestamps={timestamps}
      />
      <MetricChart
        id="o-io"
        title={<TabLink onClick={() => onOpen("disk")}>{t("diskIo")}</TabLink>}
        legend={
          <Legend
            items={[
              { color: C.green, name: t("read"), value: byteRate(m.diskReadSpeed) },
              { color: C.maroon, name: t("write"), value: byteRate(m.diskWriteSpeed) },
            ]}
          />
        }
        series={[
          { data: points.map((p) => p.diskR), color: C.green, area: true, name: t("read"), format: byteRate },
          { data: points.map((p) => p.diskW), color: C.maroon, name: t("write"), format: byteRate },
        ]}
        max={niceByteMax(points.flatMap((p) => [p.diskR, p.diskW]), 1024)}
        format={axisRate}
        timestamps={timestamps}
      />
      <ConnectionsChart id="o-conn" node={{ metrics: m }} points={points} />
      <TemperatureChart id="o-temp" current={m.cpuTemp ?? 0} points={points} />
      {gpuSeries.length > 0 && (
        <MetricChart
          id="o-gpu"
          title={t("gpu")}
          legend={gpus.map((g, i) => (
            <span key={i} className="block text-foreground" title={host.gpus?.[i]?.name}>
              {[g.usage != null && pct(g.usage), g.temp != null && celsius(g.temp)].filter(Boolean).join(" · ") || "—"}
            </span>
          ))}
          // Percent and degrees share the 0-100 axis.
          series={gpuSeries}
          max={100}
          format={(v) => String(v)}
          timestamps={timestamps}
        />
      )}
    </div>
  );
}

export function ConnectionsChart({
  id,
  node: { metrics: m },
  points,
}: {
  id: string;
  node: Pick<NodeView, "metrics">;
  points: HistoryPoint[];
}) {
  const { t } = useI18n();
  const whole = (v: number) => String(Math.round(v));
  return (
    <MetricChart
      id={id}
      title={t("chConns")}
      legend={
        <Legend
          items={[
            { color: C.cyan, name: "TCP", value: String(m.tcpConns) },
            { color: C.purple, name: "UDP", value: String(m.udpConns ?? 0) },
          ]}
        />
      }
      series={[
        { data: points.map((p) => p.tcp), color: C.cyan, area: true, name: "TCP", format: whole },
        { data: points.map((p) => p.udp), color: C.purple, name: "UDP", format: whole },
      ]}
      max={niceMax(points.flatMap((p) => [p.tcp, p.udp]), 10)}
      format={whole}
      timestamps={points.map((p) => p.ts)}
    />
  );
}

// Nothing without a sensor, which is most virtual machines.
export function TemperatureChart({ id, current, points }: { id: string; current: number; points: HistoryPoint[] }) {
  const { t } = useI18n();
  const data = points.map((p) => p.cpuTemp || null);
  if (current <= 0 && data.every((v) => v === null)) return null;
  return (
    <MetricChart
      id={id}
      title={t("chCpuTemp")}
      legend={<span className="text-foreground">{celsius(current)}</span>}
      series={[{ data, color: C.maroon, area: true, name: t("chCpuTemp"), format: celsius }]}
      max={Math.max(100, ...data.map((v) => v ?? 0))}
      format={(v) => `${Math.round(v)}°C`}
      timestamps={points.map((p) => p.ts)}
    />
  );
}
