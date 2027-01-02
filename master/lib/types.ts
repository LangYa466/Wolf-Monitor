// Wire contract with the Go node. Field names MUST match the JSON tags in
// node/collector/types.go.

export interface HostInfo {
  hostname: string;
  os: string;
  platform: string;
  platformVersion: string;
  arch: string;
  cpuModel: string;
  cpuCores: number;
  memTotal: number;
  swapTotal: number;
  diskTotal: number;
  bootTime: number;
  // Optional — older node binaries (≤1.5.8) don't set this. Newer ones report
  // their build version so the admin UI can show fleet-wide drift and the
  // desiredAgentVersion directive can pick the right targets.
  agentVersion?: string;
  // Hypervisor or container runtime in systemd-detect-virt's vocabulary
  // ("kvm", "microsoft", "lxc", ...), "" on bare metal.
  virtualization?: string;
  // Physical GPUs. Absent on machines without one (VMs with only an emulated
  // display adapter) and on node binaries older than 1.9.7.
  gpus?: GpuInfo[];
  // Absent on node binaries older than 1.10.0.
  osName?: string; // "Debian GNU/Linux 13.8 (trixie)", "Proxmox VE 9.3.1 (trixie)"
  kernelVersion?: string;
  cpuPhysicalCores?: number; // 0 when unknown
  ipv4?: string;
  ipv6?: string;
  // When set, netSent/netRecv restart on this day of every month.
  trafficResetDay?: number;
}

export interface GpuInfo {
  name: string;
}

// Live reading of one GPU. Values its driver doesn't publish are absent.
export interface GpuStat {
  usage?: number; // 0..100
  temp?: number; // °C
}

// Bounds shared by the report sanitizers; the node caps itself to these.
export const MAX_GPUS = 16;
export const MAX_GPU_NAME = 128;

export interface Metrics {
  uptime: number;
  cpuUsage: number;
  // CPU package temperature in °C, or 0 when the platform doesn't expose a
  // usable sensor (most cloud VMs, containers, Windows without WMI).
  cpuTemp?: number;
  // Lines up with HostInfo.gpus; absent when no card has readings.
  gpus?: GpuStat[];
  memUsed: number;
  memPercent: number;
  swapUsed: number;
  diskUsed: number;
  diskPercent: number;
  diskReadBytes: number;
  diskWriteBytes: number;
  diskReadSpeed: number;
  diskWriteSpeed: number;
  netSent: number;
  netRecv: number;
  netUpSpeed: number;
  netDownSpeed: number;
  load1: number;
  load5: number;
  load15: number;
  tcpConns: number;
  udpConns?: number;
  procs: number;
}

export interface Report {
  token: string;
  host: HostInfo;
  metrics: Metrics;
  detail?: Detail;
  clientTs: number;
}

// Detail breaks Metrics down (nodes since 1.11.0, every few seconds). Counters
// are cumulative and CPU times in milliseconds. Admins only.
export interface Detail {
  at: number; // unix millis on the node
  // Absent when the node measures a container's limits instead of the machine.
  cpu?: { user: number; system: number; iowait: number; steal: number; idle: number };
  cores?: number[]; // busy time of each logical core
  memCache: number; // not part of Metrics.memUsed
  memArc: number; // ZFS cache, part of it
  volumes: Volume[];
  disks: (DiskInfo & { read: number; write: number })[];
  nics: { name: string; sent: number; recv: number }[];
  processes?: ProcessInfo[]; // absent when not sampled this time
}

export interface Volume {
  mount: string; // "" for a pool measured as a whole
  device: string;
  fs: string;
  total: number;
  used: number;
  free: number;
}

export interface DiskInfo {
  name: string;
  model?: string;
  size?: number;
}

// Every process with the same name in the same container.
export interface ProcessInfo {
  name: string;
  container?: string;
  pid?: number; // only when it is a single process
  count: number;
  cpu: number; // percent of one core
  memory: number;
}

// What the per-resource tabs consume. The arrays in a point line up with
// volumes, disks and nics; null where a point has no value for one.
export interface NodeDetail {
  volumes: Volume[];
  disks: DiskInfo[];
  nics: string[];
  processes: ProcessInfo[];
  processesAt: number; // unix millis, 0 when never reported
  current: DetailPoint | null;
  points: DetailPoint[];
}

export interface DetailPoint {
  ts: number;
  cpu: { user: number; system: number; iowait: number; steal: number } | null; // percent
  cores: number[]; // percent
  // Bytes. programs + arc is Metrics.memUsed.
  memory: { programs: number; arc: number; cache: number; swap: number };
  volumes: (number | null)[]; // percent used
  disks: ({ read: number; write: number } | null)[]; // bytes/s
  nics: ({ up: number; down: number } | null)[]; // bytes/s
}

export interface TrafficDay {
  day: string; // YYYY-MM-DD
  sent: number;
  recv: number;
}

export interface TrafficMonth {
  month: string; // YYYY-MM
  from: string; // first day with data
  sent: number;
  recv: number;
}

export interface Traffic {
  days: TrafficDay[];
  months: TrafficMonth[];
}

// The last hour in minute steps, null where nothing was reported.
export interface Sparkline {
  cpu: (number | null)[]; // percent
  net: (number | null)[]; // bytes/s, both directions
}

// ── Monitoring: load alerts / offline / latency ────────────────────────────

export type AlertMetric = "cpu" | "ram" | "disk";

// A load-notification rule: fire when `metric` stays >= `threshold` for at
// least `ratio` of the samples in the trailing `windowMinutes` window.
export interface AlertRule {
  id: string;
  name: string;
  metric: AlertMetric;
  threshold: number; // percent, e.g. 80
  ratio: number; // 0..1, e.g. 0.8
  windowMinutes: number; // e.g. 15
  targets: string[]; // node ids; empty = all nodes
  // When true, `targets` is a blacklist (rule applies to all nodes EXCEPT
  // those listed); when false (default), it's an allowlist.
  exclude: boolean;
  enabled: boolean;
}

// Per-server offline notification config + live episode state.
export interface OfflineSetting {
  nodeId: string;
  enabled: boolean;
  graceSeconds: number; // e.g. 180
  lastNotified: number | null; // unix millis
  offline: boolean; // current episode state
}

export type PingType = "tcp" | "icmp";

// A latency-monitoring task: the listed nodes probe `target` every
// `intervalSeconds` and report round-trip latency.
export interface PingTask {
  id: string;
  name: string;
  target: string; // host / ip[:port]
  type: PingType;
  intervalSeconds: number;
  // Node selection. When `exclude` is false, `nodeIds` is an allowlist (empty =
  // all nodes). When `exclude` is true, `nodeIds` is a blacklist — every node
  // probes the target EXCEPT those listed.
  nodeIds: string[];
  exclude: boolean;
  enabled: boolean;
}

// One latency sample reported by a node for a task.
export interface PingResult {
  taskId: string;
  nodeId: string;
  ts: number; // unix millis
  latencyMs: number; // -1 when unreachable
  success: boolean;
}

// Notification configuration (stored in app_settings under key "notify").
export interface TelegramConfig {
  botToken: string;
  chatId: string;
  messageThreadId: string; // optional, for supergroup topics
  endpoint: string; // e.g. https://api.telegram.org/bot
}

export interface NotifyConfig {
  enabled: boolean;
  // Template with {{emoji}} {{event}} {{client}} {{message}} {{time}}.
  template: string;
  telegram: TelegramConfig;
  webhookUrl: string;
}

// What the dashboard consumes: static host info + the latest sample + liveness.
// Note: the auto-increment `seq` is never exposed here — only its encrypted
// `opaqueId` (used in URLs). `name` is an optional admin-set display name.
export interface NodeView {
  id: string; // hostname (internal identity, used for history/admin ops)
  opaqueId: string; // format-preserving-encrypted seq — the URL id
  name: string | null; // admin display name (falls back to hostname)
  host: Omit<HostInfo, "ipv4" | "ipv6">; // addresses never leave the master
  metrics: Metrics;
  lastSeen: number; // unix millis (server time)
  online: boolean;
  country: string | null; // ISO 3166-1 alpha-2 (lowercase), for flagcdn
  sortOrder: number;
}
