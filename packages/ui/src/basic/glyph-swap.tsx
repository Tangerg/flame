import * as stylex from "@stylexjs/stylex";
import type { ReactNode } from "react";
import { motion } from "../tokens.stylex";

const BUTTON =
  ':is(button, [role="button"]):not(:disabled, [aria-disabled="true"])';
const FOCUSED = `:is(${BUTTON}:focus-visible [data-glyph-swap])`;
const HOVERED = `:is(${BUTTON}:hover [data-glyph-swap])`;

const styles = stylex.create({
  root: { display: "inline-grid" },
  glyph: {
    gridArea: "1 / 1",
    transitionProperty: "opacity",
    transitionDuration: motion.color,
    transitionTimingFunction: motion.easeState,
  },
  rest: {
    opacity: {
      default: 1,
      [FOCUSED]: 0,
      [HOVERED]: { default: null, "@media (hover: hover)": 0 },
    },
  },
  hover: {
    opacity: {
      default: 0,
      [FOCUSED]: 1,
      [HOVERED]: { default: null, "@media (hover: hover)": 1 },
    },
  },
});

/** Shows what the button around it does in place of what it stands for, once a reader is at it. */
export function GlyphSwap({
  rest,
  hover,
}: {
  rest: ReactNode;
  hover: ReactNode;
}) {
  return (
    <span {...stylex.props(styles.root)}>
      <span data-glyph-swap="" {...stylex.props(styles.glyph, styles.rest)}>
        {rest}
      </span>
      <span data-glyph-swap="" {...stylex.props(styles.glyph, styles.hover)}>
        {hover}
      </span>
    </span>
  );
}
