import { NextRequest, NextResponse } from "next/server";
import { authorizeViewer } from "@/lib/access";
import { listNodes, publicNodes } from "@/lib/db";
import { logError } from "@/lib/log";

// Polled by the dashboard for live updates.
// Signed-in admins get the full payload; if the public dashboard is enabled,
// guests get a sanitized payload; otherwise 401.
export const runtime = "nodejs";
export const dynamic = "force-dynamic";

export async function GET(req: NextRequest) {
  try {
    const viewer = await authorizeViewer(req);
    if (viewer instanceof NextResponse) return viewer;
    const nodes = await listNodes();
    return NextResponse.json(
      {
        nodes: viewer.guest ? publicNodes(nodes) : nodes,
        serverTime: Date.now(),
        public: viewer.guest,
      },
      { headers: { "Cache-Control": "no-store" } }
    );
  } catch (err) {
    logError("listNodes failed:", err);
    return NextResponse.json({ error: "storage error" }, { status: 500 });
  }
}
