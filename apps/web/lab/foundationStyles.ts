import * as stylex from "@stylexjs/stylex";
import { color, space, surface } from "@flame/ui/tokens.stylex";

export const foundationStyles = stylex.create({
  stack: { display: "flex", flexDirection: "column", gap: space.s4, minWidth: 0 },
  row: { display: "flex", alignItems: "center", flexWrap: "wrap", gap: space.s3, minWidth: 0 },
  comparison: { alignItems: "flex-start" },
  pair: {
    display: "flex",
    flexDirection: "column",
    alignItems: "flex-start",
    gap: space.s2,
    minWidth: 0,
  },
  label: { color: color.muted },
  value: { color: color.muted, fontVariantNumeric: "tabular-nums" },
  popup: { padding: space.s5, maxWidth: "24rem" },
  panel: { height: "min(23rem, 84dvh)", maxHeight: "100%" },
  scroll: { maxHeight: "24rem", overflowY: "auto", minWidth: 0 },
  listInset: { paddingBlockEnd: space.s2, paddingInline: space.s3 },
  image: { display: "flex", minHeight: "22rem", height: "22rem" },
  route: {
    display: "block",
    maxWidth: "100%",
    height: "auto",
    maxHeight: "18rem",
    marginInline: "auto",
  },
  list: {
    display: "flex",
    flexDirection: "column",
    gap: space.s2,
    margin: 0,
    paddingInlineStart: space.s5,
  },
  request: { maxHeight: "min(22rem, 82dvh)" },
  area: { maxHeight: "12rem" },
  fieldChoice: { minHeight: "var(--control-height-md)" },
});
