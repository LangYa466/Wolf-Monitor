import { NextRequest, NextResponse } from "next/server";
import { authorizeViewer } from "@/lib/access";
import { getTraffic } from "@/lib/charts";
import { logError } from "@/lib/log";

export const runtime = "nodejs";
export const dynamic = "force-dynamic";

export async function GET(
  req: NextRequest,
  { params }: { params: Promise<{ id: string }> },
) {
  const { id } = await params;
  try {
    const viewer = await authorizeViewer(req, id);
    if (viewer instanceof NextResponse) return viewer;
    return NextResponse.json(await getTraffic(id), { headers: { "Cache-Control": "no-store" } });
  } catch (err) {
    logError("getTraffic failed:", err);
    return NextResponse.json({ error: "storage error" }, { status: 500 });
  }
}
