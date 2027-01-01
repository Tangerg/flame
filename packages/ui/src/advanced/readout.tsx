import * as stylex from "@stylexjs/stylex";
import type { ComponentProps, ReactNode } from "react";
import { CopyButton } from "../basic/copy-button";
import { Metadata } from "../basic/metadata";
import { Facts, MissingValue, Stats } from "../basic/records";
import { color, space, weight } from "../tokens.stylex";

const styles = stylex.create({
  result: {
    display: "grid",
    gridTemplateColumns: "minmax(0, 1fr) auto",
    alignItems: "start",
    gap: space.s1,
    minWidth: 0,
    maxWidth: "100%",
    overflowWrap: "anywhere",
    color: color.muted,
  },
  value: { color: color.foreground },
  sentence: { whiteSpace: "pre-wrap" },
  number: { fontWeight: weight.medium, fontVariantNumeric: "tabular-nums" },
  change: { gridColumn: "1 / -1" },
  unit: { fontSize: "0.85em", color: color.foregroundSoft },
});

const tileWidth = "12em";

/** The formatted value excludes the unit, so the unit can be set in smaller type. */
export interface ReadoutValue {
  label: string;
  value: string | undefined;
  unit?: string;
}

/** A figure with its change, named values, or a sentence with isolated substitutions. */
export type ReadoutProps = {
  copyLabel: string;
  copiedLabel: string;
  missingLabel: string;
} & (
  | { metric: ReadoutValue; change?: ReadoutValue }
  | {
      entries: readonly ReadoutValue[];
      layout?: ComponentProps<typeof Facts>["layout"];
    }
  | { parts: readonly (string | { value: string | undefined })[] }
);

function reading({ label, value, unit }: ReadoutValue, missing: string) {
  const suffix = unit ? (unit === "%" || unit === "°" ? unit : " " + unit) : "";
  const available = value?.trim();
  return {
    label,
    text: label + " · " + (available ? value + suffix : "—"),
    content: available ? (
      <>
        {value}
        {suffix && <span {...stylex.props(styles.unit)}>{suffix}</span>}
      </>
    ) : (
      <MissingValue label={missing} />
    ),
  };
}

function ReadoutRoot({
  copyLabel,
  copiedLabel,
  missingLabel,
  ...source
}: ReadoutProps) {
  let material: string;
  let body: ReactNode;
  let extra: ReactNode = null;
  if ("metric" in source) {
    const metric = reading(source.metric, missingLabel);
    material = metric.text;
    body = (
      <div {...stylex.props(styles.value)}>
        <Stats
          values={[[metric.label, metric.content]]}
          style={{ paddingBlock: 0, containIntrinsicInlineSize: tileWidth }}
        />
      </div>
    );
    if (source.change) {
      const change = reading(source.change, missingLabel);
      material += "\n" + change.text;
      extra = (
        <div {...stylex.props(styles.change)}>
          <Metadata>
            {change.label} · <bdi>{change.content}</bdi>
          </Metadata>
        </div>
      );
    }
  } else if ("entries" in source) {
    const entries = source.entries.map((entry) => reading(entry, missingLabel));
    if (!entries.length) return null;
    material = entries.map((entry) => entry.text).join("\n");
    body = (
      <div {...stylex.props(styles.value)}>
        <Facts
          layout={source.layout}
          values={entries.map(({ label, content }) => [label, content])}
        />
      </div>
    );
  } else {
    if (
      source.parts.some(
        (part) => typeof part !== "string" && part.value === undefined,
      )
    ) {
      return <MissingValue label={missingLabel} />;
    }
    material = source.parts
      .map((part) => (typeof part === "string" ? part : part.value))
      .join("");
    body = (
      <div dir="auto" {...stylex.props(styles.value, styles.sentence)}>
        {source.parts.map((part, i) =>
          typeof part === "string" ? (
            part
          ) : (
            <bdi key={i} {...stylex.props(styles.number)}>
              {part.value}
            </bdi>
          ),
        )}
      </div>
    );
  }
  return (
    <div {...stylex.props(styles.result)}>
      {body}
      <CopyButton
        material={material}
        label={copyLabel}
        copiedLabel={copiedLabel}
      />
      {extra}
    </div>
  );
}

/** Presents localized readings and copies the same labels, units and values. */
export const Readout = Object.assign(ReadoutRoot, { tileWidth });
