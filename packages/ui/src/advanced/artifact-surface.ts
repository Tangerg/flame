import * as stylex from "@stylexjs/stylex";
import { edge, radius, surface } from "../tokens.stylex";
export const ARTIFACT_SURFACE = stylex.create({
  face: {
    borderRadius: radius.lg,
    borderWidth: edge.control,
    borderStyle: "solid",
    borderColor: surface.border,
    backgroundColor: surface.card,
  },
  source: {
    borderWidth: 0,
    backgroundColor: `var(--source-face, ${surface.surfaceSecondary})`,
  },
});
