const dateTimeCache = new Map<string, Intl.DateTimeFormat>();

function dateTimeFormat(
  locale: string,
  shape: string,
  opts: Intl.DateTimeFormatOptions,
): Intl.DateTimeFormat {
  const key = `${locale}|${shape}`;
  const cached = dateTimeCache.get(key);
  if (cached) return cached;
  const created = new Intl.DateTimeFormat(locale, opts);
  dateTimeCache.set(key, created);
  return created;
}

const relativeTimeCache = new Map<string, Intl.RelativeTimeFormat>();

function relative(
  locale: string,
  value: number,
  unit: Intl.RelativeTimeFormatUnit,
): string {
  const cached = relativeTimeCache.get(locale);
  if (cached) return cached.format(value, unit);
  const created = new Intl.RelativeTimeFormat(locale, { numeric: "auto" });
  relativeTimeCache.set(locale, created);
  return created.format(value, unit);
}

function absolute(locale: string, d: Date, sameYear: boolean): string {
  return sameYear
    ? dateTimeFormat(locale, "md", { month: "short", day: "numeric" }).format(d)
    : dateTimeFormat(locale, "ymd", {
        year: "numeric",
        month: "short",
        day: "numeric",
      }).format(d);
}

function parse(input: string | number | Date | undefined | null): Date | null {
  if (input === undefined || input === null || input === "") return null;
  const d = input instanceof Date ? input : new Date(input);
  return Number.isNaN(d.getTime()) ? null : d;
}

type ClockPrecision = "minute" | "second" | "millisecond";

export function formatClock(
  locale: string,
  input: string | number | Date | undefined | null,
  precision: ClockPrecision = "minute",
): string {
  const d = parse(input);
  if (!d) return "";
  return dateTimeFormat(locale, precision, {
    hour: "numeric",
    minute: "2-digit",
    second: precision === "minute" ? undefined : "2-digit",
    fractionalSecondDigits: precision === "millisecond" ? 3 : undefined,
  }).format(d);
}

const lengthCache = new Map<string, Intl.NumberFormat>();

function length(locale: string, unit: string, value: number): string {
  const key = `${locale}|${unit}`;
  let format = lengthCache.get(key);
  if (!format) {
    format = new Intl.NumberFormat(locale, {
      style: "unit",
      unit,
      unitDisplay: "narrow",
      maximumSignificantDigits: 3,
    });
    lengthCache.set(key, format);
  }
  return format.format(value);
}

/** How long something took: 320ms, 1.42s, 3m 15s, 2h 5m. */
export function formatDuration(locale: string, ms: number): string {
  if (ms < 1_000) return length(locale, "millisecond", ms);
  if (ms < 60_000) return length(locale, "second", ms / 1_000);
  const seconds = Math.round(ms / 1_000);
  const minutes = Math.floor(seconds / 60);
  const parts: [string, number][] =
    minutes < 60
      ? [
          ["minute", minutes],
          ["second", seconds % 60],
        ]
      : [
          ["hour", Math.floor(minutes / 60)],
          ["minute", minutes % 60],
        ];
  return new Intl.ListFormat(locale, { type: "unit", style: "narrow" }).format(
    parts
      .filter(([, value]) => value > 0)
      .map(([unit, value]) => length(locale, unit, value)),
  );
}

export function dayKey(
  input: string | number | Date | undefined | null,
): string | null {
  const d = parse(input);
  if (!d) return null;
  return `${d.getFullYear()}-${d.getMonth() + 1}-${d.getDate()}`;
}

export function formatDay(
  locale: string,
  input: string | number | Date | undefined | null,
): string {
  const d = parse(input);
  if (!d) return "";
  const sameYear = d.getFullYear() === new Date().getFullYear();
  return absolute(locale, d, sameYear);
}

export function formatRelative(
  locale: string,
  input: string | number | Date | undefined | null,
): string {
  const d = parse(input);
  if (!d) return "";

  const now = Date.now();
  const diffMs = now - d.getTime();
  const diffSec = Math.floor(diffMs / 1000);
  const diffMin = Math.floor(diffSec / 60);
  const diffHour = Math.floor(diffMin / 60);
  const diffDay = Math.floor(diffHour / 24);

  if (diffSec < 60) return relative(locale, 0, "second");
  if (diffMin < 60) return relative(locale, -diffMin, "minute");
  if (diffHour < 24) return relative(locale, -diffHour, "hour");
  if (diffDay < 7) return relative(locale, -diffDay, "day");

  const sameYear = d.getFullYear() === new Date(now).getFullYear();
  return absolute(locale, d, sameYear);
}
