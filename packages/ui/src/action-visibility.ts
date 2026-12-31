import * as stylex from "@stylexjs/stylex";
import { approach } from "./approach.stylex";
import { motion } from "./tokens.stylex";

const ENGAGED =
  ":is(:focus-visible, :has(:focus-visible, [data-pending], [aria-haspopup][aria-expanded=true]))" as const;

const COMES = { default: 0, ":hover": 1, [ENGAGED]: 1 } as const;
const GOES = { default: 1, ":hover": 0, [ENGAGED]: 0 } as const;

const fade = {
  transitionProperty: "opacity",
  transitionDuration: motion.fast,
  transitionTimingFunction: motion.easeState,
} as const;

/** The `host` is what the reader approaches. Put the others around its parts, not on a button. */
export const actionVisibility = stylex.create({
  host: {
    [approach.shown]: COMES,
    [approach.events]: { default: "none", ":hover": "auto", [ENGAGED]: "auto" },
    [approach.rest]: GOES,
    [approach.restEvents]: {
      default: "auto",
      ":hover": "none",
      [ENGAGED]: "none",
    },
    [approach.pointer]: { default: 0, ":hover": 1 },
    [approach.pointerVisibility]: { default: "hidden", ":hover": "visible" },
  },
  shown: {
    ...fade,
    opacity: { default: approach.shown, "@media (hover: none)": 1 },
    pointerEvents: {
      default: approach.events,
      "@media (hover: none)": "auto",
    },
  },
  pointerAffordance: {
    opacity: { default: approach.pointer, "@media (hover: none)": 1 },
    visibility: {
      default: approach.pointerVisibility,
      "@media (hover: none)": "inherit",
    },
  },
  displaced: {
    ...fade,
    opacity: { default: approach.rest, "@media (hover: none)": 0 },
    pointerEvents: {
      default: approach.restEvents,
      "@media (hover: none)": "none",
    },
  },
});
