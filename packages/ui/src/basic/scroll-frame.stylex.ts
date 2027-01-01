import * as stylex from "@stylexjs/stylex";

/** What a `ScrollFrame` tells the parts of a table that stay in view. */
export const frame = stylex.defineVars({
  // The ground, but only while something passes beneath them, so that a texture shows at rest.
  // A line then sets them off.
  cover: "transparent",
  headerEdge: "transparent",
  columnEdge: "transparent",
});
