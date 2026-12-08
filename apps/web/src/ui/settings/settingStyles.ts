import * as stylex from "@stylexjs/stylex";
import {
  color,
  font,
  layout,
  leading,
  motion,
  radius,
  space,
  surface,
  weight,
} from "@flame/ui/tokens.stylex";

const toggle = ':where(*) [data-slot="toggle-button"]';
const selectedToggle = ':where(*) [data-slot="toggle-button"][data-selected]';

export const settingStyles = stylex.create({
  stack: { display: "flex", flexDirection: "column", gap: layout.fieldGap, minWidth: 0 },

  alignedRows: {
    "--setting-row-padding": layout.controlGap,
    "--setting-row-columns": "clamp(11rem, 42%, 14rem) minmax(0, 1fr)",
    "--setting-row-control-align": "start",
  },

  split: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "center",
    justifyContent: "space-between",
    gap: layout.contentGap,
    minWidth: 0,
  },
  lineWide: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "center",
    gap: layout.contentGap,
    minWidth: 0,
  },
  lineWrap: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "center",
    gap: layout.controlGap,
    minWidth: 0,
  },
  segmented: {
    "--settings-segment-height": "max(var(--control-height-md), var(--control-target-min))",
    "--settings-segment-radius": `min(${radius.bubble}, calc(var(--settings-segment-height) / 2))`,
    maxWidth: "100%",
    flexWrap: "wrap",
    justifyContent: "start",
    gap: space.s0_5,
    padding: space.s0_5,
    borderRadius: "var(--settings-segment-radius)",
    backgroundColor: surface.default,
    [toggle]: {
      "--toggle-bg": "transparent",
      "--toggle-hover": surface.defaultHover,
      "--toggle-ink": color.muted,
      height: "auto",
      minHeight: `calc(var(--settings-segment-height) - 2 * ${space.s0_5})`,
      paddingInline: space.s3,
      borderRadius: `max(0px, calc(var(--settings-segment-radius) - ${space.s0_5}))`,
    },
    [selectedToggle]: {
      "--toggle-bg": surface.segment,
      "--toggle-hover": surface.segment,
      "--toggle-ink": "var(--segment-foreground)",
      boxShadow: "var(--surface-shadow)",
      ":focus-visible": { boxShadow: "inset 0 0 0 2px var(--focus), var(--surface-shadow)" },
    },
  },
  range: {
    display: "grid",
    gridTemplateColumns: "minmax(0, calc(var(--spacing) * 36)) max-content",
    alignItems: "center",
    gap: layout.controlGap,
  },
  readout: {
    width: "3ch",
    textAlign: "end",
    fontFamily: font.mono,
    whiteSpace: "nowrap",
    color: color.muted,
  },
  label: { color: color.foreground, fontWeight: weight.medium },
  hint: { color: color.muted, lineHeight: leading.body },
  hintSpaced: { marginTop: space.s1, color: color.muted, lineHeight: leading.body },

  caption: { marginBottom: space.s1_5, color: color.muted, fontWeight: weight.medium },
  inline: { display: "inline-flex", alignItems: "center", gap: space.s1 },
  selfEnd: { alignSelf: "flex-end" },
  spin: { animation: motion.spin },
});
