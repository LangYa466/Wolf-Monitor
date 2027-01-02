"use client";

import * as React from "react";
import { cn } from "@/lib/utils";
import { datetime } from "@/lib/format";

// Chart palette — explicit hsl() literals so they resolve as SVG fill/stroke.
export const C = {
  blue: "hsl(217 91% 60%)",
  green: "hsl(142 71% 45%)",
  purple: "hsl(265 85% 66%)",
  maroon: "hsl(350 65% 52%)",
  cyan: "hsl(190 85% 55%)",
  orange: "hsl(28 95% 58%)",
};

// A single plotted series. `area` fills the region under the line. `name` and
// `format` drive the hover tooltip. A null breaks the line.
export type Series = {
  data: (number | null)[];
  color: string; // CSS color (hsl(var(--x)) or hex)
  area?: boolean;
  name: string;
  format: (v: number) => string;
};

function clamp(v: number, lo: number, hi: number): number {
  return Math.max(lo, Math.min(hi, v));
}

const MINUTE = 60_000;

// timeTicks labels up to `count` evenly spaced samples, as finely as the span
// needs: seconds within minutes, dates across days.
function timeTicks(timestamps: number[], count: number): { pos: number; label: string }[] {
  const n = timestamps.length;
  if (n === 0) return [];
  const span = timestamps[n - 1] - timestamps[0];
  const [from, to] = span < 15 * MINUTE ? [11, 19] : span < 36 * 60 * MINUTE ? [11, 16] : [5, 10];
  const ticks = Math.min(count, n);
  return Array.from({ length: ticks }, (_, k) => {
    const pos = ticks === 1 ? 1 : k / (ticks - 1);
    return { pos: pos * 100, label: datetime(timestamps[Math.round(pos * (n - 1))]).slice(from, to) };
  });
}

// TimeAxis keeps the outer labels inside the plot and drops every other one on
// phones.
export function TimeAxis({ timestamps, count }: { timestamps: number[]; count: number }) {
  const ticks = timeTicks(timestamps, count);
  return (
    <div className="relative mt-1.5 h-3 text-[10px] leading-3 text-muted-foreground tnum">
      {ticks.map((tk, k) => (
        <span
          key={k}
          className={cn(
            "absolute whitespace-nowrap",
            count > 3 && k % 2 === 1 && k !== ticks.length - 1 && "hidden sm:inline",
            k === ticks.length - 1 ? "-translate-x-full" : k > 0 && "-translate-x-1/2",
          )}
          style={{ left: `${tk.pos}%` }}
        >
          {tk.label}
        </span>
      ))}
    </div>
  );
}

// usePointer maps the mouse or a finger over an element to a sample index. Moves
// are coalesced per frame so long ranges stay smooth.
function usePointer(n: number) {
  const ref = React.useRef<HTMLDivElement>(null);
  const frame = React.useRef<number | null>(null);
  const [idx, setIdx] = React.useState<number | null>(null);
  React.useEffect(() => () => {
    if (frame.current != null) cancelAnimationFrame(frame.current);
  }, []);
  const pick = (clientX: number) => {
    if (frame.current != null) cancelAnimationFrame(frame.current);
    frame.current = requestAnimationFrame(() => {
      frame.current = null;
      const rect = ref.current?.getBoundingClientRect();
      if (!rect || n === 0) return;
      setIdx(Math.round(clamp((clientX - rect.left) / rect.width, 0, 1) * (n - 1)));
    });
  };
  const leave = () => {
    if (frame.current != null) cancelAnimationFrame(frame.current);
    frame.current = null;
    setIdx(null);
  };
  return {
    idx: idx != null && idx < n ? idx : null,
    bind: {
      ref,
      onMouseMove: (e: React.MouseEvent) => pick(e.clientX),
      onMouseLeave: leave,
      onTouchStart: (e: React.TouchEvent) => pick(e.touches[0].clientX),
      onTouchMove: (e: React.TouchEvent) => pick(e.touches[0].clientX),
      onTouchEnd: leave,
    },
  };
}

// ChartTip is the box next to the guide line, headed by a time or any title.
export function ChartTip({
  pos,
  ts,
  title = ts == null ? undefined : datetime(ts).slice(5),
  rows,
}: {
  pos: number; // 0..100
  ts?: number;
  title?: string;
  rows: { color: string; name: string; value: string }[];
}) {
  return (
    <>
      <div
        className="pointer-events-none absolute inset-y-0 z-10 w-px bg-muted-foreground/50"
        style={{ left: `${pos}%` }}
      />
      <div
        className={cn(
          "pointer-events-none absolute top-1 z-20 rounded-md border border-border bg-popover px-2.5 py-1.5 shadow-lg",
          pos > 50 ? "-translate-x-full" : "",
        )}
        style={{ left: `calc(${pos}% ${pos > 50 ? "- 8px" : "+ 8px"})` }}
      >
        {title && <div className="mb-1 whitespace-nowrap text-[10px] text-muted-foreground tnum">{title}</div>}
        {rows.map((r, i) => (
          <div key={i} className="flex items-center gap-2 whitespace-nowrap text-[11px] tnum">
            <span className="size-1.5 shrink-0 rounded-full" style={{ background: r.color }} />
            <span className="max-w-40 truncate text-muted-foreground">{r.name}</span>
            <span className="ml-auto pl-2 font-semibold">{r.value}</span>
          </div>
        ))}
      </div>
    </>
  );
}

// Low-level responsive SVG plot. Uses a fixed 0..100 coordinate box stretched
// to the container with preserveAspectRatio="none"; strokes keep their pixel
// width via vector-effect so lines stay crisp at any width. Hover markers live
// in the HTML overlay above it so they aren't distorted by the scale.
const Plot = React.memo(function Plot({
  series,
  max,
  stacked,
  gradientId,
  height,
}: {
  series: Series[];
  max: number;
  stacked?: boolean;
  gradientId: string;
  height: number;
}) {
  const y = (v: number) => 100 - (clamp(v, 0, max) / max) * 100;
  const x = (i: number, n: number) => (n > 1 ? (i / (n - 1)) * 100 : i * 100);
  const line = (pts: [number, number][]) => pts.map(([px, py]) => `${px.toFixed(3)},${py.toFixed(3)}`).join("L");

  let floor: number[] = [];
  const shapes = series.map((s) => {
    // A lone sample draws as a level line.
    const data = s.data.length === 1 ? [s.data[0], s.data[0]] : s.data;
    if (stacked) {
      const top = data.map((v, i) => (v ?? 0) + (floor[i] ?? 0));
      const upper = top.map((v, i): [number, number] => [x(i, top.length), y(v)]);
      const lower = top.map((_, i): [number, number] => [x(i, top.length), y(floor[i] ?? 0)]).reverse();
      floor = top;
      return upper.length ? { line: `M${line(upper)}`, area: `M${line(upper)}L${line(lower)}Z` } : { line: "", area: "" };
    }
    const runs: [number, number][][] = [[]];
    data.forEach((v, i) => {
      if (v == null) runs.push([]);
      else runs[runs.length - 1].push([x(i, data.length), y(v)]);
    });
    const drawn = runs.filter((r) => r.length > 0);
    return {
      line: drawn.map((r) => `M${line(r.length > 1 ? r : [r[0], [r[0][0] + 0.2, r[0][1]]])}`).join(""),
      area: drawn.map((r) => `M${r[0][0]},100L${line(r)}L${r[r.length - 1][0]},100Z`).join(""),
    };
  });

  return (
    <svg viewBox="0 0 100 100" preserveAspectRatio="none" width="100%" height={height} className="block" aria-hidden>
      <defs>
        {series.map((s, i) => (
          <linearGradient key={i} id={`${gradientId}-${i}`} x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stopColor={s.color} stopOpacity={0.35} />
            <stop offset="100%" stopColor={s.color} stopOpacity={0.02} />
          </linearGradient>
        ))}
      </defs>
      {[0, 50, 100].map((g) => (
        <line
          key={g}
          x1="0"
          x2="100"
          y1={g}
          y2={g}
          stroke="hsl(var(--border))"
          strokeWidth={1}
          vectorEffect="non-scaling-stroke"
          strokeDasharray={g === 100 ? undefined : "3 3"}
        />
      ))}
      {series.map((s, i) => (
        <g key={i}>
          {stacked ? (
            // No outline: an empty layer would still draw one.
            <path d={shapes[i].area} fill={s.color} fillOpacity={0.7} />
          ) : (
            <>
              {s.area && <path d={shapes[i].area} fill={`url(#${gradientId}-${i})`} />}
              <path
                d={shapes[i].line}
                fill="none"
                stroke={s.color}
                strokeWidth={1.5}
                strokeLinejoin="round"
                strokeLinecap="round"
                vectorEffect="non-scaling-stroke"
              />
            </>
          )}
        </g>
      ))}
    </svg>
  );
});

// ValueAxis puts the top, middle and zero labels beside a plot.
export function ValueAxis({
  max,
  format,
  height,
  children,
}: {
  max: number;
  format: (v: number) => string;
  height: number;
  children: React.ReactNode;
}) {
  return (
    <div className="flex gap-2">
      {/* Line boxes are 12px, so this centers each label on its gridline. */}
      <div
        className="-my-1.5 flex shrink-0 flex-col justify-between whitespace-nowrap text-right text-[10px] leading-3 text-muted-foreground tnum"
        style={{ height: height + 12 }}
      >
        <span>{format(max)}</span>
        <span>{format(max / 2)}</span>
        <span>{format(0)}</span>
      </div>
      <div className="min-w-0 flex-1">{children}</div>
    </div>
  );
}

// A chart card: a title, a legend top-right, the plot with its axes, and a hover
// (or touch-drag) tooltip with the exact values. `stacked` piles the series on
// top of each other instead of drawing them over one another.
export function MetricChart({
  title,
  legend,
  series,
  max,
  format,
  stacked,
  id,
  height = 150,
  className,
  timestamps,
}: {
  title: React.ReactNode;
  legend?: React.ReactNode;
  series: Series[];
  max: number;
  format: (v: number) => string; // value axis
  stacked?: boolean;
  id: string;
  height?: number;
  className?: string;
  timestamps: number[];
}) {
  const n = timestamps.length;
  const { idx, bind } = usePointer(n);
  const safeMax = max > 0 ? max : 1;
  const pos = idx == null ? 0 : n > 1 ? (idx / (n - 1)) * 100 : 50;
  let sum = 0;

  return (
    <div className={cn("rounded-md border border-border bg-card p-4 text-card-foreground", className)}>
      <div className="mb-4 flex flex-wrap items-start justify-between gap-x-3 gap-y-1">
        <div className="min-w-0 text-[15px] font-semibold tracking-tight">{title}</div>
        <div className="ml-auto text-right text-xs text-muted-foreground tnum">{legend}</div>
      </div>
      <ValueAxis max={safeMax} format={format} height={height}>
          <div {...bind} className="relative cursor-crosshair touch-pan-y">
            <Plot series={series} max={safeMax} stacked={stacked} gradientId={id} height={height} />
            {idx != null && (
              <>
                {series.map((s, i) => {
                  const v = s.data[idx];
                  if (v == null) return null;
                  const at = stacked ? (sum += v) : v;
                  return (
                    <div
                      key={i}
                      className="pointer-events-none absolute z-10 size-2 -translate-x-1/2 -translate-y-1/2 rounded-full border border-background"
                      style={{
                        left: `${pos}%`,
                        top: `${(1 - clamp(at, 0, safeMax) / safeMax) * 100}%`,
                        background: s.color,
                      }}
                    />
                  );
                })}
                <ChartTip
                  pos={pos}
                  ts={timestamps[idx]}
                  rows={series.flatMap((s) => {
                    const v = s.data[idx];
                    return v == null ? [] : [{ color: s.color, name: s.name, value: s.format(v) }];
                  })}
                />
              </>
            )}
          </div>
          <TimeAxis timestamps={timestamps} count={3} />
      </ValueAxis>
    </div>
  );
}

// Legend lists series with their current values. `hint` explains a term on hover.
export function Legend({ items }: { items: { color: string; name: string; value: string; hint?: string }[] }) {
  return (
    <div className="flex flex-wrap justify-end gap-x-3 gap-y-1">
      {items.map((it) => (
        <span key={it.name} title={it.hint} className="inline-flex items-center gap-1.5 whitespace-nowrap">
          <span className="size-2 shrink-0 rounded-[2px]" style={{ background: it.color }} />
          {it.name}
          <span className="font-semibold text-foreground">{it.value}</span>
        </span>
      ))}
    </div>
  );
}

// BandwidthChart mirrors upload above a zero line and download below it. Each
// half has its own bound, so a host that mostly downloads still reads cleanly.
export function BandwidthChart({
  title,
  legend,
  up,
  down,
  timestamps,
  names,
  fmt,
  height = 220,
}: {
  title: React.ReactNode;
  legend?: React.ReactNode;
  up: number[];
  down: number[];
  timestamps: number[];
  names: [up: string, down: string];
  fmt: (v: number) => string;
  height?: number;
}) {
  const upColor = C.cyan;
  const downColor = C.orange;

  // Everything that depends only on the data, not on the pointer.
  const geom = React.useMemo(() => {
    const n = Math.min(up.length, down.length);
    const upPeak = up.reduce((peak, v) => Math.max(peak, v), 0);
    const downPeak = down.reduce((peak, v) => Math.max(peak, v), 0);
    const unit = byteUnit(Math.max(upPeak, downPeak));
    const upMax = niceBound(Math.max(1, upPeak) / unit) * unit;
    const downMax = niceBound(Math.max(1, downPeak) / unit) * unit;
    const total = upMax + downMax;
    const mid = (upMax / total) * 100;
    const yUp = (v: number) => mid - (clamp(v, 0, upMax) / upMax) * mid;
    const yDown = (v: number) => mid + (clamp(v, 0, downMax) / downMax) * (100 - mid);
    const line = (data: number[], y: (v: number) => number) =>
      data.slice(0, n).map((v, i) => `${(n > 1 ? (i / (n - 1)) * 100 : 0).toFixed(3)},${y(v).toFixed(3)}`).join("L");

    const yStep = niceStep(total / 6 / unit) * unit;
    const yTicks: { val: number; y: number }[] = [{ val: 0, y: mid }];
    for (let v = yStep; v <= upMax + 0.0001; v += yStep) {
      yTicks.push({ val: v, y: yUp(v) });
    }
    for (let v = yStep; v <= downMax + 0.0001; v += yStep) {
      yTicks.push({ val: -v, y: yDown(v) });
    }

    return { n, mid, upLine: line(up, yUp), downLine: line(down, yDown), yTicks, yUp, yDown };
  }, [up, down]);

  const { n, mid, upLine, downLine, yTicks, yUp, yDown } = geom;
  const { idx, bind } = usePointer(n);

  const xPct = idx == null ? 0 : n > 1 ? (idx / (n - 1)) * 100 : 50;

  return (
    <div className="rounded-md border border-border bg-card p-4 text-card-foreground">
      <div className="mb-4 flex flex-wrap items-start justify-between gap-x-3 gap-y-1">
        <div className="min-w-0 text-[15px] font-semibold tracking-tight">{title}</div>
        <div className="ml-auto text-right text-xs text-muted-foreground tnum">{legend}</div>
      </div>

      <div className="flex">
        {/* y-axis label gutter — absolutely positioned ticks aligned to gridlines */}
        <div
          className="pointer-events-none relative w-14 shrink-0 text-[10px] leading-3 text-muted-foreground tnum"
          style={{ height }}
        >
          {yTicks.map((tk, k) => (
            <span
              key={k}
              className="absolute right-2 -translate-y-1/2 whitespace-nowrap"
              style={{ top: `${tk.y}%` }}
            >
              {fmt(Math.abs(tk.val))}
            </span>
          ))}
        </div>

        <div {...bind} className="relative min-w-0 flex-1 cursor-crosshair touch-pan-y">
        <svg
          viewBox="0 0 100 100"
          preserveAspectRatio="none"
          width="100%"
          height={height}
          className="block"
        >
          {/* gridlines at each y tick — zero solid, others dashed and faint */}
          {yTicks.map((tk, k) => {
            const isZero = tk.val === 0;
            return (
              <line
                key={k}
                x1="0"
                x2="100"
                y1={tk.y}
                y2={tk.y}
                stroke="hsl(var(--border))"
                strokeWidth={1}
                vectorEffect="non-scaling-stroke"
                strokeDasharray={isZero ? undefined : "2 4"}
                opacity={isZero ? 0.85 : 0.35}
              />
            );
          })}

          {n > 1 &&
            ([[upLine, upColor], [downLine, downColor]] as const).map(([line, color]) => (
              <g key={color}>
                <path d={`M0,${mid}L${line}L100,${mid}Z`} fill={color} fillOpacity={0.22} />
                <path
                  d={`M${line}`}
                  fill="none"
                  stroke={color}
                  strokeWidth={1.25}
                  strokeLinejoin="round"
                  vectorEffect="non-scaling-stroke"
                />
              </g>
            ))}
        </svg>

        {idx != null && (
          <>
            {(
              [
                [yUp(up[idx] ?? 0), upColor],
                [yDown(down[idx] ?? 0), downColor],
              ] as const
            ).map(([top, color]) => (
              <div
                key={color}
                className="pointer-events-none absolute z-10 size-2 -translate-x-1/2 -translate-y-1/2 rounded-full border border-background"
                style={{ left: `${xPct}%`, top: `${top}%`, background: color }}
              />
            ))}
            <ChartTip
              pos={xPct}
              ts={timestamps[idx]}
              rows={[
                { color: upColor, name: names[0], value: fmt(up[idx] ?? 0) },
                { color: downColor, name: names[1], value: fmt(down[idx] ?? 0) },
              ]}
            />
          </>
        )}
        </div>
      </div>
      <div className="ml-14">
        <TimeAxis timestamps={timestamps} count={7} />
      </div>
    </div>
  );
}

// niceMax is the axis bound for a set of values, never below `least`.
export function niceMax(values: (number | null)[], least: number): number {
  return niceBound(values.reduce<number>((peak, v) => Math.max(peak, v ?? 0), least));
}

// niceByteMax is niceMax for byte values, which read cleanly in steps of 1024.
export function niceByteMax(values: (number | null)[], least: number): number {
  const peak = values.reduce<number>((p, v) => Math.max(p, v ?? 0), least);
  const unit = byteUnit(peak);
  return niceBound(peak / unit) * unit;
}

function byteUnit(v: number): number {
  return 1024 ** Math.floor(Math.log2(Math.max(v, 1)) / 10);
}

// niceBound picks a clean axis bound (1/2/5 × 10ⁿ) for an SI-like display.
function niceBound(v: number): number {
  if (v <= 0) return 1;
  const exp = Math.floor(Math.log10(v));
  const base = Math.pow(10, exp);
  const f = v / base;
  const nf = f <= 1 ? 1 : f <= 2 ? 2 : f <= 5 ? 5 : 10;
  return nf * base;
}

// niceStep picks a clean tick step (1/2/5 × 10ⁿ) sized roughly to a target.
function niceStep(target: number): number {
  if (target <= 0) return 1;
  const exp = Math.floor(Math.log10(target));
  const base = Math.pow(10, exp);
  const f = target / base;
  const nf = f < 1.5 ? 1 : f < 3.5 ? 2 : f < 7.5 ? 5 : 10;
  return nf * base;
}
