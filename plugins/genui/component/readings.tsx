import {
  CopyButton,
  Facts,
  Label,
  Metadata,
  Meter,
  ProgressBar,
  Skeleton,
  Stats,
} from "@flame/ui";
import * as token from "@flame/ui/tokens.stylex";
import { calculate, numeric } from "../contracts/quantities";
import { valueText } from "../contracts/records";
import { text, useDisplay, type Renderers } from "./display";

export const tileInlineSize = "12em";

// Format estimates at the display boundary. Exact decimal strings, record
// keys, comparisons and the source table retain their original precision.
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

export function MissingValue() {
  const { t, bindings } = useDisplay();
  return (
    <>
      <span aria-hidden="true">{bindings?.closed ? "—" : "…"}</span>
      {bindings?.closed && <span className="sr-only">{t("data.missing")}</span>}
    </>
  );
}

function reading(
  value: unknown,
  locale: string,
  unit?: string,
  signed?: boolean,
) {
  const content = readingText(value, locale, signed);
  if (!content?.trim()) return { text: "—", element: <MissingValue /> };
  const suffix = unit ? (unit === "%" || unit === "°" ? unit : " " + unit) : "";
  return {
    text: content + suffix,
    element: (
      <>
        {content}
        {suffix && <span style={{ fontSize: "0.85em" }}>{suffix}</span>}
      </>
    ),
  };
}

const resultLayout = {
  display: "grid",
  gridTemplateColumns: "minmax(0, 1fr) auto",
  alignItems: "start",
  gap: token.space.s1,
  minWidth: 0,
  maxWidth: "100%",
  overflowWrap: "anywhere",
  color: token.color.muted,
} as const;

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
  const { t, locale, bindings } = useDisplay();
  const amount = numeric(value);
  const total = numeric(max);
  if (
    amount === undefined ||
    total === undefined ||
    total <= 0 ||
    amount < 0 ||
    amount > total
  ) {
    if (!bindings?.closed) return <Skeleton style={{ height: "2rem" }} />;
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

export const readings = {
  sentence: ({ props, context }) => {
    const { t, locale } = useDisplay();
    const parts = props.parts.map((value) => readingText(value, locale));
    if (parts.includes(undefined)) return <MissingValue />;
    const source = context.componentModel.properties.parts;
    return (
      <div style={resultLayout}>
        <div
          dir="auto"
          style={{ color: token.color.foreground, whiteSpace: "pre-wrap" }}
        >
          {parts.map((part, index) =>
            typeof source[index] === "string" ? (
              part
            ) : (
              <bdi
                key={index}
                style={{
                  fontWeight: token.weight.medium,
                  fontVariantNumeric: "tabular-nums",
                }}
              >
                {part}
              </bdi>
            ),
          )}
        </div>
        <CopyButton
          material={parts.join("")}
          label={t("common.copyDetails")}
          copiedLabel={t("common.copied")}
        />
      </div>
    );
  },
  metric: ({ props }) => {
    const { t, locale } = useDisplay();
    const label = text(props.label);
    const unit = props.unit && text(props.unit);
    const main = reading(props.value, locale, unit);
    const delta = props.baseline && {
      label: text(props.baseline.label),
      ...reading(
        calculate("subtract", props.value, props.baseline.value),
        locale,
        unit,
        true,
      ),
    };
    return (
      <div style={resultLayout}>
        <Stats
          values={[[label, main.element]]}
          style={{
            color: token.color.foreground,
            paddingBlock: 0,
            // Inline-size containment still needs a preferred width in a wrapping Row.
            containIntrinsicInlineSize: tileInlineSize,
          }}
        />
        <CopyButton
          material={
            label +
            " · " +
            main.text +
            (delta ? "\n" + delta.label + " · " + delta.text : "")
          }
          label={t("data.copyMetric", { label })}
          copiedLabel={t("common.copied")}
        />
        {delta && (
          <div style={{ gridColumn: "1 / -1" }}>
            <Metadata>
              {delta.label} · <bdi>{delta.element}</bdi>
            </Metadata>
          </div>
        )}
      </div>
    );
  },
  facts: ({ props }) => {
    const { t, locale } = useDisplay();
    const entries = props.entries.map(({ label, value, unit }) => ({
      label: text(label),
      ...reading(value, locale, unit && text(unit)),
    }));
    return (
      <div style={resultLayout}>
        <div style={{ color: token.color.foreground }}>
          <Facts
            layout={props.layout}
            values={entries.map(({ label, element }) => [label, element])}
          />
        </div>
        <CopyButton
          material={entries
            .map(({ label, text }) => label + " · " + text)
            .join("\n")}
          label={t("common.copyDetails")}
          copiedLabel={t("common.copied")}
        />
      </div>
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
