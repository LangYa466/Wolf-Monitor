import { NextRequest, NextResponse } from "next/server";
import { authorizeViewer } from "@/lib/access";
import { getSparklines } from "@/lib/charts";
import { logError } from "@/lib/log";

// The last hour of CPU and traffic for every node, keyed by opaque id.
export const runtime = "nodejs";
export const dynamic = "force-dynamic";

export async function GET(req: NextRequest) {
  try {
    const viewer = await authorizeViewer(req);
    if (viewer instanceof NextResponse) return viewer;
    return NextResponse.json({ nodes: await getSparklines() }, { headers: { "Cache-Control": "no-store" } });
  } catch (err) {
    logError("getSparklines failed:", err);
    return NextResponse.json({ error: "storage error" }, { status: 500 });
  }
}
