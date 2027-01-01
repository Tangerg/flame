import * as stylex from "@stylexjs/stylex";
import { space, surface } from "./tokens.stylex";

const bar = {
  content: '""',
  zIndex: 2,
  blockSize: "var(--control-height-sm)",
  borderInlineStartWidth: 2,
  borderInlineStartStyle: "solid",
  borderInlineStartColor: {
    default: surface.controlEdge,
    "@media (forced-colors: active)": "Highlight",
  },
  borderRadius: "var(--shape-pill)",
  pointerEvents: "none",
} as const;

const along = { ...bar, position: "sticky", inlineSize: 2 } as const;

/**
 * A ring around a whole pane would outshout what is in it. A `pane` goes without one, and a
 * short bar at its start says that it has the keyboard.
 */
export const focusBar = stylex.create({
  pane: { outline: { default: null, ":focus-visible": "none" } },
  // Around a pane, or with `data-focus-bar` on what stands in one. It has to be positioned.
  surface: {
    ":is(:has(> :focus-visible), :focus-visible > [data-focus-bar])": {
      "::after": {
        ...bar,
        position: "absolute",
        insetBlockStart: space.s4,
        insetInlineStart: "var(--focus-inset-edge)",
      },
    },
  },
});

/**
 * On what can be taller than the view. The bar stays in sight. Its owner places the `::before`
 * in the margin and takes its height back out of the flow.
 */
export const focusBarAlong = stylex.create({
  self: { ":focus-visible": { "::before": along } },
  passages: {
    ':focus-within:has([data-reading-focus="passage"]:focus-visible)': {
      "::before": along,
    },
  },
});
