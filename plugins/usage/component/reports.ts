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

/** Where a period up to now begins; absent for everything the Runtime retains. */
const startOf = (period: Period) =>
  period === "all"
    ? undefined
    : midnight(calendarDay(new Date()), 1 - Number(period));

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
  period: Period,
  signal: AbortSignal,
) {
  const from = startOf(period);
  const report = await readReport(
    context,
    { from, groupBy: ["day"], zone: zone() },
    signal,
  );
  const recorded = new Map(report.items.map((item) => [item.day!, item]));
  const first = from ? calendarDay(new Date(from)) : report.items[0]?.day;
  const last = calendarDay(new Date(report.observedAt));
  const days: UsageDay[] = [];
  // Day keys step in UTC, where every day has 24 hours.
  if (first)
    for (let at = Date.parse(first); at <= Date.parse(last); at += 86_400_000) {
      const day = new Date(at).toISOString().slice(0, 10);
      days.push({ day, bucket: recorded.get(day) });
    }
  return { period, totals: report.totals, days };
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
  period: Period,
  group: Grouping,
  day: string | undefined,
  signal: AbortSignal,
) {
  const [report, names] = await Promise.all([
    readReport(
      context,
      {
        from: day ? midnight(day) : startOf(period),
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
