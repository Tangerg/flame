import * as stylex from "@stylexjs/stylex";

// Pointer focus must not hold a row's actions open after the pointer leaves, and an open menu
// must keep its trigger in view.
const ENGAGED =
  ":is(:focus-visible, :has(:focus-visible, [aria-haspopup][aria-expanded=true]))" as const;

export const reveal = stylex.create({
  host: {
    "--reveal": { default: "0", ":hover": "1", [ENGAGED]: "1" },
    "--reveal-events": { default: "none", ":hover": "auto", [ENGAGED]: "auto" },
    "--rest": { default: "1", ":hover": "0", [ENGAGED]: "0" },
    "--rest-events": { default: "auto", ":hover": "none", [ENGAGED]: "none" },
    "--reveal-pointer": { default: "0", ":hover": "1" },
    "--reveal-visibility": { default: "hidden", ":hover": "visible" },
  },
  shown: {
    opacity: { default: "var(--reveal, 1)", "@media (hover: none)": 1 },
    pointerEvents: { default: "var(--reveal-events, auto)", "@media (hover: none)": "auto" },
  },
  pointerAffordance: {
    opacity: { default: "var(--reveal-pointer, 1)", "@media (hover: none)": 1 },
    visibility: { default: "var(--reveal-visibility, visible)", "@media (hover: none)": "inherit" },
  },
  displaced: {
    opacity: { default: "var(--rest, 1)", "@media (hover: none)": 0 },
    pointerEvents: { default: "var(--rest-events, auto)", "@media (hover: none)": "none" },
  },
});
