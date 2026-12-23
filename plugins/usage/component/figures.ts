import type { Translate } from "@flame/component-sdk";
import type { UsageBucket, UsageCoverage } from "@flame/runtime-client/wire";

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
    names: new Intl.Collator(locale, { numeric: true }),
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

/** Billed and estimated amounts belong to different attempts, so together they are what is known. */
export function knownCost(bucket: UsageBucket) {
  const amounts = new Map<string, number>();
  for (const { currency, amount } of [...bucket.cost, ...bucket.estimated])
    amounts.set(currency, (amounts.get(currency) ?? 0) + Number(amount));
  return amounts;
}

export function costText(bucket: UsageBucket, fmt: Formatters) {
  return [...knownCost(bucket)]
    .map(([currency, amount]) => fmt.money(amount, currency))
    .join(" + ");
}

/** Undefined when no attempt reported it, which is not zero. */
export function measured(
  bucket: UsageBucket,
  measure: Measure,
  currency: string,
) {
  if (measure === "cost") return knownCost(bucket).get(currency);
  const tokens = bucket.tokens[measure];
  return tokens === undefined ? undefined : Number(tokens);
}

/** Tokens count as known, not as the total, while an attempt has reported none. */
export function tokenLabel(
  field: (typeof TOKENS)[number],
  { missing, reported }: UsageCoverage,
  t: Translate,
) {
  return t(
    missing === 0 && reported > 0
      ? `fact.tokens.${field}Tokens`
      : `fact.known.${field}Tokens`,
  );
}

export function costLabel(bucket: UsageBucket, t: Translate) {
  return t(bucket.cost.length ? "fact.knownSubtotal" : "fact.estimatedCost");
}
