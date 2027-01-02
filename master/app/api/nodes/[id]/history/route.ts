import { NextRequest, NextResponse } from "next/server";
import { authorizeViewer } from "@/lib/access";
import { getHistory, publicHistory, RETENTION_MS } from "@/lib/db";
import { logError } from "@/lib/log";

export const runtime = "nodejs";
export const dynamic = "force-dynamic";

const GUEST_WINDOW_MS = 24 * 60 * 60 * 1000;

export async function GET(
  req: NextRequest,
  { params }: { params: Promise<{ id: string }> }
) {
  const { id } = await params;
  try {
    const viewer = await authorizeViewer(req, id);
    if (viewer instanceof NextResponse) return viewer;

    const sp = req.nextUrl.searchParams;
    const limit = Math.min(Number(sp.get("limit") ?? 240) || 240, viewer.guest ? 240 : 2000);
    // Guests are capped to 24h. Reject (not silently clamp) anything bigger so
    // the front-end lock and this gate agree, and ?window=7d never looks like
    // it worked while returning one day.
    const rawWindow = Math.max(Number(sp.get("window") ?? 0) || 0, 0);
    if (viewer.guest && rawWindow > GUEST_WINDOW_MS) {
      return NextResponse.json(
        { error: "guest window exceeds limit", maxWindowMs: GUEST_WINDOW_MS },
        { status: 403 },
      );
    }
    const maxWindow = viewer.guest ? GUEST_WINDOW_MS : RETENTION_MS;
    const points = await getHistory(id, limit, Date.now() - Math.min(rawWindow || maxWindow, maxWindow));
    return NextResponse.json(
      { points: viewer.guest ? publicHistory(points) : points },
      { headers: { "Cache-Control": "no-store" } }
    );
  } catch (err) {
    logError("getHistory failed:", err);
    return NextResponse.json({ error: "storage error" }, { status: 500 });
  }
}
