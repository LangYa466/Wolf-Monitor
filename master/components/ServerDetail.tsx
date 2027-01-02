"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { AlertTriangle, ChevronLeft, Clock, LayoutDashboard, Lock, Radar } from "lucide-react";
import { ChartSkeleton, TABS, WithDetail, type Tab } from "@/components/server/common";
import { CpuTab } from "@/components/server/CpuTab";
import { DiskTab } from "@/components/server/DiskTab";
import { MemoryTab } from "@/components/server/MemoryTab";
import { NetworkTab } from "@/components/server/NetworkTab";
import { OverviewTab } from "@/components/server/OverviewTab";
import { ProcessTab } from "@/components/server/ProcessTab";
import { useLive } from "@/components/useLive";
import { SegmentedControl } from "@/components/ui/segmented";
import { SelectMenu } from "@/components/ui/select-menu";
import type { HistoryPoint } from "@/lib/db";
import { datetime, flagUrl, ibytes, osDistro, uptime, uptimeCJK } from "@/lib/format";
import { useI18n } from "@/lib/i18n";
import type { GpuInfo, HostInfo, NodeDetail, NodeView } from "@/lib/types";
import { cn } from "@/lib/utils";

const POLL_MS = 3000;
// The breakdown of a long range hardly moves, but its current values do.
const DETAIL_POLL_MS = 30_000;
const REALTIME_WINDOW_MS = 5 * 60 * 1000;

type RangeKey = "realtime" | "4h" | "1d" | "7d" | "30d";
const RANGES: { key: RangeKey; label: string; windowMs: number }[] = [
  { key: "realtime", label: "RealTime", windowMs: REALTIME_WINDOW_MS },
  { key: "4h", label: "4 Hours", windowMs: 4 * 3600_000 },
  { key: "1d", label: "1 Day", windowMs: 24 * 3600_000 },
  { key: "7d", label: "7 Day", windowMs: 7 * 24 * 3600_000 },
  { key: "30d", label: "30 Day", windowMs: 30 * 24 * 3600_000 },
];

// Guests are capped at 24h by /api/nodes/:id/history (GUEST_WINDOW_MS). Ranges
// beyond that would round-trip the request just to receive 1d back, so we lock
// them in the picker and surface "guest cannot view" instead of silently
// truncating the chart.
const GUEST_MAX_WINDOW_MS = 24 * 3600_000;

const TAB_LABELS: Record<Tab, string> = {
  overview: "overview",
  cpu: "cpu",
  memory: "memory",
  disk: "disk",
  network: "tabNetwork",
  processes: "tabProcesses",
};

export default function ServerDetail({
  id,
  initial,
  dbError,
  isPublic = false,
}: {
  id: string;
  initial: NodeView | null;
  dbError: string | null;
  isPublic?: boolean;
}) {
  const { t, locale } = useI18n();
  const [node, setNode] = useState<NodeView | null>(initial);
  const [range, setRange] = useState<RangeKey>("realtime");
  const [tab, setTab] = useState<Tab>("overview");
  // Start at 0 so SSR and first client render agree (a non-zero seed renders
  // a different HH:MM:SS between server render and hydration, tripping React
  // #418 hydration mismatch).
  const [now, setNow] = useState<number>(0);
  const [error, setError] = useState<string | null>(dbError);

  // Live node state (header values) — poll the list and pick out this node.
  useEffect(() => {
    setNow(Date.now());
    let alive = true;
    async function poll() {
      try {
        const res = await fetch("/api/nodes", { cache: "no-store" });
        if (res.status === 401) {
          location.href = "/login";
          return;
        }
        if (!res.ok) throw new Error(`HTTP ${res.status}`);
        const data = await res.json();
        const found = (data.nodes as NodeView[]).find((n) => n.opaqueId === id) ?? null;
        if (alive) {
          if (found) setNode(found);
          setError(null);
        }
      } catch (e) {
        if (alive) setError(e instanceof Error ? e.message : "fetch failed");
      }
    }
    const pollTimer = setInterval(poll, POLL_MS);
    const clockTimer = setInterval(() => alive && setNow(Date.now()), 1000);
    poll();
    return () => {
      alive = false;
      clearInterval(pollTimer);
      clearInterval(clockTimer);
    };
  }, [id]);

  // The API is keyed by the node id, not the opaque URL id.
  const api = node && `/api/nodes/${encodeURIComponent(node.id)}`;
  const live = range === "realtime";
  const { windowMs } = RANGES.find((r) => r.key === range)!;
  // A sample lands every 5s, which makes 60 points in the realtime window.
  const query = live ? `?window=${REALTIME_WINDOW_MS}&limit=60` : `?window=${windowMs}&limit=2000`;
  const history = useLive<{ points: HistoryPoint[] }>(api && `${api}/history${query}`, live ? POLL_MS : 0);
  // The program list is always about now, whatever the range.
  const detailQuery = live || tab === "processes" ? `?window=${REALTIME_WINDOW_MS}&limit=60` : `?window=${windowMs}`;
  const detail = useLive<{ detail: NodeDetail | null }>(
    api && !isPublic && tab !== "overview" ? `${api}/detail${detailQuery}` : null,
    live ? POLL_MS : DETAIL_POLL_MS,
  );

  if (!node) {
    return (
      <div className="py-20 text-center text-muted-foreground">
        {error ? (
          <span className="inline-flex items-center gap-2">
            <AlertTriangle className="size-4" /> {error}
          </span>
        ) : (
          <>{t("notFoundServer")}</>
        )}
        <div className="mt-4">
          <Link href="/" className="text-primary hover:underline">
            {t("backOverview")}
          </Link>
        </div>
      </div>
    );
  }

  const { host, metrics: m } = node;
  const resetDay = host.trafficResetDay;
  const points = history.data?.points ?? [];

  return (
    <div>
      {/* breadcrumb */}
      <div className="mb-4 flex flex-wrap items-center gap-x-3 gap-y-1 text-sm">
        <Link href="/" className="flex items-center gap-1.5 text-muted-foreground hover:text-foreground">
          <LayoutDashboard className="size-4" /> {t("overview")}
        </Link>
        <span className="text-muted-foreground tnum">
          {t("currentTime")} <span className="text-foreground">{now ? datetime(now).slice(11) : "—"}</span>
        </span>
      </div>

      {/* info header */}
      <div className="mb-6 flex flex-wrap items-start justify-between gap-4">
        <div className="min-w-0 flex-1">
          <h1 className="mb-4 flex items-center gap-2 text-2xl font-bold tracking-tight">
            <Link
              href="/"
              aria-label={t("backOverview")}
              className="text-muted-foreground transition-colors hover:text-foreground"
            >
              <ChevronLeft className="size-6" />
            </Link>
            {node.country && (
              // eslint-disable-next-line @next/next/no-img-element
              <img
                src={flagUrl(node.country)}
                alt={node.country}
                width={24}
                height={18}
                className="rounded-[2px]"
              />
            )}
            <span className="truncate" title={host.hostname}>
              {node.name?.trim() || host.hostname}
            </span>
          </h1>

          <dl className="grid grid-cols-2 gap-x-6 gap-y-3 text-sm sm:grid-cols-3 lg:grid-cols-6">
            <Field label={t("status")}>
              <span
                className={cn(
                  "inline-flex items-center rounded px-1.5 py-0.5 text-xs font-medium",
                  node.online
                    ? "bg-success/15 text-success"
                    : "bg-destructive/15 text-destructive",
                )}
              >
                {node.online ? t("online") : t("offline")}
              </span>
            </Field>
            <Field label={t("uptimeLabel")}>
              {node.online ? (locale === "en" ? uptime(m.uptime) : uptimeCJK(m.uptime)) : "—"}
            </Field>
            <Field label={t("arch")}>{host.arch || "—"}</Field>
            <Field label={t("memory")}>{ibytes(host.memTotal)}</Field>
            <Field label={t("disk")}>{ibytes(host.diskTotal)}</Field>
            <Field label={t("region")}>
              {node.country ? (
                <span className="flex h-4 items-center pl-[2px]">
                  {/* eslint-disable-next-line @next/next/no-img-element */}
                  <img
                    alt={node.country.toUpperCase()}
                    loading="lazy"
                    className="inline-block h-[1em] w-auto rounded-[1px] object-cover"
                    src={`https://flagcdn.com/${node.country}.svg`}
                  />
                </span>
              ) : (
                "—"
              )}
            </Field>

            <Field label={t("system")} className="col-span-2 sm:col-span-2 lg:col-span-3">
              <OsBadge host={host} />
            </Field>
            <Field label={t("cpu")} className="col-span-2 sm:col-span-1 lg:col-span-3">
              <span title={host.cpuModel}>
                {host.cpuModel || "—"} ·{" "}
                {host.cpuPhysicalCores && host.cpuPhysicalCores < host.cpuCores
                  ? `${host.cpuPhysicalCores} ${t("cores")} ${host.cpuCores} ${t("threads")}`
                  : `${host.cpuCores} ${t("cores")}`}
              </span>
            </Field>
            {host.gpus?.length ? (
              <Field label={t("gpu")} className="col-span-2 sm:col-span-3 lg:col-span-3">
                <span title={gpuLabel(host.gpus)}>{gpuLabel(host.gpus)}</span>
              </Field>
            ) : null}

            <Field label={t("load")}>
              {m.load1.toFixed(2)} / {m.load5.toFixed(2)} / {m.load15.toFixed(2)}
            </Field>
            <Field label={t("virt")}>{virtLabel(host, t("virtBareMetal"))}</Field>
            <Field label={resetDay ? t("monthUp", { n: resetDay }) : t("totalUp")}>
              {ibytes(m.netSent)}
            </Field>
            <Field label={resetDay ? t("monthDown", { n: resetDay }) : t("totalDown")}>
              {ibytes(m.netRecv)}
            </Field>
            <Field label={t("bootTime")} className="col-span-2">
              <span suppressHydrationWarning>
                {host.bootTime ? datetime(host.bootTime * 1000) : "—"}
              </span>
            </Field>
            <Field label={t("lastReport")} className="col-span-2">
              <span suppressHydrationWarning>{datetime(node.lastSeen)}</span>
            </Field>
            {/* Guests never receive this. */}
            {host.kernelVersion && (
              <Field label={t("kernel")} className="col-span-2">
                {host.kernelVersion}
              </Field>
            )}
          </dl>
        </div>

        <div className="hidden h-24 w-24 shrink-0 items-center justify-center rounded-2xl bg-gradient-to-br from-primary/25 to-primary/5 sm:flex">
          <Radar className="size-12 text-primary" />
        </div>
      </div>

      {error && (
        <div className="mb-4 flex items-center gap-2 rounded-md border border-destructive/60 bg-destructive/10 p-3 text-sm text-destructive">
          <AlertTriangle className="size-4 shrink-0" /> {error}
        </div>
      )}

      {/* tabs (left) + time range (right) on one row */}
      <div className="mb-5 flex flex-wrap items-center justify-between gap-3">
        <div className="-mx-1 max-w-full overflow-x-auto px-1">
          <SegmentedControl
            variant="card"
            value={tab}
            onChange={setTab}
            options={TABS.map((value) => ({ value, label: t(TAB_LABELS[value]) }))}
          />
        </div>
        <SelectMenu
          align="end"
          ariaLabel="time range"
          value={range}
          onChange={setRange}
          leading={<Clock className="text-muted-foreground" />}
          options={RANGES.map((r) => {
            const locked = isPublic && r.windowMs > GUEST_MAX_WINDOW_MS;
            return {
              value: r.key,
              label: locked ? (
                <span title={t("guestLocked")}>{r.label}</span>
              ) : (
                r.label
              ),
              disabled: locked,
              trailing: locked ? <Lock /> : undefined,
            };
          })}
        />
      </div>

      {tab === "overview" || tab === "network" ? (
        history.loading ? (
          <div className={cn("grid grid-cols-1 gap-3 md:grid-cols-2", tab === "overview" && "lg:grid-cols-3")}>
            {Array.from({ length: 6 }, (_, i) => (
              <ChartSkeleton key={i} />
            ))}
          </div>
        ) : points.length === 0 ? (
          <p className="mb-4 text-center text-sm text-muted-foreground">
            {t("noHistory")}
            {live ? t("collecting") : ""}
          </p>
        ) : tab === "overview" ? (
          <OverviewTab node={node} points={points} onOpen={setTab} />
        ) : (
          <NetworkTab
            node={node}
            points={points}
            detail={detail.data?.detail ?? null}
            guest={isPublic}
            query={query}
            pollMs={live ? POLL_MS : 0}
          />
        )
      ) : (
        <WithDetail detail={detail.data?.detail ?? null} loading={detail.loading} guest={isPublic}>
          {(d) =>
            tab === "cpu" ? (
              <CpuTab node={node} detail={d} history={points} />
            ) : tab === "memory" ? (
              <MemoryTab node={node} detail={d} />
            ) : tab === "disk" ? (
              <DiskTab detail={d} />
            ) : (
              <ProcessTab node={node} detail={d} history={points} />
            )
          }
        </WithDetail>
      )}

      <footer className="mt-10 text-center text-xs text-muted-foreground">
        <a
          href="https://github.com/LangYa466/Wolf-Monitor"
          target="_blank"
          rel="noopener noreferrer"
          className="font-medium transition-colors hover:text-foreground"
        >
          Wolf-Monitor
        </a>{" "}
        · {t("updatedEvery", { n: POLL_MS / 1000 })}
      </footer>
    </div>
  );
}

// gpuLabel renders identical cards once with a count, e.g.
// "2 × NVIDIA GeForce RTX 4090 / Intel UHD Graphics 770".
function gpuLabel(gpus: GpuInfo[]): string {
  const groups = new Map<string, number>();
  for (const g of gpus) groups.set(g.name, (groups.get(g.name) ?? 0) + 1);
  return [...groups].map(([name, count]) => (count > 1 ? `${count} × ${name}` : name)).join(" / ");
}

// virtLabel picks a human-friendly name for the hypervisor the agent detected.
// The agent forwards systemd-detect-virt's raw token (kvm/vmware/xen/…); we
// map the common ones to a nicer display and fall back to the uppercased
// token so novel hypervisors still show something readable. Empty string on
// bare metal — the caller substitutes the localized "Bare metal" label.
function virtLabel(host: HostInfo, bareMetalLabel: string): string {
  const v = host.virtualization?.trim().toLowerCase() ?? "";
  if (!v) return bareMetalLabel;
  const pretty: Record<string, string> = {
    vmware: "VMware",
    xen: "Xen",
    microsoft: "Hyper-V",
    oracle: "VirtualBox",
    amazon: "AWS Nitro",
    google: "GCE",
    apple: "Apple",
    parallels: "Parallels",
    bhyve: "bhyve",
    "vm-other": "VM",
    docker: "Docker",
    podman: "Podman",
    kubernetes: "Kubernetes",
    "lxc-libvirt": "LXC",
    openvz: "OpenVZ",
    "systemd-nspawn": "systemd-nspawn",
    "container-other": "Container",
  };
  return pretty[v] ?? v.toUpperCase();
}

// OsBadge shows the concrete distribution (Ubuntu / Debian / …) with its logo
// rendered from the font-logos icon font (covers Linux distros + Windows/macOS).
function OsBadge({ host }: { host: HostInfo }) {
  const { name, logo } = osDistro(host.platform, host.os);
  // Nodes before 1.10.0 only report the distribution and its version.
  const label = host.osName || [name, host.platformVersion].filter(Boolean).join(" ");
  return (
    <span className="inline-flex max-w-full items-center gap-1.5" title={label}>
      <i className={cn(logo, "shrink-0 text-[15px] leading-none")} aria-hidden />
      <span className="truncate">{label}</span>
    </span>
  );
}

function Field({
  label,
  children,
  className,
}: {
  label: string;
  children: React.ReactNode;
  className?: string;
}) {
  return (
    <div className={cn("min-w-0", className)}>
      <dt className="mb-0.5 text-xs text-muted-foreground">{label}</dt>
      <dd className="truncate font-medium tnum" title={typeof children === "string" ? children : undefined}>
        {children}
      </dd>
    </div>
  );
}
