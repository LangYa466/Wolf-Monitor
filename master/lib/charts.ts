import { ensureSchema, getPool, resolveInternalNodeId } from "./db";
import { encodeNodeId } from "./opaqueid";
import type { Sparkline, Traffic, TrafficDay, TrafficMonth } from "./types";

const TRAFFIC_DAYS = 30;
const TRAFFIC_MONTHS = 12;

export async function getTraffic(idOrOpaque: string): Promise<Traffic> {
  await ensureSchema();
  const nodeId = await resolveInternalNodeId(idOrOpaque);
  const pool = getPool();
  const { rows: days } = await pool.query<TrafficDay>(
    `SELECT day::text AS day, sent::float8 AS sent, recv::float8 AS recv
       FROM traffic_daily WHERE node_id = $1 ORDER BY traffic_daily.day DESC LIMIT $2`,
    [nodeId, TRAFFIC_DAYS],
  );
  const { rows: months } = await pool.query<TrafficMonth>(
    `SELECT to_char(day, 'YYYY-MM') AS month, MIN(day)::text AS from,
            SUM(sent)::float8 AS sent, SUM(recv)::float8 AS recv
       FROM traffic_daily WHERE node_id = $1 GROUP BY 1 ORDER BY 1 DESC LIMIT $2`,
    [nodeId, TRAFFIC_MONTHS],
  );
  return { days: days.reverse(), months };
}

const MINUTE_MS = 60_000;
const SPARK_MINUTES = 60;
const SPARK_TTL_MS = 20_000;

let sparklines: { at: number; data: Promise<Record<string, Sparkline>> } | null = null;

// getSparklines returns the last hour of every node by opaque id. All open
// overview pages share one query.
export function getSparklines(): Promise<Record<string, Sparkline>> {
  const now = Date.now();
  if (!sparklines || now - sparklines.at > SPARK_TTL_MS) {
    const data = querySparklines(now);
    sparklines = { at: now, data };
    data.catch(() => {
      sparklines = null;
    });
  }
  return sparklines.data;
}

async function querySparklines(now: number): Promise<Record<string, Sparkline>> {
  await ensureSchema();
  const first = (Math.floor(now / MINUTE_MS) - SPARK_MINUTES + 1) * MINUTE_MS;
  const { rows } = await getPool().query<{ seq: string; minute: number; cpu: number; net: number }>(
    `SELECT n.seq, h.minute, h.cpu, h.net
       FROM nodes n
      CROSS JOIN LATERAL (
        SELECT ((ts - $1) / $2)::int AS minute, AVG(cpu) AS cpu, AVG(net_up + net_down)::float8 AS net
          FROM metrics_history
         WHERE node_id = n.id AND ts >= $1
         GROUP BY 1) h`,
    [first, MINUTE_MS],
  );
  const bySeq = new Map<string, Sparkline>();
  for (const r of rows) {
    if (r.minute >= SPARK_MINUTES) continue;
    let s = bySeq.get(r.seq);
    if (!s) {
      s = { cpu: Array(SPARK_MINUTES).fill(null), net: Array(SPARK_MINUTES).fill(null) };
      bySeq.set(r.seq, s);
    }
    s.cpu[r.minute] = Math.round(r.cpu * 10) / 10;
    s.net[r.minute] = Math.round(r.net);
  }
  const out: Record<string, Sparkline> = {};
  for (const [seq, s] of bySeq) out[await encodeNodeId(Number(seq))] = s;
  return out;
}
