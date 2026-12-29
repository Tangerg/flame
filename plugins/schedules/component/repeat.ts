import type { Translate } from "@flame/component-sdk";
import { formatClock } from "@flame/ui";

export const KINDS = [
  "minutes",
  "hours",
  "daily",
  "weekly",
  "monthly",
  "custom",
] as const;
export type Kind = (typeof KINDS)[number];

/** A cron expression as people say it. What its kind has no use for holds a default. */
export interface Repeat {
  kind: Kind;
  /** Minutes or hours between two firings. */
  every: number;
  minute: number;
  hour: number;
  /** Days of the week; 0 is Sunday. */
  weekdays: readonly number[];
  /** Day of the month. */
  day: number;
}

const DEFAULTS = {
  every: 1,
  minute: 0,
  hour: 9,
  weekdays: [1],
  day: 1,
} as const;
const WEEKDAY_NAMES = ["sun", "mon", "tue", "wed", "thu", "fri", "sat"];
const WEEK = [0, 1, 2, 3, 4, 5, 6];
const WORKDAYS = "1,2,3,4,5";

function numberIn(field: string, least: number, most: number) {
  const value = /^\d{1,2}$/.test(field) ? Number(field) : NaN;
  return value >= least && value <= most ? value : undefined;
}

// Only a step that divides the hour or the day leaves equal gaps.
function stepOf(field: string, whole: number) {
  const step = /^\*\/\d{1,2}$/.test(field) ? Number(field.slice(2)) : 0;
  return step > 1 && step < whole && whole % step === 0 ? step : undefined;
}

function weekdaysOf(field: string) {
  const dayOf = (text: string) => {
    const named = WEEKDAY_NAMES.indexOf(text.toLowerCase());
    return named < 0 ? numberIn(text, 0, 6) : named;
  };
  const days = new Set<number>();
  for (const part of field.split(",")) {
    const [first, last = first, ...more] = part.split("-").map(dayOf);
    if (first === undefined || last === undefined || more.length) return;
    for (let day = first; day <= last; day += 1) {
      days.add(day);
    }
  }
  return days.size > 0 ? [...days].sort() : undefined;
}

export function repeatOf(cron: string): Repeat {
  const fields = cron.trim().split(/\s+/);
  const [minutes = "", hours = "", days = "", months, weekdays = ""] = fields;
  const custom: Repeat = { ...DEFAULTS, kind: "custom" };
  if (fields.length !== 5 || months !== "*") return custom;

  const eachDay = days === "*" && weekdays === "*";
  const everyMinutes = stepOf(minutes, 60);
  if (everyMinutes && hours === "*" && eachDay) {
    return { ...custom, kind: "minutes", every: everyMinutes };
  }

  const minute = numberIn(minutes, 0, 59);
  if (minute === undefined) return custom;
  const everyHours = hours === "*" ? 1 : stepOf(hours, 24);
  if (everyHours && eachDay) {
    return { ...custom, kind: "hours", every: everyHours, minute };
  }

  const hour = numberIn(hours, 0, 23);
  if (hour === undefined) return custom;
  const at = { ...custom, hour, minute };
  if (eachDay) return { ...at, kind: "daily" };
  const chosen = days === "*" ? weekdaysOf(weekdays) : undefined;
  if (chosen) return { ...at, kind: "weekly", weekdays: chosen };
  const day = weekdays === "*" ? numberIn(days, 1, 31) : undefined;
  return day === undefined ? custom : { ...at, kind: "monthly", day };
}

export function cronOf({
  kind,
  every,
  minute,
  hour,
  weekdays,
  day,
}: Repeat): string {
  switch (kind) {
    case "minutes":
      return `*/${every} * * * *`;
    case "hours":
      return `${minute} ${every > 1 ? `*/${every}` : "*"} * * *`;
    case "daily":
      return `${minute} ${hour} * * *`;
    case "weekly": {
      const days = [...weekdays].sort().join(",");
      return `${minute} ${hour} * * ${days === WORKDAYS ? "1-5" : days}`;
    }
    case "monthly":
      return `${minute} ${hour} ${day} * *`;
    case "custom":
      return "";
  }
}

/** The days of a week in the order the locale begins it. */
export function weekOf(locale: string) {
  const { firstDay } = new Intl.Locale(locale).getWeekInfo();
  return WEEK.map((day) => (day + firstDay) % WEEK.length);
}

export function weekdayName(
  locale: string,
  day: number,
  weekday: "long" | "short",
) {
  // 2 August 2026 is a Sunday.
  return new Intl.DateTimeFormat(locale, { weekday, timeZone: "UTC" }).format(
    Date.UTC(2026, 7, 2 + day),
  );
}

/** How often it fires, in words where there are any. */
export function repeatText(cron: string, locale: string, t: Translate): string {
  const { kind, every, minute, hour, weekdays, day } = repeatOf(cron);
  const time = formatClock(locale, new Date(2026, 0, 1, hour, minute));
  switch (kind) {
    case "minutes":
      return t("repeat.minutes", { n: every });
    case "hours": {
      const hours =
        every > 1 ? t("repeat.hours", { n: every }) : t("repeat.hourly");
      return minute > 0 ? t("repeat.pastHour", { hours, minute }) : hours;
    }
    case "daily":
      return t("repeat.daily", { time });
    case "weekly":
      if (weekdays.join() === WORKDAYS) return t("repeat.workdays", { time });
      if (weekdays.length === WEEK.length) return t("repeat.daily", { time });
      return t("repeat.weekly", {
        time,
        days: new Intl.ListFormat(locale).format(
          weekdays.map((weekday) =>
            // Chinese says the short names in a sentence too.
            weekdayName(
              locale,
              weekday,
              locale.startsWith("zh") ? "short" : "long",
            ),
          ),
        ),
      });
    case "monthly":
      return t("repeat.monthly", { day, time });
    case "custom":
      return `Cron ${cron}`;
  }
}

/** The same, with the zone its clock is in when the reader's is another. */
export function repeatInZone(
  { cron, timeZone }: { cron: string; timeZone: string },
  locale: string,
  t: Translate,
) {
  const repeat = repeatText(cron, locale, t);
  const { kind } = repeatOf(cron);
  const zone =
    kind !== "minutes" && kind !== "hours" && foreignZone(timeZone, locale);
  return zone ? t("repeat.inZone", { repeat, zone }) : repeat;
}

export const readerZone = () =>
  Intl.DateTimeFormat().resolvedOptions().timeZone;

const canonicalZone = (timeZone: string) =>
  new Intl.DateTimeFormat("en", { timeZone }).resolvedOptions().timeZone;

/** Names a time zone the reader is not in. */
export function foreignZone(timeZone: string, locale: string) {
  try {
    const zone = canonicalZone(timeZone);
    if (zone === canonicalZone(readerZone())) return;
    if (zone === "UTC") return zone;
    return new Intl.DateTimeFormat(locale, {
      timeZone,
      timeZoneName: "shortGeneric",
    })
      .formatToParts()
      .find(({ type }) => type === "timeZoneName")?.value;
  } catch (error) {
    // The Runtime can know a zone that this browser does not.
    if (error instanceof RangeError) return timeZone;
    throw error;
  }
}
