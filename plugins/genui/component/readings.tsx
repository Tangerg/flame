import {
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
  const { t, preview } = useDisplay();
  return (
    <>
      <span aria-hidden="true">{preview ? "…" : "—"}</span>
      {!preview && <span className="sr-only">{t("data.missing")}</span>}
    </>
  );
}

function Reading({
  value,
  unit,
  signed,
}: {
  value: unknown;
  unit?: string;
  signed?: boolean;
}) {
  const { locale } = useDisplay();
  const content = readingText(value, locale, signed);
  if (!content?.trim()) return <MissingValue />;
  return (
    <>
      {content}
      {unit && (
        <span style={{ fontSize: "0.85em" }}>
          {unit === "%" || unit === "°" ? "" : " "}
          {unit}
        </span>
      )}
    </>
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
  const { t, locale, preview } = useDisplay();
  const amount = numeric(value);
  const total = numeric(max);
  if (
    amount === undefined ||
    total === undefined ||
    total <= 0 ||
    amount < 0 ||
    amount > total
  ) {
    if (preview) return <Skeleton style={{ height: "2rem" }} />;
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
  return (
    <Bar value={amount} max={total} locale={locale}>
      <Label>{label}</Label>
      <Bar.Output />
      <Bar.Track>
        <Bar.Fill />
      </Bar.Track>
    </Bar>
  );
}

export const readings = {
  metric: ({ props }) => {
    const unit = props.unit && text(props.unit);
    return (
      <div
        style={{
          minWidth: 0,
          overflowWrap: "anywhere",
          display: "grid",
          alignContent: "start",
          gap: token.space.s1,
        }}
      >
        <Stats
          values={[
            [text(props.label), <Reading value={props.value} unit={unit} />],
          ]}
          style={{
            paddingBlock: 0,
            // Stats uses inline-size containment. A wrapping Row still needs
            // a preferred width even when this metric has no baseline.
            containIntrinsicInlineSize: tileInlineSize,
          }}
        />
        {props.baseline && (
          <Metadata>
            {text(props.baseline.label)} ·{" "}
            <bdi>
              <Reading
                value={calculate("subtract", props.value, props.baseline.value)}
                unit={unit}
                signed
              />
            </bdi>
          </Metadata>
        )}
      </div>
    );
  },
  facts: ({ props }) => (
    <Facts
      values={props.entries.map(({ label, value }) => [
        text(label),
        <Reading value={value} />,
      ])}
    />
  ),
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
