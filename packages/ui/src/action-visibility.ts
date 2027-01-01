import * as stylex from "@stylexjs/stylex";
import { approach } from "./approach.stylex";
import { motion } from "./tokens.stylex";

const THERE = ":hover, :focus-visible, :focus-within:has(:focus-visible)";
const MENU = "[aria-haspopup][aria-expanded=true]";
// Nobody is at the nearest host: a reader at one is at all that hold it.
const AWAY = `:is([data-approach=""]:not(${THERE}, :has([data-on-approach] [data-pending], ${MENU})) [data-on-approach=""], [data-approach=text]:not(${THERE}) [data-on-approach=text]:not(:has([data-pending], ${MENU})))`;

const fade = {
  transitionProperty: "opacity",
  transitionDuration: motion.fast,
  transitionTimingFunction: motion.easeState,
} as const;

/**
 * What the reader approaches carries `data-approach`. A part that comes in then, or gives way,
 * carries `data-on-approach` beside one of these; put them around a button, not on it.
 *
 * An open menu, or a pending command in one of the parts, keeps them in sight. Around a long text
 * both attributes say `text`, and each part keeps only itself: looking through all of the text for
 * one, each time a word comes in, costs more than drawing the word.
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
