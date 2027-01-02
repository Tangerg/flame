import * as stylex from "@stylexjs/stylex";
import { vocab } from "@flame/ui";
import { room, surface } from "@flame/ui/tokens.stylex";
import { shell } from "./shell.stylex";

/** The line of a plane against its neighbour, in an arrangement that leaves no floor between. */
export const seam = stylex.create({
  top: {
    borderBlockStartWidth: shell.line,
    borderBlockStartStyle: "solid",
    borderBlockStartColor: surface.border,
  },
  start: {
    borderInlineStartWidth: shell.line,
    borderInlineStartStyle: "solid",
    borderInlineStartColor: surface.border,
  },
  end: {
    borderInlineEndWidth: shell.line,
    borderInlineEndStyle: "solid",
    borderInlineEndColor: surface.border,
  },
});

const styles = stylex.create({
  floor: { [room.ground]: surface.floor },
  head: { [room.ground]: shell.head },
  work: {
    [room.ground]: surface.canvas,
    [room.groundCorner]: shell.corner,
    marginBlockStart: shell.gap,
    borderRadius: shell.corner,
    overflow: "clip",
  },
});

/**
 * The planes of the window. The floor carries navigation, what is worked on lies above it, and
 * its headers stand on either. Whatever is on a plane leaves the painting to it.
 */
export const plane = {
  floor: [styles.floor, vocab.ground],
  head: [styles.head, vocab.ground],
  work: [styles.work, vocab.ground, seam.top],
} as const;
