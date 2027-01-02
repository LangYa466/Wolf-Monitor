"use client";

import { C, MetricChart } from "@/components/Charts";
import { axisBytes, ibytes, pct } from "@/lib/format";
import { useI18n } from "@/lib/i18n";
import type { DetailPoint, NodeDetail, NodeView } from "@/lib/types";
import { Panel } from "./common";

export function MemoryTab({
  node: { host, metrics: m },
  detail: { current, points },
}: {
  node: NodeView;
  detail: NodeDetail;
}) {
  const { t } = useI18n();
  const total = host.memTotal;
  const share = (v: number) => (total > 0 ? (v / total) * 100 : 0);
  const free = ({ memory: v }: DetailPoint) => Math.max(0, total - v.programs - v.arc - v.cache);
  const hasArc = points.some((p) => p.memory.arc > 0);
  const parts = [
    { color: C.purple, name: t("memPrograms"), of: (p: DetailPoint) => p.memory.programs },
    ...(hasArc ? [{ color: C.cyan, name: t("memArc"), hint: t("memCacheHint"), of: (p: DetailPoint) => p.memory.arc }] : []),
    { color: C.blue, name: t("memCache"), hint: t("memCacheHint"), of: (p: DetailPoint) => p.memory.cache },
  ];
  const timestamps = points.map((p) => p.ts);

  return (
    <div className="space-y-3">
      {current && (
        <Panel title={t("memNow")} legend={ibytes(total)}>
          <div className="flex h-5 overflow-hidden rounded bg-secondary">
            {parts.map((p) => (
              <div key={p.name} title={p.name} style={{ width: `${share(p.of(current))}%`, background: p.color }} />
            ))}
          </div>
          <dl className="mt-4 grid grid-cols-2 gap-x-6 gap-y-3 text-sm sm:grid-cols-4">
            {[...parts, { color: "hsl(var(--secondary))", name: t("memFree"), hint: undefined, of: free }].map((p) => (
              <div key={p.name} title={p.hint}>
                <dt className="flex items-center gap-1.5 text-xs text-muted-foreground">
                  <span className="size-2 rounded-[2px]" style={{ background: p.color }} />
                  {p.name}
                </dt>
                <dd className="mt-0.5 font-semibold tnum">
                  {ibytes(p.of(current))}{" "}
                  <span className="text-xs font-normal text-muted-foreground">{pct(share(p.of(current)))}</span>
                </dd>
              </div>
            ))}
          </dl>
        </Panel>
      )}
      <MetricChart
        id="mem-split"
        title={t("memTrend")}
        stacked
        series={parts.map(({ color, name, of }) => ({ data: points.map(of), color, name, format: (v: number) => ibytes(v) }))}
        max={total}
        format={axisBytes}
        height={200}
        timestamps={timestamps}
      />
      {host.swapTotal > 0 ? (
        <MetricChart
          id="mem-swap"
          title="Swap"
          legend={
            <>
              <span className="text-foreground">{pct((m.swapUsed / host.swapTotal) * 100)}</span>
              <br />
              {ibytes(m.swapUsed)} / {ibytes(host.swapTotal)}
            </>
          }
          series={[
            { data: points.map((p) => p.memory.swap), color: C.cyan, area: true, name: "Swap", format: (v) => ibytes(v) },
          ]}
          max={host.swapTotal}
          format={axisBytes}
          timestamps={timestamps}
        />
      ) : (
        <p className="py-2 text-center text-xs text-muted-foreground">{t("noSwap")}</p>
      )}
    </div>
  );
}
