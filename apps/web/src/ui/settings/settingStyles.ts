import * as stylex from "@stylexjs/stylex";
import { color, font, layout, leading, motion, space, weight } from "@flame/ui/tokens.stylex";
export const settingStyles = stylex.create({
  stack: { display: "flex", flexDirection: "column", gap: layout.fieldGap, minWidth: 0 },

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
