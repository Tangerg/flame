import type { Translate } from "@flame/component-sdk";
import { Label, Metadata, Meter, ProgressBar, Readout } from "@flame/ui";
import { calculate, numeric } from "../contracts/quantities";
import { valueText } from "../contracts/records";
import { text, useDisplay, type Renderers } from "./display";

/**
 * Format estimates at the display boundary. Exact decimal strings, record
 * keys, comparisons and the source table retain their original precision.
 */
export function readingText(value: unknown, locale: string, signed = false) {
  if (typeof value !== "number") return valueText(value);
  const rounded = Number.isInteger(value)
    ? value
    : Number(value.toPrecision(12));
  return (
    (rounded === value ? "" : "≈") +
    rounded.toLocaleString(locale, {
      signDisplay: signed ? "exceptZero" : "negative",
      maximumSignificantDigits: 17,
    })
  );
}

function BoundedReading({
  label,
  value,
  max,
  progress,
}: {
  label: string;
  value: unknown;
  max: unknown;
  progress?: boolean;
}) {
  const { t, locale } = useDisplay();
  const amount = numeric(value);
  const total = numeric(max);
  if (
    amount === undefined ||
    total === undefined ||
    total <= 0 ||
    amount < 0 ||
    amount > total
  ) {
    const issue =
      total === 0 && amount === 0
        ? "data.noTotal"
        : value == null || max == null
          ? "data.unavailable"
          : "data.outOfRange";
    return (
      <div style={{ minWidth: 0, overflowWrap: "anywhere" }}>
        <Label>{label}</Label>
        <Metadata>{t(issue)}</Metadata>
      </div>
    );
  }
  const Bar = progress ? ProgressBar : Meter;
  return <Bar label={label} value={amount} max={total} locale={locale} />;
}

function readoutLabels(t: Translate, copyLabel = t("common.copyDetails")) {
  return {
    copyLabel,
    copiedLabel: t("common.copied"),
    missingLabel: t("data.missing"),
  };
}

export const readings = {
  sentence: ({ props, context }) => {
    const { t, locale } = useDisplay();
    const source = context.componentModel.properties.parts;
    return (
      <Readout
        {...readoutLabels(t)}
        parts={props.parts.map((item, index) => {
          const value = readingText(item, locale);
          return typeof source[index] === "string" && value !== undefined
            ? value
            : { value };
        })}
      />
    );
  },
  metric: ({ props }) => {
    const { t, locale } = useDisplay();
    const label = text(props.label);
    const unit = props.unit && text(props.unit);
    return (
      <Readout
        {...readoutLabels(t, t("data.copyMetric", { label }))}
        metric={{ label, value: readingText(props.value, locale), unit }}
        change={
          props.baseline && {
            label: text(props.baseline.label),
            value: readingText(
              calculate("subtract", props.value, props.baseline.value),
              locale,
              true,
            ),
            unit,
          }
        }
      />
    );
  },
  facts: ({ props }) => {
    const { t, locale } = useDisplay();
    return (
      <Readout
        {...readoutLabels(t)}
        layout={props.layout}
        entries={props.entries.map(({ label, value, unit }) => ({
          label: text(label),
          value: readingText(value, locale),
          unit: unit && text(unit),
        }))}
      />
    );
  },
  meter: ({ props }) => (
    <BoundedReading
      label={text(props.label)}
      value={props.value}
      max={props.max}
    />
  ),
  progressIndicator: ({ props, context }) => (
    <BoundedReading
      progress
      label={text(props.label)}
      value={props.value}
      max={
        context.componentModel.properties.max === undefined ? 100 : props.max
      }
    />
  ),
} satisfies Partial<Renderers>;
