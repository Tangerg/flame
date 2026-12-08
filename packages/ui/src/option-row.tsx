import * as stylex from "@stylexjs/stylex";
import { MENU_SURFACE } from "./control-surface";
import { color, space, surface, type } from "./tokens.stylex";

export type RowLayout =
  "grid" | "flex" | "glyph" | "pick" | "pickWide" | "pickPlain";

type RowSize = "sm" | "md" | "lg";

export const floatingRowStyles = stylex.create({
  base: { width: "100%", alignItems: "center" },
  grid: { display: "grid" },
  flex: { display: "flex" },
  glyph: { display: "grid", gridTemplateColumns: "auto minmax(0, 1fr)" },
  pick: {
    display: "grid",
    gridTemplateColumns:
      "var(--menu-glyph, calc(var(--spacing) * 4)) minmax(0, 1fr) calc(var(--spacing) * 3.5)",
  },
  pickPlain: {
    display: "grid",
    gridTemplateColumns: "minmax(0, 1fr) calc(var(--spacing) * 3.5)",
  },
  pickWide: { "--menu-glyph": "calc(var(--spacing) * 6)" },
  sm: { paddingBlock: "1px" },
  md: {
    "--menu-item-height": "calc(var(--spacing) * 8)",
    paddingBlock: space.s1,
  },
  lg: {
    "--menu-item-height": "calc(var(--spacing) * 9)",
    paddingBlock: space.s1_5,
  },
  destructive: {
    color: {
      default: color.dangerSoftForeground,
      ":is([data-highlighted]):not(:disabled, [aria-disabled=true], [data-disabled])":
        color.dangerSoftForeground,
    },
    backgroundColor: {
      default: null,
      ":is([data-highlighted]):not(:disabled, [aria-disabled=true], [data-disabled])":
        surface.dangerSoft,
    },
  },
});

export const floatingRow = (
  layout: RowLayout = "grid",
  size: RowSize = "md",
) => [
  MENU_SURFACE.item,
  floatingRowStyles.base,
  type.uiMd,
  layout === "pickWide" ? floatingRowStyles.pick : floatingRowStyles[layout],
  layout === "pickWide" && floatingRowStyles.pickWide,
  floatingRowStyles[size],
];
