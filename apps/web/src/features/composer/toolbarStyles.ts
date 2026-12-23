import * as stylex from "@stylexjs/stylex";
import { color, leading, space, weight } from "@flame/ui/tokens.stylex";
export const toolbarStyles = stylex.create({
  describedRow: {
    alignItems: "flex-start",
    gap: space.s2,
    paddingBlock: space.s2,
    paddingInlineStart: space.s2,
    paddingInlineEnd: space.s8,
  },
  check: {
    insetInlineStart: "auto",
    insetInlineEnd: space.s2,
    top: `calc(${space.s2} + 0.5lh)`,
    color: color.accentSoftForeground,
  },
  optionTitle: { display: "block", fontWeight: weight.medium, color: color.foreground },
  optionDetail: { display: "block", lineHeight: leading.snug, color: color.muted },
  // A described row is top-aligned because its second line must not drag the
  // glyphs down. Each glyph therefore carries the title's own line box and
  // centres inside it, so alignment follows the type scale instead of a nudge
  // that only holds at one font size. `Icon` sizes itself inline, so the box
  // has to be a separate element.
  optionGlyphBox: { display: "grid", height: "1lh", placeItems: "center" },
  optionGlyph: { color: color.muted },
  menuHeading: {
    paddingInline: space.s2,
    paddingTop: space.s1,
    paddingBottom: space.s0_5,
    fontWeight: weight.medium,
    color: color.foregroundFaint,
  },
});
