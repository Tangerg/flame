import { formatClock, formatDuration } from "@flame/ui";
import type { Money } from "@flame/runtime-client/wire";

export type Formatters = ReturnType<typeof makeFormatters>;

export function makeFormatters(locale: string) {
  const count = new Intl.NumberFormat(locale);
  const compact = new Intl.NumberFormat(locale, {
    notation: "compact",
    maximumFractionDigits: 1,
  });
  const kilobytes = new Intl.NumberFormat(locale, {
    style: "unit",
    unit: "kilobyte",
    maximumFractionDigits: 0,
  });
  const day = new Intl.DateTimeFormat(locale, { dateStyle: "long" });
  const moment = new Intl.DateTimeFormat(locale, {
    dateStyle: "medium",
    timeStyle: "medium",
  });
  return {
    count: (value: string | number) => count.format(Number(value)),
    compact: (value: string) => compact.format(Number(value)),
    cost: ({ amount, currency }: Money) =>
      new Intl.NumberFormat(locale, {
        style: "currency",
        currency,
        maximumFractionDigits: 9,
      }).format(Number(amount)),
    size: (bytes: string) => kilobytes.format(Number(bytes) / 1_000),
    day: (iso: string) => day.format(new Date(iso)),
    clock: (iso: string) => formatClock(locale, iso, "second"),
    moment: (iso: string) => moment.format(new Date(iso)),
    duration: (ms: number) => formatDuration(locale, ms),
  };
}
