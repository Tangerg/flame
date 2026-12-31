const dateTimeCache = new Map<string, Intl.DateTimeFormat>();

function dateTime(
  locale: string,
  d: Date,
  options: Intl.DateTimeFormatOptions,
): string {
  const key = `${locale}|${JSON.stringify(options)}`;
  let format = dateTimeCache.get(key);
  if (!format) {
    format = new Intl.DateTimeFormat(locale, options);
    dateTimeCache.set(key, format);
  }
  return format.format(d);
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

// This year goes without saying.
const dayOf = (d: Date, now: number): Intl.DateTimeFormatOptions => ({
  year: d.getFullYear() === new Date(now).getFullYear() ? undefined : "numeric",
  month: "short",
  day: "numeric",
});

function parse(input: string | number | Date | undefined | null): Date | null {
  if (input === undefined || input === null || input === "") return null;
  const d = input instanceof Date ? input : new Date(input);
  return Number.isNaN(d.getTime()) ? null : d;
}

export type ClockPrecision = "minute" | "second" | "millisecond";

const clockOf = (precision: ClockPrecision): Intl.DateTimeFormatOptions => ({
  hour: "numeric",
  minute: "2-digit",
  second: precision === "minute" ? undefined : "2-digit",
  fractionalSecondDigits: precision === "millisecond" ? 3 : undefined,
});

export function formatClock(
  locale: string,
  input: string | number | Date | undefined | null,
  precision: ClockPrecision = "minute",
): string {
  const d = parse(input);
  return d ? dateTime(locale, d, clockOf(precision)) : "";
}

export function formatFullMoment(
  locale: string,
  date: Date,
  precision: ClockPrecision,
) {
  return dateTime(locale, date, {
    year: "numeric",
    month: "short",
    day: "numeric",
    ...clockOf(precision === "minute" ? "second" : precision),
  });
}

/** When something happens: the time, and its date unless that is today. */
export function formatMoment(
  locale: string,
  input: string | number | Date | undefined | null,
  now: number,
  precision: ClockPrecision = "minute",
): string {
  const d = parse(input);
  if (!d) return "";
  const day = dayKey(d) === dayKey(now) ? undefined : dayOf(d, now);
  return dateTime(locale, d, { ...day, ...clockOf(precision) });
}

const lengthCache = new Map<string, Intl.NumberFormat>();

function length(locale: string, unit: string, value: number): string {
  const key = `${locale}|${unit}`;
  let format = lengthCache.get(key);
  if (!format) {
    format = new Intl.NumberFormat(locale, {
      style: "unit",
      unit,
      // The narrow form in Chinese writes milliseconds as "ms" beside 秒.
      unitDisplay: locale.startsWith("zh") ? "short" : "narrow",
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
  now: number,
): string {
  const d = parse(input);
  return d ? dateTime(locale, d, dayOf(d, now)) : "";
}

/** A day as a heading. The last two go by their names. */
export function formatDayHeading(
  locale: string,
  input: string | number | Date | undefined | null,
  now: number,
): string {
  const day = dayKey(input);
  const since = [0, 1].find((days) => {
    const date = new Date(now);
    date.setDate(date.getDate() - days);
    return dayKey(date) === day;
  });
  if (since === undefined) return formatDay(locale, input, now);
  const name = relative(locale, -since, "day");
  return name.charAt(0).toLocaleUpperCase(locale) + name.slice(1);
}

export function formatRelative(
  locale: string,
  input: string | number | Date | undefined | null,
  now: number,
): string {
  const d = parse(input);
  if (!d) return "";

  const diffMs = now - d.getTime();
  const diffSec = Math.floor(diffMs / 1000);
  const diffMin = Math.floor(diffSec / 60);
  const diffHour = Math.floor(diffMin / 60);
  const diffDay = Math.floor(diffHour / 24);

  if (diffSec < 60) return relative(locale, 0, "second");
  if (diffMin < 60) return relative(locale, -diffMin, "minute");
  if (diffHour < 24) return relative(locale, -diffHour, "hour");
  if (diffDay < 7) return relative(locale, -diffDay, "day");
  return formatDay(locale, d, now);
}
