import * as stylex from "@stylexjs/stylex";

/** What a `ScrollFrame` tells the element that scrolls, and what stands in it. */
export const frame = stylex.defineVars({
  // The height of the lower rail, while there is one.
  railRoom: "0px",
  // For the parts of a table that stay in view: the ground, but only while something passes
  // beneath them, so that a texture shows at rest. A line then sets them off.
  cover: "transparent",
  headerEdge: "transparent",
  columnEdge: "transparent",
});
