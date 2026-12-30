import * as stylex from "@stylexjs/stylex";
import { readColor } from "./color-field";
import { InlineLiteral } from "./literal-block";
import { layout, radius, space, type } from "../tokens.stylex";

const styles = stylex.create({
  root: {
    containerType: "inline-size",
    display: "grid",
    gridTemplateColumns: "max-content minmax(0,1fr)",
    alignItems: "center",
    columnGap: layout.contentGap,
    minWidth: 0,
  },
  swatch: {
    gridRow: { default: "span 2", "@container (width < 18rem)": "1" },
    width: {
      default: "clamp(2.5rem,16cqi,4rem)",
      "@container (width < 18rem)": "2rem",
    },
    aspectRatio: "1",
    borderRadius: radius.lg,
    boxShadow:
      "inset 0 0 0 1px color-mix(in srgb, var(--foreground) 12%, transparent)",
  },
  name: {
    alignSelf: { default: "end", "@container (width < 18rem)": "center" },
    overflowWrap: "anywhere",
  },
  values: {
    gridColumn: { default: "2", "@container (width < 18rem)": "1 / -1" },
    marginBlockStart: { default: 0, "@container (width < 18rem)": space.s1 },
    alignSelf: "start",
    display: "flex",
    flexWrap: "wrap",
    columnGap: space.s4,
    rowGap: space.s1,
  },
});

export interface ColorSampleProps {
  name: string;
  value: string;
  labels: { copyHex: string; copyRgb: string; copied: string };
}

export function ColorSample({ name, value, labels }: ColorSampleProps) {
  const hex = readColor(value)?.toUpperCase();
  if (!hex) throw new TypeError("ColorSample expects a hex color");
  const rgb = [1, 3, 5]
    .map((offset) => Number.parseInt(hex.slice(offset, offset + 2), 16))
    .join(", ");
  return (
    <div
      role="group"
      aria-label={name}
      data-slot="color-sample"
      {...stylex.props(styles.root)}
    >
      <span
        aria-hidden="true"
        style={{ backgroundColor: hex }}
        {...stylex.props(styles.swatch)}
      />
      <strong {...stylex.props(styles.name)}>{name}</strong>
      <div {...stylex.props(styles.values, type.uiSm)}>
        <InlineLiteral
          copy={{ label: labels.copyHex, copiedLabel: labels.copied }}
        >
          {hex}
        </InlineLiteral>
        <InlineLiteral
          copy={{ label: labels.copyRgb, copiedLabel: labels.copied }}
        >{`rgb(${rgb})`}</InlineLiteral>
      </div>
    </div>
  );
}
