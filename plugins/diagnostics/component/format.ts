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
  const lengths = (["millisecond", "second", "minute"] as const).map(
    (unit) =>
      new Intl.NumberFormat(locale, {
        style: "unit",
        unit,
        maximumSignificantDigits: 3,
      }),
  );
  const duration = (ms: number) =>
    ms < 1_000
      ? lengths[0]!.format(ms)
      : ms < 60_000
        ? lengths[1]!.format(ms / 1_000)
        : lengths[2]!.format(ms / 60_000);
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
