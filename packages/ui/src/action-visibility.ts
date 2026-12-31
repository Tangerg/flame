import * as stylex from "@stylexjs/stylex";
import { approach } from "./approach.stylex";
import { motion } from "./tokens.stylex";

// Nobody is at the nearest host: a reader at one is at all that hold it.
const AWAY =
  ":is([data-approach]:not(:hover, :focus-visible, :has(:focus-visible, [data-pending], [aria-haspopup][aria-expanded=true])) [data-on-approach])";

const fade = {
  transitionProperty: "opacity",
  transitionDuration: motion.fast,
  transitionTimingFunction: motion.easeState,
} as const;

/**
 * What the reader approaches carries `data-approach`. A part that comes in then, or gives way,
 * carries `data-on-approach` beside one of these; put them around a button, not on it.
 */
export const actionVisibility = stylex.create({
  shown: {
    ...fade,
    opacity: { default: 1, [AWAY]: { default: 0, "@media (hover: none)": 1 } },
    pointerEvents: {
      default: "auto",
      [AWAY]: { default: "none", "@media (hover: none)": "auto" },
    },
  },
  // A pointer on it would be a pointer on its host, so it never meets one.
  displaced: {
    ...fade,
    opacity: { default: 0, [AWAY]: { default: 1, "@media (hover: none)": 0 } },
    pointerEvents: "none",
  },
  told: {
    [approach.shown]: {
      default: 1,
      [AWAY]: { default: 0, "@media (hover: none)": 1 },
    },
    [approach.events]: {
      default: "auto",
      [AWAY]: { default: "none", "@media (hover: none)": "auto" },
    },
  },
});
