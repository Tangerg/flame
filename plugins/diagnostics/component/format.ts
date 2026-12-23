import { formatDuration } from "@flame/ui";

export type Formatters = ReturnType<typeof makeFormatters>;

export function makeFormatters(locale: string) {
  const count = new Intl.NumberFormat(locale);
  const clock = new Intl.DateTimeFormat(locale, { timeStyle: "medium" });
  const moment = new Intl.DateTimeFormat(locale, {
    year: "numeric",
    month: "short",
    day: "numeric",
    hour: "numeric",
    minute: "2-digit",
    second: "2-digit",
    fractionalSecondDigits: 3,
  });
  const duration = (ms: number) => formatDuration(locale, ms);
  return {
    count: (value: number) => count.format(value),
    clock: (ms: number) => clock.format(ms),
    /** To the millisecond, which is what a server's own records are matched by. */
    moment: (ms: number) => moment.format(ms),
    duration,
    amount: (value: number, unit: string) =>
      unit === "ms"
        ? duration(value)
        : [count.format(value), unit].filter(Boolean).join(" "),
  };
}
