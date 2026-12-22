import * as stylex from "@stylexjs/stylex";
import type { CSSProperties, ReactNode } from "react";
import { ScrollRegion } from "./scroll-region";
import { space, surface, weight } from "./tokens.stylex";

const pinWidth = "@container comparison (min-width: 22rem)";
const styles = stylex.create({
  viewport: {
    containerName: "comparison",
    containerType: "inline-size",
  },
  table: { width: "100%", borderCollapse: "separate", borderSpacing: 0 },
  cell: {
    paddingBlock: space.s2,
    paddingInline: space.s3,
    textAlign: "start",
    verticalAlign: "top",
    boxSizing: "border-box",
    minWidth: "8ch",
    maxWidth: "36ch",
    whiteSpace: "pre-wrap",
    overflowWrap: "anywhere",
  },
  number: {
    textAlign: "end",
    whiteSpace: "nowrap",
    fontVariantNumeric: "tabular-nums",
  },
  heading: { fontWeight: weight.semibold },
  header: {
    position: "sticky",
    insetBlockStart: 0,
    backgroundColor: surface.canvas,
    borderBlockEnd: `1px solid ${surface.separator}`,
    whiteSpace: "pre-wrap",
    zIndex: 2,
  },
  leading: {
    minWidth: { default: "min(11ch, 42cqi)", [pinWidth]: "min(11ch, 27cqi)" },
    maxWidth: { default: "36ch", [pinWidth]: "min(36ch, 27cqi)" },
    insetInlineStart: { default: "auto", [pinWidth]: 0 },
    borderInlineEnd: {
      default: null,
      [pinWidth]: `1px solid ${surface.separator}`,
    },
    paddingInline: { default: space.s3, [pinWidth]: space.s1_5 },
  },
  leadingHeader: { zIndex: { default: 2, [pinWidth]: 3 } },
  leadingRow: {
    position: { default: "static", [pinWidth]: "sticky" },
    backgroundColor: { default: "transparent", [pinWidth]: surface.canvas },
    zIndex: { default: "auto", [pinWidth]: 1 },
  },
});

export function ComparisonTable({
  label,
  style,
  children,
}: {
  label: string;
  style?: CSSProperties;
  children: ReactNode;
}) {
  return (
    <ScrollRegion label={label} style={style} styles={styles.viewport}>
      <table {...stylex.props(styles.table)}>
        <caption className="sr-only">{label}</caption>
        {children}
      </table>
    </ScrollRegion>
  );
}

export function ComparisonCell({
  scope,
  numeric,
  leading,
  sort,
  style,
  children,
}: {
  scope?: "col" | "row";
  numeric?: boolean;
  leading?: boolean;
  sort?: "ascending" | "descending";
  style?: CSSProperties;
  children: ReactNode;
}) {
  const Cell = scope ? "th" : "td";
  const column = scope === "col";
  const presentation = stylex.props(
    styles.cell,
    numeric && styles.number,
    !!scope && styles.heading,
    column && styles.header,
    leading && [
      styles.leading,
      column ? styles.leadingHeader : styles.leadingRow,
    ],
  );
  return (
    <Cell scope={scope} aria-sort={sort} {...presentation} style={style}>
      {children}
    </Cell>
  );
}
