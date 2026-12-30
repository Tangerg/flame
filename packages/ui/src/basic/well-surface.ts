import * as stylex from "@stylexjs/stylex";
import { font, leading, radius, space, surface } from "../tokens.stylex";
export const WELL_SURFACE = stylex.create({
  face: {
    borderRadius: radius.sm,
    backgroundColor: surface.surfaceTertiary,
    paddingInline: space.s3,
    paddingBlock: space.s2_5,
    fontFamily: font.mono,
    fontVariantLigatures: "none",
    lineHeight: leading.relaxed,
  },
});
