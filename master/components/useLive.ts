"use client";

import { useEffect, useState } from "react";

// useLive fetches a URL now and every `everyMs` after (0 = just once, null URL =
// not at all). Failed polls keep the last good answer; a new URL drops it.
export function useLive<T>(url: string | null, everyMs: number): { data: T | null; loading: boolean } {
  const [answer, setAnswer] = useState<{ url: string; data: T | null } | null>(null);

  useEffect(() => {
    if (!url) return;
    let alive = true;
    async function load(from: string) {
      let data: T | null = null;
      try {
        const res = await fetch(from, { cache: "no-store" });
        if (res.ok) data = await res.json();
      } catch {
        /* offline: same as a failed poll */
      }
      if (alive) setAnswer((prev) => (data || prev?.url !== from ? { url: from, data } : prev));
    }
    void load(url);
    const timer = everyMs > 0 ? setInterval(() => load(url), everyMs) : undefined;
    return () => {
      alive = false;
      clearInterval(timer);
    };
  }, [url, everyMs]);

  const current = answer && answer.url === url ? answer : null;
  return { data: current?.data ?? null, loading: url !== null && !current };
}
