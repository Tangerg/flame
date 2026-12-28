import { useMemo } from "react";
import type { Translate } from "@flame/component-sdk";
import { MetricTrend } from "@flame/ui";
import {
  costText,
  measured,
  MEASURES,
  type Formatters,
  type Measure,
} from "./figures";
import type { Days } from "./reports";

/** Beyond this many days a bar is too thin to point at. */
const MOST_BARS = 92;

const NO_CALLS = { calls: 0, reported: 0, priced: 0 };

export function Overview({
  days: { totals, days },
  measure,
  onMeasureChange,
  day,
  onDayChange,
  t,
  fmt,
  locale,
}: {
  days: Days;
  measure: Measure;
  onMeasureChange: (measure: Measure) => void;
  day: string | undefined;
  onDayChange: (day: string | undefined) => void;
  t: Translate;
  fmt: Formatters;
  locale: string;
}) {
  const currency = totals.cost?.currency ?? "USD";
  const label = (field: Measure) =>
    t(field === "cost" ? "fact.estimatedCost" : `fact.tokens.${field}Tokens`);
  const measureLabel = label(measure);
  const plot = useMemo(() => {
    const cost = measure === "cost";
    return {
      locale,
      axis: "time" as const,
      rows: days.map(({ day, bucket }) => {
        // A day without calls used nothing; one whose calls went unreported is unknown.
        const value = bucket ? measured(bucket, measure) : 0;
        return {
          key: day,
          bucket,
          label: fmt.day(day),
          x: Date.parse(day),
          values: [
            value === undefined
              ? undefined
              : {
                  value,
                  text: cost ? fmt.money(value, currency) : fmt.count(value),
                },
          ],
        };
      }),
      series: [
        {
          kind: days.length > MOST_BARS ? ("area" as const) : ("bar" as const),
          label: measureLabel,
        },
      ],
      formatTick: cost ? fmt.moneyTick(currency) : undefined,
    };
  }, [days, measure, measureLabel, currency, fmt, locale]);
  return (
    <MetricTrend
      label={t("overview.title")}
      labels={{
        metrics: t("totals.label"),
        plot: t("trend.label", { measure: measureLabel }),
        missing: t("cost.notReported"),
        navigate: t("trend.navigate"),
        clear: t("day.clear"),
      }}
      plot={plot}
      value={measure}
      onValueChange={onMeasureChange}
      selectedKey={day}
      onSelectionChange={(key) => onDayChange(key ?? undefined)}
      readout={(row) => {
        const bucket = row ? row.bucket : totals;
        const { calls, reported, priced } = bucket ?? NO_CALLS;
        function figure(field: Measure) {
          if (!bucket) return field === "cost" ? fmt.money(0, currency) : "0";
          if (field === "cost") return costText(bucket, fmt);
          const value = measured(bucket, field);
          return value === undefined ? "" : fmt.figure(value);
        }
        return {
          summary: (
            <>
              <span>
                {row?.label ?? fmt.days(days[0]!.day, days.at(-1)!.day)}
              </span>
              <span>
                {t(
                  reported === calls && priced === calls
                    ? "overview.calls"
                    : "overview.summary",
                  {
                    count: calls,
                    calls: fmt.count(calls),
                    reported: fmt.count(reported),
                    priced: fmt.count(priced),
                  },
                )}
              </span>
            </>
          ),
          metrics: MEASURES.map((field) => ({
            value: field,
            label: label(field),
            disabled: measured(totals, field) === undefined,
            figure: figure(field) || undefined,
          })),
        };
      }}
    />
  );
}
