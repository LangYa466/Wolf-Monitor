import { cn } from "@/lib/utils";

const HEIGHT = 28;

// Sparkline draws the last hour of one value without axes. `least` is the
// smallest full scale, so an idle server stays flat instead of showing noise.
export function Sparkline({
  data,
  least,
  color,
  label,
  title,
  className,
}: {
  data: (number | null)[] | undefined; // undefined while loading
  least: number;
  color: string;
  label: string;
  title: (avg: number, max: number) => string;
  className?: string;
}) {
  const known = (data ?? []).filter((v) => v !== null);
  const peak = Math.max(0, ...known);
  const scale = Math.max(peak, least);
  const runs: string[][] = [[]];
  data?.forEach((v, i) => {
    if (v === null) runs.push([]);
    else runs[runs.length - 1].push(`${((i / (data.length - 1)) * 100).toFixed(2)},${(HEIGHT - 1 - (v / scale) * (HEIGHT - 2)).toFixed(2)}`);
  });
  const drawn = runs.filter((r) => r.length > 1);
  const text = known.length ? title(known.reduce((a, b) => a + b, 0) / known.length, peak) : undefined;

  return (
    <div className={cn("min-w-0", className)} title={text}>
      <div className="text-[10px] uppercase tracking-wide text-muted-foreground">{label}</div>
      <svg
        viewBox={`0 0 100 ${HEIGHT}`}
        preserveAspectRatio="none"
        role="img"
        aria-label={text ? `${label}: ${text}` : label}
        className="mt-0.5 block h-7 w-full"
      >
        {drawn.map((r, i) => (
          <g key={i}>
            <path d={`M${r[0].split(",")[0]},${HEIGHT}L${r.join("L")}L${r[r.length - 1].split(",")[0]},${HEIGHT}Z`} fill={color} fillOpacity={0.14} />
            <path
              d={`M${r.join("L")}`}
              fill="none"
              stroke={color}
              strokeWidth={1.25}
              strokeLinejoin="round"
              vectorEffect="non-scaling-stroke"
            />
          </g>
        ))}
      </svg>
    </div>
  );
}
