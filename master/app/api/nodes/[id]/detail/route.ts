import { NextRequest, NextResponse } from "next/server";
import { RETENTION_MS } from "@/lib/db";
import { getDetail } from "@/lib/detail";
import { logError } from "@/lib/log";
import { currentUser } from "@/lib/session";

// Breakdown of one node: cores, memory, disks, interfaces and programs. Never
// for guests, whatever the dashboard setting.
export const runtime = "nodejs";
export const dynamic = "force-dynamic";

const MAX_POINTS = 600;

export async function GET(
  req: NextRequest,
  { params }: { params: Promise<{ id: string }> },
) {
  const { id } = await params;
  try {
    if (!(await currentUser())) {
      return NextResponse.json({ error: "unauthorized" }, { status: 401 });
    }
    const sp = req.nextUrl.searchParams;
    const limit = Math.min(Math.max(Number(sp.get("limit")) || MAX_POINTS, 1), MAX_POINTS);
    const windowMs = Math.min(Math.max(Number(sp.get("window")) || RETENTION_MS, 1), RETENTION_MS);
    return NextResponse.json(
      { detail: await getDetail(id, windowMs, limit) },
      { headers: { "Cache-Control": "no-store, private" } },
    );
  } catch (err) {
    logError("getDetail failed:", err);
    return NextResponse.json({ error: "storage error" }, { status: 500 });
  }
}
