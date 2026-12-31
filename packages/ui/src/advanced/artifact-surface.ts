import * as stylex from "@stylexjs/stylex";
import { edge, radius, room, surface } from "../tokens.stylex";
export const ARTIFACT_SURFACE = stylex.create({
  face: {
    borderRadius: radius.lg,
    borderWidth: edge.control,
    borderStyle: "solid",
    borderColor: surface.border,
    [room.ground]: surface.card,
    backgroundColor: surface.card,
  },
  source: {
    borderWidth: 0,
    [room.ground]: room.sourceFill,
    backgroundColor: room.sourceFill,
  },
});
