import type { Translate, WorkbenchContext } from "@flame/component-sdk";
import type { JSONNumber } from "@frame/sdk/json";
import { METHODS } from "../contracts/methods";
import {
  type MethodInputs,
  type MethodOutputs,
  type Money,
} from "./methods.generated";

export type Header = MethodOutputs[typeof METHODS.list]["reports"][number];
export type Report = MethodOutputs[typeof METHODS.get];
export type Bucket = Report["summary"]["totals"];
export type Period = MethodInputs[typeof METHODS.capture]["period"];
export type BoundContext = WorkbenchContext & {
  readonly binding: NonNullable<WorkbenchContext["binding"]>;
};
export const PERIODS = ["daily", "weekly"] as const satisfies readonly Period[];
export type Formatters = ReturnType<typeof makeFormatters>;
export function makeFormatters(locale: string, t: Translate) {
  const number = new Intl.NumberFormat(locale);
  const day = new Intl.DateTimeFormat(locale, {
    timeZone: "UTC",
    weekday: "short",
    month: "short",
    day: "numeric",
  });
  const dateTime = new Intl.DateTimeFormat(locale, {
    dateStyle: "medium",
    timeStyle: "short",
  });
  const dateTimeWithSeconds = new Intl.DateTimeFormat(locale, {
    dateStyle: "medium",
    timeStyle: "medium",
  });
  return {
    count: (value?: JSONNumber | string) =>
      value === undefined
        ? t("cost.notReported")
        : typeof value === "string"
          ? number.format(BigInt(value))
          : typeof value === "object"
            ? value.toString()
            : number.format(value),
    money: (amounts: readonly Money[]) =>
      amounts
        .map(({ amount, currency }) => {
          const format = new Intl.NumberFormat(locale, {
            style: "currency",
            currency,
          });
          const cent = 10 ** -format.resolvedOptions().maximumFractionDigits!;
          const value = Number(amount);
          // A charge too small to round up is still not free.
          return value > 0 && value < cent / 2
            ? "<" + format.format(cent)
            : format.format(value);
        })
        .join(" + ") || t("cost.notReported"),
    /** Every digit the archive holds. */
    exactMoney: (amounts: readonly Money[]) =>
      amounts
        .map(({ amount, currency }) =>
          new Intl.NumberFormat(locale, {
            style: "currency",
            currency,
            maximumFractionDigits: 20,
          }).format(amount as Intl.StringNumericLiteral),
        )
        .join(" + ") || t("cost.notReported"),
    /** A calendar day such as "2026-12-24", which has no time zone of its own. */
    day: (key: string) => day.format(new Date(key)),
    time: (iso: string) => dateTime.format(new Date(iso)),
    timeWithSeconds: (iso: string) => dateTimeWithSeconds.format(new Date(iso)),
    range: (since: string, end: string, seconds: boolean) =>
      (seconds ? dateTimeWithSeconds : dateTime).formatRange(
        new Date(since),
        new Date(end),
      ),
  };
}
/** Names each report by the time it covers, and tells apart those saved within
 * the same minute or the same second. */
export function reportNames(
  headers: readonly (Header | undefined)[],
  fmt: Formatters,
) {
  const byId = new Map<string, Header>();
  for (const header of headers) if (header) byId.set(header.id, header);
  const byMinute = Map.groupBy(
    byId.values(),
    (header) => `${header.period}:${fmt.time(header.observedAt)}`,
  );
  const collisions = new Map<string, { suffix?: string }>();
  for (const sameMinute of byMinute.values()) {
    if (sameMinute.length === 1) continue;
    const bySecond = Map.groupBy(sameMinute, ({ observedAt }) =>
      fmt.timeWithSeconds(observedAt),
    );
    for (const sameSecond of bySecond.values()) {
      if (sameSecond.length === 1) {
        collisions.set(sameSecond[0]!.id, {});
        continue;
      }
      for (const { id } of sameSecond) {
        const tail = id.slice(-8);
        const tied = sameSecond.some(
          (other) => other.id !== id && other.id.endsWith(tail),
        );
        collisions.set(id, { suffix: tied ? id : tail });
      }
    }
  }
  return (header: Header) => {
    const collision = collisions.get(header.id);
    const range = fmt.range(
      header.since ?? header.observedAt,
      header.observedAt,
      collision !== undefined,
    );
    return collision?.suffix ? `${range} · ${collision.suffix}` : range;
  };
}

export type ReportName = ReturnType<typeof reportNames>;
