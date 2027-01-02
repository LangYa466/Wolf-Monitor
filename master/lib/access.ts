import { NextRequest, NextResponse } from "next/server";
import { isPublicDashboard } from "./db";
import { clientIp } from "./net";
import { retryAfterSec, takeToken } from "./ratelimit";
import { currentUser } from "./session";

// Shields the small pg pool from anonymous floods. An open page makes up to
// 0.7 requests a second, and a household shares one address.
const GUEST_RL_CAPACITY = 60;
const GUEST_RL_REFILL_PER_SEC = 2;

// authorizeViewer admits whoever may see the dashboard: signed-in admins, and
// guests while it is public. Callers strip what guests must not get. Pass the
// node id from the URL when there is one.
export async function authorizeViewer(
  req: NextRequest,
  nodeId?: string,
): Promise<{ guest: boolean } | NextResponse> {
  if (await currentUser()) return { guest: false };
  if (!(await isPublicDashboard())) {
    return NextResponse.json({ error: "unauthorized" }, { status: 401 });
  }
  // Guests only know opaque ids. Answering to a hostname would confirm that it
  // exists.
  if (nodeId !== undefined && !/^\d{1,10}$/.test(nodeId)) {
    return NextResponse.json({ error: "not found" }, { status: 404 });
  }
  const ip = clientIp(req.headers) ?? "unknown";
  if (!takeToken(`ip-guest:${ip}`, GUEST_RL_CAPACITY, GUEST_RL_REFILL_PER_SEC)) {
    return NextResponse.json(
      { error: "rate limited" },
      { status: 429, headers: { "Retry-After": String(retryAfterSec(GUEST_RL_REFILL_PER_SEC)) } },
    );
  }
  return { guest: true };
}
