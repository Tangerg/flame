import * as stylex from "@stylexjs/stylex";
import { color, font, space, weight } from "./tokens.stylex";

export const vocab = stylex.create({
  fill: { minWidth: 0, flex: 1 },
  grow: { flex: 1 },
  hold: { flexShrink: 0 },
  min: { minWidth: 0 },
  column: { display: "flex", flexDirection: "column" },
  line: { display: "flex", alignItems: "center", gap: space.s2 },
  lineTight: { display: "flex", alignItems: "center", gap: space.s1_5 },
  firstLine: {
    display: "flex",
    height: "1lh",
    flexShrink: 0,
    alignItems: "center",
  },

  afterLine: { marginTop: space.s1_5 },

  truncate: {
    overflow: "hidden",
    textOverflow: "ellipsis",
    whiteSpace: "nowrap",
  },
  wrapText: { whiteSpace: "pre-wrap", overflowWrap: "break-word" },
  pretty: { textWrap: "pretty" },
  figures: { fontVariantNumeric: "tabular-nums" },
  mono: {
    fontFamily: font.mono,
    fontVariantLigatures: "none",
    textAutospace: "no-autospace",
    "::placeholder": { fontFamily: font.sans },
  },
  // A text area grows with its content up to a reading height, then scrolls.
  autosize: {
    resize: "vertical",
    maxHeight: "min(24lh, 60dvh)",
    overflowY: "auto",
    fieldSizing: {
      default: null,
      "@supports (field-sizing: content)": "content",
    },
  },
  strong: { fontWeight: weight.semibold },
  // Read out by assistive technology; what is on screen already shows it.
  spoken: {
    position: "absolute",
    width: "1px",
    height: "1px",
    margin: "-1px",
    padding: 0,
    borderWidth: 0,
    overflow: "hidden",
    clipPath: "inset(50%)",
    whiteSpace: "nowrap",
  },

  ink: { color: color.foreground },
  soft: { color: color.foregroundSoft },
  muted: { color: color.muted },
  faint: { color: color.foregroundFaint },
  accent: { color: color.accentSoftForeground },
  success: { color: color.successSoftForeground },
  warning: { color: color.warningSoftForeground },
  danger: { color: color.dangerSoftForeground },
});

export const gap = stylex.create({
  s0_5: { gap: space.s0_5 },
  s1: { gap: space.s1 },
  s1_5: { gap: space.s1_5 },
  s2: { gap: space.s2 },
  s2_5: { gap: space.s2_5 },
  s3: { gap: space.s3 },
  s4: { gap: space.s4 },
  s6: { gap: space.s6 },
});
