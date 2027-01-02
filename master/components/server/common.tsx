"use client";

import type { ReactNode } from "react";
import Link from "next/link";
import { ChevronRight, Lock } from "lucide-react";
import { buttonVariants } from "@/components/ui/button";
import type { NodeDetail } from "@/lib/types";
import { useI18n } from "@/lib/i18n";
import { cn } from "@/lib/utils";

export const TABS = ["overview", "cpu", "memory", "disk", "network", "processes"] as const;
export type Tab = (typeof TABS)[number];

// Panel is the card of anything that isn't a chart.
export function Panel({
  title,
  legend,
  children,
  className,
}: {
  title: ReactNode;
  legend?: ReactNode;
  children: ReactNode;
  className?: string;
}) {
  return (
    <section className={cn("rounded-md border border-border bg-card p-4 text-card-foreground", className)}>
      <div className="mb-4 flex flex-wrap items-start justify-between gap-x-3 gap-y-1">
        <h2 className="min-w-0 text-[15px] font-semibold tracking-tight">{title}</h2>
        <div className="ml-auto text-right text-xs text-muted-foreground tnum">{legend}</div>
      </div>
      {children}
    </section>
  );
}

// TabLink is a chart title that opens the tab with the details.
export function TabLink({ onClick, children }: { onClick: () => void; children: ReactNode }) {
  return (
    <button
      type="button"
      onClick={onClick}
      className="group inline-flex items-center gap-0.5 transition-colors hover:text-primary"
    >
      {children}
      <ChevronRight className="size-4 text-muted-foreground transition-transform group-hover:translate-x-0.5 group-hover:text-primary" />
    </button>
  );
}

// SignInNotice stands in for everything the master does not send to guests.
export function SignInNotice({ className }: { className?: string }) {
  const { t } = useI18n();
  return (
    <div
      className={cn(
        "flex flex-col items-center gap-3 rounded-md border border-dashed border-border bg-card/50 px-4 py-10 text-center",
        className,
      )}
    >
      <Lock className="size-5 text-muted-foreground" />
      <p className="text-sm text-muted-foreground">{t("signInForAll")}</p>
      <Link href="/login" className={buttonVariants({ size: "sm" })}>
        {t("login")}
      </Link>
    </div>
  );
}

// WithDetail renders a tab built on the breakdown, or says why there is none.
export function WithDetail({
  detail,
  loading,
  guest,
  children,
}: {
  detail: NodeDetail | null;
  loading: boolean;
  guest: boolean;
  children: (detail: NodeDetail) => ReactNode;
}) {
  const { t } = useI18n();
  if (guest) return <SignInNotice />;
  if (loading) {
    return (
      <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
        <ChartSkeleton className="md:col-span-2" />
        <ChartSkeleton />
        <ChartSkeleton />
      </div>
    );
  }
  if (!detail) {
    return <p className="py-16 text-center text-sm text-muted-foreground">{t("noDetail")}</p>;
  }
  return children(detail);
}

// Pulsing placeholder shown while a chart's history is still loading.
export function ChartSkeleton({ className }: { className?: string }) {
  return (
    <div className={cn("rounded-md border border-border bg-card p-4", className)}>
      <div className="mb-4 flex items-start justify-between gap-2">
        <div className="h-4 w-16 animate-pulse rounded bg-muted" />
        <div className="h-3 w-12 animate-pulse rounded bg-muted" />
      </div>
      <div className="h-[150px] animate-pulse rounded bg-muted/50" />
      <div className="mt-1.5 flex justify-between">
        <div className="h-3 w-8 animate-pulse rounded bg-muted" />
        <div className="h-3 w-8 animate-pulse rounded bg-muted" />
      </div>
    </div>
  );
}

// Bar is a usage bar that turns amber and red as it fills up.
export function Bar({ percent, className }: { percent: number; className?: string }) {
  return (
    <div className={cn("h-1.5 overflow-hidden rounded-full bg-secondary", className)}>
      <div
        className={cn(
          "h-full rounded-full transition-[width] duration-500 motion-reduce:transition-none",
          percent >= 90 ? "bg-destructive" : percent >= 70 ? "bg-warning" : "bg-primary",
        )}
        style={{ width: `${Math.min(100, percent)}%` }}
      />
    </div>
  );
}
