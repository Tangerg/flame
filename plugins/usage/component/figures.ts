import type { Translate } from "@flame/component-sdk";
import type { UsageSummary } from "@flame/runtime-client/wire";

export const TOKENS = [
  "input",
  "output",
  "cacheRead",
  "cacheWrite",
  "reasoning",
] as const;

/** What the figures, the plot and the table's shares compare. */
export const MEASURES = ["cost", "input", "output"] as const;
export type Measure = (typeof MEASURES)[number];

export type Formatters = ReturnType<typeof makeFormatters>;

export function makeFormatters(locale: string) {
  const count = new Intl.NumberFormat(locale);
  const compact = new Intl.NumberFormat(locale, {
    notation: "compact",
    maximumSignificantDigits: 3,
  });
  const day = new Intl.DateTimeFormat(locale, {
    timeZone: "UTC",
    weekday: "short",
    year: "numeric",
    month: "short",
    day: "numeric",
  });
  const days = new Intl.DateTimeFormat(locale, {
    timeZone: "UTC",
    dateStyle: "medium",
  });
  const observed = new Intl.DateTimeFormat(locale, {
    dateStyle: "medium",
    timeStyle: "short",
  });
  return {
    count: (value: number | string) =>
      count.format(typeof value === "string" ? BigInt(value) : value),
    /** Short enough for a headline. The accounting details state it exactly. */
    figure: (value: number) =>
      value < 100_000 ? count.format(value) : compact.format(value),
    money(amount: number, currency: string) {
      const format = new Intl.NumberFormat(locale, {
        style: "currency",
        currency,
      });
      const cent = 10 ** -format.resolvedOptions().maximumFractionDigits!;
      // A charge too small to round up is still not free.
      return amount > 0 && amount < cent / 2
        ? "<" + format.format(cent)
        : format.format(amount);
    },
    exactMoney: (amount: string, currency: string) =>
      new Intl.NumberFormat(locale, {
        style: "currency",
        currency,
        maximumFractionDigits: 9,
      }).format(Number(amount)),
    /** An amount on the plot's axis. */
    moneyTick: (currency: string) => {
      const format = new Intl.NumberFormat(locale, {
        style: "currency",
        currency,
        trailingZeroDisplay: "stripIfInteger",
      });
      return (value: number) => format.format(value);
    },
    /** A calendar day such as "2026-12-24", which has no time zone of its own. */
    day: (key: string) => day.format(new Date(key)),
    days: (first: string, last: string) =>
      days.formatRange(new Date(first), new Date(last)),
    observedAt: (iso: string) => observed.format(new Date(iso)),
  };
}

export function costText({ cost }: UsageSummary, fmt: Formatters) {
  return cost ? fmt.money(Number(cost.amount), cost.currency) : "";
}

/** Undefined when no call reported it, which is not zero. */
export function measured({ cost, tokens }: UsageSummary, measure: Measure) {
  const value = measure === "cost" ? cost?.amount : tokens?.[measure];
  return value === undefined ? undefined : Number(value);
}

/** Tokens count as known, not as the total, while a call has reported none. */
export function tokenLabel(
  field: (typeof TOKENS)[number],
  { calls, reported }: UsageSummary,
  t: Translate,
) {
  return t(
    reported > 0 && reported === calls
      ? `fact.tokens.${field}Tokens`
      : `fact.known.${field}Tokens`,
  );
}
