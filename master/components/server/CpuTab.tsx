"use client";

import { useEffect, useRef, useState } from "react";
import { C, ChartTip, Legend, MetricChart, niceMax, TimeAxis } from "@/components/Charts";
import type { HistoryPoint } from "@/lib/db";
import { axisPct, pct } from "@/lib/format";
import { useI18n } from "@/lib/i18n";
import type { DetailPoint, NodeDetail, NodeView } from "@/lib/types";
import { Bar, Panel } from "./common";
import { TemperatureChart } from "./OverviewTab";

export function CpuTab({
  node: { host, metrics: m },
  detail: { current, points },
  history,
}: {
  node: NodeView;
  detail: NodeDetail;
  history: HistoryPoint[];
}) {
  const { t } = useI18n();
  const parts = [
    { key: "user", color: C.blue, name: t("cpuUser") },
    { key: "system", color: C.purple, name: t("cpuSystem") },
    { key: "steal", color: C.maroon, name: "Steal", hint: t("cpuStealHint") },
    { key: "iowait", color: C.orange, name: t("cpuIowait"), hint: t("cpuIowaitHint") },
  ] as const;
  const split = points.filter((p) => p.cpu);
  const totals = split.map((p) => parts.reduce((sum, { key }) => sum + p.cpu![key], 0));
  const load = (v: number) => v.toFixed(2);

  return (
    <div className="space-y-3">
      {split.length > 0 && (
        <MetricChart
          id="cpu-split"
          title={t("cpuSplit")}
          legend={
            <Legend items={parts.map((p) => ({ ...p, value: current?.cpu ? pct(current.cpu[p.key]) : "—" }))} />
          }
          stacked
          series={parts.map(({ key, color, name }) => ({
            data: split.map((p) => p.cpu![key]),
            color,
            name,
            format: pct,
          }))}
          max={Math.min(100, niceMax(totals, 10))}
          format={axisPct}
          height={200}
          timestamps={split.map((p) => p.ts)}
        />
      )}
      {current && current.cores.length > 0 && <Cores current={current} points={points} />}
      <div className="grid grid-cols-1 gap-3 md:grid-cols-2 md:[&>:only-child]:col-span-2">
        <MetricChart
          id="cpu-load"
          title={t("load")}
          legend={
            <>
              <span className="text-foreground">
                {load(m.load1)} / {load(m.load5)} / {load(m.load15)}
              </span>
              <br />
              {t("loadFull", { n: host.cpuCores })}
            </>
          }
          series={[
            { data: history.map((p) => p.load1 ?? null), color: C.green, area: true, name: t("load"), format: load },
          ]}
          max={niceMax(history.map((p) => p.load1 ?? null), 1)}
          format={(v) => String(Number(v.toFixed(2)))}
          timestamps={history.map((p) => p.ts)}
        />
        <TemperatureChart id="cpu-temp" current={m.cpuTemp ?? 0} points={history} />
      </div>
    </div>
  );
}

function Cores({ current, points }: { current: DetailPoint; points: DetailPoint[] }) {
  const { t } = useI18n();
  const busiest = current.cores.indexOf(Math.max(...current.cores));
  return (
    <Panel
      title={t("perCore")}
      legend={
        current.cores.length > 1 && (
          <>
            {t("busiestCore")} <span className="font-semibold text-foreground">#{busiest} {pct(current.cores[busiest])}</span>
          </>
        )
      }
    >
      <ul className="mb-5 grid grid-cols-[repeat(auto-fill,minmax(116px,1fr))] gap-x-5 gap-y-1.5 text-[11px] tnum">
        {current.cores.map((v, i) => (
          <li key={i} className="flex items-center gap-2">
            <span className="w-6 shrink-0 text-muted-foreground">#{i}</span>
            <Bar percent={v} className="flex-1" />
            <span className="w-10 shrink-0 text-right">{pct(v)}</span>
          </li>
        ))}
      </ul>
      <Heatmap points={points.filter((p) => p.cores.length === current.cores.length)} />
    </Panel>
  );
}

// heat goes from the card's own dark through blue to near white. The curve
// lifts low values, where most servers live.
function heat(percent: number): [number, number, number] {
  const stops = [
    [24, 24, 27],
    [37, 99, 235],
    [224, 236, 255],
  ];
  const at = 2 * Math.min(1, percent / 100) ** 0.6;
  const i = Math.min(1, Math.floor(at));
  const mix = (c: number) => Math.round(stops[i][c] + (stops[i + 1][c] - stops[i][c]) * (at - i));
  return [mix(0), mix(1), mix(2)];
}

const ROW_PX = 22;
const MAX_HEIGHT_PX = 240;

// Heatmap has a row per core and a column per sample. One canvas pixel is one
// cell and CSS scales it up, which stays cheap with 48 cores and 600 samples.
function Heatmap({ points }: { points: DetailPoint[] }) {
  const { t } = useI18n();
  const canvas = useRef<HTMLCanvasElement>(null);
  const [cell, setCell] = useState<{ i: number; core: number } | null>(null);
  const cores = points[0]?.cores.length ?? 0;

  useEffect(() => {
    const ctx = canvas.current?.getContext("2d");
    if (!ctx || cores === 0) return;
    const image = ctx.createImageData(points.length, cores);
    points.forEach((p, i) => {
      p.cores.forEach((v, core) => image.data.set([...heat(v), 255], (core * points.length + i) * 4));
    });
    ctx.putImageData(image, 0, 0);
  }, [points, cores]);

  if (points.length < 2) return null;
  const point = cell && points[cell.i];
  function pick(x: number, y: number, target: HTMLElement) {
    const r = target.getBoundingClientRect();
    const at = (v: number, size: number, n: number) => Math.min(n - 1, Math.max(0, Math.floor((v / size) * n)));
    setCell({ i: at(x - r.left, r.width, points.length), core: at(y - r.top, r.height, cores) });
  }

  return (
    <>
      <div
        className="relative cursor-crosshair touch-pan-y"
        onMouseMove={(e) => pick(e.clientX, e.clientY, e.currentTarget)}
        onMouseLeave={() => setCell(null)}
        onTouchStart={(e) => pick(e.touches[0].clientX, e.touches[0].clientY, e.currentTarget)}
        onTouchMove={(e) => pick(e.touches[0].clientX, e.touches[0].clientY, e.currentTarget)}
        onTouchEnd={() => setCell(null)}
      >
        <canvas
          ref={canvas}
          width={points.length}
          height={cores}
          role="img"
          aria-label={t("perCore")}
          className="block w-full rounded-sm [image-rendering:pixelated]"
          style={{ height: Math.min(cores * ROW_PX, MAX_HEIGHT_PX) }}
        />
        {point && (
          <ChartTip
            pos={((cell.i + 0.5) / points.length) * 100}
            ts={point.ts}
            rows={[{ color: `rgb(${heat(point.cores[cell.core])})`, name: `#${cell.core}`, value: pct(point.cores[cell.core]) }]}
          />
        )}
      </div>
      <TimeAxis timestamps={points.map((p) => p.ts)} count={7} />
      <div className="mt-3 flex items-center justify-end gap-2 text-[10px] text-muted-foreground tnum">
        0%
        <span
          className="h-2 w-28 rounded-sm"
          style={{ background: `linear-gradient(to right, ${[0, 10, 25, 50, 75, 100].map((v) => `rgb(${heat(v)}) ${v}%`).join(",")})` }}
        />
        100%
      </div>
    </>
  );
}
