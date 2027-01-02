"use client";

import { C, Legend, MetricChart, niceByteMax } from "@/components/Charts";
import { axisPct, axisRate, byteRate, ibytes, pct } from "@/lib/format";
import { useI18n } from "@/lib/i18n";
import type { NodeDetail } from "@/lib/types";
import { cn } from "@/lib/utils";
import { Bar, Panel } from "./common";

const LINE_COLORS = [C.green, C.blue, C.orange, C.purple, C.cyan, C.maroon];

export function DiskTab({ detail: { volumes, disks, current, points } }: { detail: NodeDetail }) {
  const { t } = useI18n();
  const timestamps = points.map((p) => p.ts);
  const name = (i: number) => volumes[i].mount || volumes[i].device;
  // Six lines are as many as can be told apart.
  const biggest = volumes
    .map((_, i) => i)
    .sort((a, b) => volumes[b].total - volumes[a].total)
    .slice(0, LINE_COLORS.length);

  return (
    <div className="space-y-3">
      <Panel title={t("volumes")} legend={volumes.length > 1 && t("volumeCount", { n: volumes.length })}>
        <ul className={cn("grid grid-cols-1 gap-x-8 gap-y-5", volumes.length > 1 && "md:grid-cols-2")}>
          {volumes.map((v, i) => {
            const percent = v.used + v.free > 0 ? (v.used / (v.used + v.free)) * 100 : 0;
            const source = [...new Set([v.device, v.fs])].filter((s) => s && s !== name(i)).join(" · ");
            return (
              <li key={name(i)}>
                <div className="flex items-baseline justify-between gap-3">
                  <span className="min-w-0 truncate text-sm font-semibold" title={name(i)}>
                    {name(i)}
                    <span className="ml-2 text-xs font-normal text-muted-foreground">{source}</span>
                  </span>
                  <span
                    className={cn(
                      "text-sm font-semibold tnum",
                      percent >= 90 ? "text-destructive" : percent >= 70 && "text-warning",
                    )}
                  >
                    {pct(percent)}
                  </span>
                </div>
                <Bar percent={percent} className="my-2 h-2" />
                <div className="flex justify-between gap-3 text-xs text-muted-foreground tnum">
                  <span>
                    {ibytes(v.used)} / {ibytes(v.total)}
                  </span>
                  <span>{t("volumeFree", { n: ibytes(v.free) })}</span>
                </div>
              </li>
            );
          })}
        </ul>
      </Panel>
      <div className={cn("grid grid-cols-1 gap-3", disks.length > 1 && "md:grid-cols-2")}>
        {disks.map((d, i) => (
          <MetricChart
            key={d.name}
            id={`disk-io-${i}`}
            title={
              <>
                {d.name}
                <span className="ml-2 text-xs font-normal text-muted-foreground">
                  {[d.size && ibytes(d.size, 1), d.model].filter(Boolean).join(" · ")}
                </span>
              </>
            }
            legend={
              <Legend
                items={[
                  { color: C.green, name: t("read"), value: byteRate(current?.disks[i]?.read ?? 0) },
                  { color: C.maroon, name: t("write"), value: byteRate(current?.disks[i]?.write ?? 0) },
                ]}
              />
            }
            series={[
              { data: points.map((p) => p.disks[i]?.read ?? null), color: C.green, area: true, name: t("read"), format: byteRate },
              { data: points.map((p) => p.disks[i]?.write ?? null), color: C.maroon, name: t("write"), format: byteRate },
            ]}
            max={niceByteMax(points.flatMap((p) => [p.disks[i]?.read ?? null, p.disks[i]?.write ?? null]), 1024)}
            format={axisRate}
            timestamps={timestamps}
          />
        ))}
      </div>
      {volumes.length > 0 && (
        <MetricChart
          id="disk-usage"
          title={t("volumeTrend")}
          legend={
            <Legend
              items={biggest.map((i, k) => {
                const v = current?.volumes[i];
                return { color: LINE_COLORS[k], name: name(i), value: v == null ? "—" : pct(v) };
              })}
            />
          }
          series={biggest.map((i, k) => ({
            data: points.map((p) => p.volumes[i]),
            color: LINE_COLORS[k],
            area: biggest.length === 1,
            name: name(i),
            format: pct,
          }))}
          max={100}
          format={axisPct}
          timestamps={timestamps}
        />
      )}
    </div>
  );
}
