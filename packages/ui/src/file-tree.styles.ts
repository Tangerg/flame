import * as stylex from "@stylexjs/stylex";
import type { CSSProperties } from "react";
import {
  color,
  fontSize,
  layout,
  radius,
  space,
  surface,
  weight,
} from "./tokens.stylex";

export const fileTreeStyles = stylex.create({
  pane: {
    display: "flex",
    flex: "1 1 0",
    minWidth: 0,
    minHeight: 0,
    flexDirection: "column",
  },
  tree: {
    flex: "1 1 0",
    minHeight: 0,
    overflow: "auto",
    paddingBlock: layout.controlGap,
  },
  row: { marginInline: layout.controlGap, borderRadius: radius.row },
  chosen: { backgroundColor: surface.navCurrent },
  hover: { backgroundColor: surface.navHover },
  hoverChosen: { backgroundColor: surface.navCurrentHover },
  content: {
    display: "grid",
    gridTemplateColumns: "var(--icon-sm) minmax(0, 1fr) auto",
    alignContent: "center",
    alignItems: "center",
    gap: space.s1_5,
    minHeight: "max(1.75rem, var(--control-target-min, 0px))",
    fontSize: fontSize.uiSm,
    color: color.foreground,
    paddingInlineStart: `min(35%, calc(${layout.compactGutter} - ${layout.controlGap} + var(--tree-depth) * ${space.s3}))`,
    paddingInlineEnd: `calc(${layout.compactGutter} - ${layout.controlGap})`,
  },
  expand: { display: "flex", justifyContent: "center" },
  mark: { display: "grid", placeItems: "center", width: "var(--icon-sm)" },
  name: { display: "flex", minWidth: 0 },
  extension: { flexShrink: 0, maxInlineSize: "40%" },
  feedback: {
    "--ghost-hang": 1,
    gridColumn: "2 / -1",
    paddingBlock: space.s1,
    overflowWrap: "anywhere",
  },
  more: {
    color: color.muted,
    fontSize: "inherit",
    fontWeight: weight.regular,
  },
  loading: { width: "40%", height: 8 },
  statuses: {
    "--ghost-hang": 1,
    flexShrink: 0,
    maxHeight: "40dvh",
    overflow: "auto",
    paddingInline: layout.compactGutter,
  },
  empty: { paddingInline: layout.controlGap },
});

export function treeDepth(level: number) {
  return { "--tree-depth": Math.max(0, level - 1) } as CSSProperties;
}
