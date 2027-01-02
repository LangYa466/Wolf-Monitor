import type { PoolClient } from "pg";
import { ensureSchema, getPool, resolveInternalNodeId } from "./db";
import type { Detail, DetailPoint, DiskInfo, Metrics, NodeDetail, ProcessInfo, Volume } from "./types";

// Bounds the node keeps to. Anything beyond is not a report of ours.
const MAX = { cores: 512, volumes: 32, disks: 32, nics: 16, processes: 20, text: 128 };

// Nodes send a breakdown every 5s or slower.
const MIN_INTERVAL_MS = 4_000;
const MINUTE_MS = 60_000;

// sanitizeDetail returns only known fields within bounds, or null. The caller
// keeps the report either way: a bad breakdown must not take a node offline.
export function sanitizeDetail(d: any): Detail | null {
  if (!d || typeof d !== "object") return null;
  try {
    return {
      at: num(d.at),
      ...(d.cpu == null
        ? {}
        : {
            cpu: {
              user: num(d.cpu.user),
              system: num(d.cpu.system),
              iowait: num(d.cpu.iowait),
              steal: num(d.cpu.steal),
              idle: num(d.cpu.idle),
            },
            cores: list(d.cores, MAX.cores, num),
          }),
      memCache: num(d.memCache),
      memArc: num(d.memArc ?? 0),
      volumes: list(d.volumes, MAX.volumes, (v) => ({
        mount: text(v.mount),
        device: text(v.device),
        fs: text(v.fs),
        total: num(v.total),
        used: num(v.used),
        free: num(v.free),
      })),
      disks: list(d.disks, MAX.disks, (v) => ({
        name: text(v.name),
        ...(v.model ? { model: text(v.model) } : {}),
        ...(v.size ? { size: num(v.size) } : {}),
        read: num(v.read),
        write: num(v.write),
      })),
      nics: list(d.nics, MAX.nics, (v) => ({ name: text(v.name), sent: num(v.sent), recv: num(v.recv) })),
      ...(d.processes == null
        ? {}
        : {
            processes: list(d.processes, MAX.processes, (v) => ({
              name: text(v.name),
              ...(v.container ? { container: text(v.container) } : {}),
              ...(v.pid ? { pid: num(v.pid) } : {}),
              count: num(v.count),
              cpu: num(v.cpu),
              memory: num(v.memory),
            })),
          }),
    };
  } catch {
    return null;
  }
}

function num(v: unknown): number {
  if (typeof v !== "number" || !Number.isFinite(v) || v < 0) throw new TypeError("not a count");
  return Math.min(v, Number.MAX_SAFE_INTEGER);
}

function text(v: unknown): string {
  if (typeof v !== "string" || v.length > MAX.text) throw new TypeError("not a short text");
  // Postgres refuses NUL and lone surrogates in JSON.
  return v.toWellFormed().replace(/[\x00-\x1f\x7f]/g, "");
}

// A Go node sends null for an empty list.
function list<T>(v: unknown, max: number, item: (v: any) => T): T[] {
  if (v == null) return [];
  if (!Array.isArray(v) || v.length > max) throw new TypeError("not a short list");
  return v.map(item);
}

// Sample is one detail_history row, kept small.
interface Sample {
  at: number;
  cpu?: [user: number, system: number, iowait: number, steal: number, idle: number];
  cores?: number[];
  mem: [used: number, arc: number, cache: number, swap: number];
  vol: Record<string, [used: number, size: number]>;
  io: Record<string, [read: number, write: number]>;
  net: Record<string, [sent: number, recv: number]>;
}

// Snapshot is what node_detail keeps about the latest sample.
interface Snapshot {
  volumes: Volume[];
  disks: DiskInfo[];
  nics: string[];
}

const volumeKey = (v: Volume) => v.mount || v.device;

// saveDetail stores the latest breakdown and its history row, unless the node
// sends them faster than it should.
export async function saveDetail(db: PoolClient, nodeId: string, d: Detail, metrics: Metrics): Promise<void> {
  const snapshot: Snapshot = {
    volumes: d.volumes,
    disks: d.disks.map(({ name, model, size }) => ({ name, model, size })),
    nics: d.nics.map((n) => n.name),
  };
  const sample: Sample = {
    at: d.at,
    ...(d.cpu ? { cpu: [d.cpu.user, d.cpu.system, d.cpu.iowait, d.cpu.steal, d.cpu.idle], cores: d.cores } : {}),
    mem: [metrics.memUsed, Math.min(d.memArc, metrics.memUsed), d.memCache, metrics.swapUsed],
    // Like df, percentages leave out blocks reserved for root.
    vol: Object.fromEntries(d.volumes.map((v) => [volumeKey(v), [v.used, v.used + v.free]])),
    io: Object.fromEntries(d.disks.map((v) => [v.name, [v.read, v.write]])),
    net: Object.fromEntries(d.nics.map((v) => [v.name, [v.sent, v.recv]])),
  };
  await db.query(
    `WITH prev AS (SELECT ts FROM node_detail WHERE node_id = $1),
     latest AS (
       INSERT INTO node_detail AS d (node_id, ts, data, processes, processes_ts)
       VALUES ($1, $2, $3, $4, CASE WHEN $4::jsonb IS NULL THEN NULL ELSE $2::bigint END)
       ON CONFLICT (node_id) DO UPDATE
         SET ts = EXCLUDED.ts, data = EXCLUDED.data,
             processes = COALESCE(EXCLUDED.processes, d.processes),
             processes_ts = COALESCE(EXCLUDED.processes_ts, d.processes_ts)
         WHERE EXCLUDED.ts - d.ts >= $5
       RETURNING ts)
     INSERT INTO detail_history (node_id, ts, keep, data)
     SELECT $1::text, ts, COALESCE((SELECT ts FROM prev) / $6 < ts / $6, TRUE), $7::jsonb FROM latest
     ON CONFLICT DO NOTHING`,
    [
      nodeId,
      Date.now(),
      JSON.stringify(snapshot),
      d.processes ? JSON.stringify(d.processes) : null,
      MIN_INTERVAL_MS,
      MINUTE_MS,
      JSON.stringify(sample),
    ],
  );
}

// getDetail returns the latest breakdown and up to `limit` points covering the
// window, or null when the node never sent one.
export async function getDetail(idOrOpaque: string, windowMs: number, limit: number): Promise<NodeDetail | null> {
  await ensureSchema();
  const nodeId = await resolveInternalNodeId(idOrOpaque);
  if (!nodeId) return null;
  const pool = getPool();
  const { rows: [latest] } = await pool.query<{
    data: Snapshot;
    processes: ProcessInfo[] | null;
    processes_ts: string | null;
  }>(`SELECT data, processes, processes_ts FROM node_detail WHERE node_id = $1`, [nodeId]);
  if (!latest) return null;

  // One indexed lookup per point, however long the window is. Bounds are
  // multiples of the step, so points stay put while the window moves on.
  const step = Math.max(MIN_INTERVAL_MS, Math.ceil(windowMs / limit));
  const now = Date.now();
  const first = Math.floor((now - windowMs) / step) * step;
  type Row = { ts: string; data: Sample };
  const { rows } = await pool.query<Row>(
    `SELECT h.ts, h.data
       FROM generate_series($2::bigint, $3::bigint, $4::bigint) AS start
      CROSS JOIN LATERAL (
        SELECT ts, data FROM detail_history
         WHERE node_id = $1 AND ts >= start AND ts < start + $4
         ORDER BY ts LIMIT 1) h
      ORDER BY h.ts`,
    [nodeId, first, now, step],
  );
  const { rows: last } = await pool.query<Row>(
    `SELECT ts, data FROM detail_history WHERE node_id = $1 ORDER BY ts DESC LIMIT 2`,
    [nodeId],
  );

  const { volumes, disks, nics } = latest.data;
  const between = (rows: Row[]) =>
    rows.slice(1).flatMap((row, i) => detailPoint(Number(row.ts), rows[i].data, row.data, latest.data) ?? []);
  return {
    volumes,
    disks,
    nics,
    processes: latest.processes ?? [],
    processesAt: Number(latest.processes_ts ?? 0),
    current: between(last.reverse())[0] ?? null,
    points: between(rows),
  };
}

// detailPoint turns two samples into the averages between them, null when the
// node's clock did not move on.
export function detailPoint(ts: number, a: Sample, b: Sample, names: Snapshot): DetailPoint | null {
  const seconds = (b.at - a.at) / 1000;
  if (seconds <= 0) return null;
  // A counter that went down restarted, which leaves nothing to compare with.
  const rate = (from?: number[], to?: number[]) =>
    from && to && to.every((v, i) => v >= from[i]) ? to.map((v, i) => Math.round((v - from[i]) / seconds)) : null;

  const spent = a.cpu && b.cpu ? b.cpu.map((v, i) => v - a.cpu![i]) : [];
  const total = spent.reduce((sum, v) => sum + v, 0);
  const counted = total > 0 && spent.every((v) => v >= 0);
  const pct = (part: number, whole: number) => Math.round(Math.min(100, Math.max(0, (100 * part) / whole)) * 10) / 10;
  const cores = b.cores ?? [];
  const perCore = total / cores.length;

  const [used, arc, cache, swap] = b.mem;
  return {
    ts,
    cpu: counted
      ? { user: pct(spent[0], total), system: pct(spent[1], total), iowait: pct(spent[2], total), steal: pct(spent[3], total) }
      : null,
    cores: counted && a.cores?.length === cores.length ? cores.map((v, i) => pct(v - a.cores![i], perCore)) : [],
    memory: { programs: used - arc, arc, cache, swap },
    volumes: names.volumes.map((v) => {
      const [volumeUsed, size] = b.vol[volumeKey(v)] ?? [0, 0];
      return size > 0 ? pct(volumeUsed, size) : null;
    }),
    disks: names.disks.map(({ name }) => {
      const r = rate(a.io[name], b.io[name]);
      return r && { read: r[0], write: r[1] };
    }),
    nics: names.nics.map((name) => {
      const r = rate(a.net[name], b.net[name]);
      return r && { up: r[0], down: r[1] };
    }),
  };
}
