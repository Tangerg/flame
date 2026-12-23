import { useEffect, useState } from "react";
import type { PluginComponentProps } from "@flame/component-sdk";
import type {
  UsageBucket,
  UsageDimension,
  UsageReport,
  UsageReportRequest,
} from "@flame/runtime-client/wire";

type Context = PluginComponentProps["context"];

export const PERIODS = ["7", "30", "all"] as const;
export type Period = (typeof PERIODS)[number];

export const GROUPS = [
  "byModel",
  "byProvider",
  "byDay",
  "byOrigin",
  "bySession",
  "byProject",
] as const;
export type Grouping = (typeof GROUPS)[number];
const DIMENSIONS: Record<Grouping, UsageDimension[]> = {
  byProvider: ["provider"],
  byModel: ["provider", "model"],
  byDay: ["day"],
  byOrigin: ["origin"],
  bySession: ["session"],
  byProject: ["project"],
};

/** Days start at midnight here, so the plot's days, a period's first one and a chosen one agree. */
const zone = () => Intl.DateTimeFormat().resolvedOptions().timeZone;

function midnight(day: string, days = 0) {
  const [year, month, date] = day.split("-").map(Number);
  return new Date(year!, month! - 1, date! + days).toISOString();
}

function calendarDay(at: Date) {
  const pad = (value: number) => String(value).padStart(2, "0");
  return `${at.getFullYear()}-${pad(at.getMonth() + 1)}-${pad(at.getDate())}`;
}

export interface Scope {
  period: Period;
  /** Absent for everything the Runtime retains. */
  from?: string;
}

export function scopeOf(period: Period): Scope {
  return period === "all"
    ? { period }
    : { period, from: midnight(calendarDay(new Date()), 1 - Number(period)) };
}

async function readReport(
  { runtime }: Context,
  query: UsageReportRequest,
  signal: AbortSignal,
): Promise<UsageReport> {
  const pages = runtime.usage.report(query, signal);
  const { next, ...report } = await pages;
  return {
    ...report,
    items: next ? await pages.autoPagingToArray() : report.items,
  };
}

export interface UsageDay {
  day: string;
  /** Absent when no attempt started that day. */
  bucket?: UsageBucket;
}

export async function readDays(
  context: Context,
  scope: Scope,
  signal: AbortSignal,
) {
  const report = await readReport(
    context,
    { from: scope.from, groupBy: ["day"], zone: zone() },
    signal,
  );
  const recorded = new Map(report.items.map((item) => [item.day!, item]));
  const first = scope.from
    ? calendarDay(new Date(scope.from))
    : report.items[0]?.day;
  const last = calendarDay(new Date(report.observedAt));
  const days: UsageDay[] = [];
  // Day keys step in UTC, where every day has 24 hours.
  if (first)
    for (let at = Date.parse(first); at <= Date.parse(last); at += 86_400_000) {
      const day = new Date(at).toISOString().slice(0, 10);
      days.push({ day, bucket: recorded.get(day) });
    }
  return { scope, totals: report.totals, days };
}
export type Days = Awaited<ReturnType<typeof readDays>>;

async function readNames(
  { runtime }: Context,
  group: Grouping,
  signal: AbortSignal,
) {
  if (group === "bySession") {
    const cards = await runtime.sessions
      .list(undefined, signal)
      .autoPagingToArray();
    return new Map(cards.map(({ session }) => [session.id, session.title]));
  }
  if (group === "byProject") {
    const projects = await runtime.projects
      .list(undefined, signal)
      .autoPagingToArray();
    return new Map(projects.map(({ id, name }) => [id, name]));
  }
  return new Map<string, string>();
}

export async function readSources(
  context: Context,
  { from }: Scope,
  group: Grouping,
  day: string | undefined,
  signal: AbortSignal,
) {
  const [report, names] = await Promise.all([
    readReport(
      context,
      {
        from: day ? midnight(day) : from,
        until: day && midnight(day, 1),
        groupBy: DIMENSIONS[group],
        zone: zone(),
      },
      signal,
    ),
    readNames(context, group, signal),
  ]);
  return { group, day, report, names };
}
export type Sources = Awaited<ReturnType<typeof readSources>>;

export interface Read<Value> {
  loading: boolean;
  value?: Value;
  error?: { cause: unknown };
}

/** Keeps the last value while the next one loads, and after a read fails. */
export function useRead<Value>(
  { track, signal: mounted }: Context,
  read: (signal: AbortSignal) => Promise<Value>,
) {
  const [state, setState] = useState<Read<Value>>({ loading: true });
  useEffect(() => {
    const superseded = new AbortController();
    const signal = AbortSignal.any([mounted, superseded.signal]);
    setState(({ value }) => ({ loading: true, value }));
    track(() => read(signal)).then(
      (value) => {
        if (!signal.aborted) setState({ loading: false, value });
      },
      (cause: unknown) => {
        if (!signal.aborted)
          setState(({ value }) => ({
            loading: false,
            value,
            error: { cause },
          }));
      },
    );
    return () => superseded.abort();
  }, [track, mounted, read]);
  return state;
}
