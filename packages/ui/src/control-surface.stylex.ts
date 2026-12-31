import * as stylex from "@stylexjs/stylex";

/** The edge and the shadow of a raised surface, which answer to what goes on in it. */
export const raised = stylex.defineVars({
  edge: "color-mix(in oklab, var(--foreground) 12%, transparent)",
  shadow: "color-mix(in oklab, var(--shadow-cast) 20%, transparent)",
});
