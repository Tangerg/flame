import { useMemo, useRef, useState, type CSSProperties } from "react";
import type { Translate } from "@flame/component-sdk";
import { X } from "@flame/icons/react";
import {
  Button,
  Icon,
  Plot,
  RecordMeta,
  StatSwitch,
  Tooltip,
  type PlotRow,
} from "@flame/ui";
import * as token from "@flame/ui/tokens.stylex";
import {
  costLabel,
  costText,
  measured,
  MEASURES,
  type Formatters,
  type Measure,
} from "./figures";
import type { Days } from "./reports";

/** Beyond this many days a bar is too thin to point at. */
const MOST_BARS = 92;

/** Taller than the line it stands on, it must not move the figures when it appears. */
const clearDay: CSSProperties = {
  display: "inline-flex",
  marginBlock: `calc(-1 * ${token.space.s1})`,
};

export function Overview({
  days: { totals, days },
  currency,
  measure,
  onMeasureChange,
  day,
  onDayChange,
  t,
  fmt,
  locale,
}: {
  days: Days;
  currency: string;
  measure: Measure;
  onMeasureChange: (measure: Measure) => void;
  day: string | undefined;
  onDayChange: (day: string | undefined) => void;
  t: Translate;
  fmt: Formatters;
  locale: string;
}) {
  const [preview, setPreview] = useState<string | null>(null);
  const chosen = useRef<HTMLElement>(null);
  const shown = preview ?? day;
  const bucket = shown
    ? days.find((entry) => entry.day === shown)?.bucket
    : totals;
  const label = (field: Measure) =>
    field === "cost" ? costLabel(totals, t) : t(`fact.tokens.${field}Tokens`);
  const text = (field: Measure) => {
    if (!bucket) return field === "cost" ? fmt.money(0, currency) : "0";
    if (field === "cost") return costText(bucket, fmt);
    const value = measured(bucket, field, currency);
    return value === undefined ? "" : fmt.figure(value);
  };
  const measureLabel = label(measure);
  const plot = useMemo(() => {
    const cost = measure === "cost";
    return {
      rows: days.map(({ day, bucket }): PlotRow => {
        // A day without attempts used nothing; one whose attempts went unreported is unknown.
        const value = bucket ? measured(bucket, measure, currency) : 0;
        return {
          key: day,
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
  }, [days, measure, measureLabel, currency, fmt]);
  const coverage = bucket?.coverage;
  const attempts = coverage?.possible ?? 0;
  const priced = (coverage?.estimated ?? 0) + (coverage?.priced ?? 0);
  return (
    <section
      aria-label={t("overview.title")}
      style={{ display: "grid", gap: token.layout.contentGap }}
    >
      <RecordMeta>
        <span>
          {shown ? fmt.day(shown) : fmt.days(days[0]!.day, days.at(-1)!.day)}
        </span>
        <span>
          {t(
            coverage && (coverage.reported !== attempts || priced !== attempts)
              ? "overview.summary"
              : "overview.attempts",
            {
              count: attempts,
              calls: fmt.count(attempts),
              reported: fmt.count(coverage?.reported ?? 0),
              priced: fmt.count(priced),
            },
          )}
        </span>
        {day && (
          <span style={clearDay}>
            <Tooltip>
              <Button
                aria-label={t("day.clear")}
                onClick={() => {
                  onDayChange(undefined);
                  chosen.current?.focus();
                }}
                variant="ghost"
                isIconOnly
                size="sm"
              >
                <Icon glyph={X} />
              </Button>
              <Tooltip.Content>{t("day.clear")}</Tooltip.Content>
            </Tooltip>
          </span>
        )}
      </RecordMeta>
      <StatSwitch
        aria-label={t("totals.label")}
        value={measure}
        onValueChange={onMeasureChange}
      >
        {MEASURES.map((field) => (
          <StatSwitch.Item
            key={field}
            ref={field === measure ? chosen : undefined}
            value={field}
            label={label(field)}
            disabled={measured(totals, field, currency) === undefined}
          >
            {text(field) || <Missing t={t} />}
          </StatSwitch.Item>
        ))}
      </StatSwitch>
      {days.length > 1 && (
        <Plot
          isBare
          label={t("trend.label", { measure: measureLabel })}
          labels={{
            missing: t("cost.notReported"),
            navigate: t("trend.navigate"),
          }}
          {...plot}
          axis="time"
          locale={locale}
          selectedKey={day}
          onSelectionChange={(key) => onDayChange(key ?? undefined)}
          onPreviewChange={setPreview}
        />
      )}
    </section>
  );
}

export function Missing({ t }: { t: Translate }) {
  return (
    <>
      <span aria-hidden>—</span>
      <span className="sr-only">{t("cost.notReported")}</span>
    </>
  );
}
