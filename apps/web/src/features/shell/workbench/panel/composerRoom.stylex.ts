import * as stylex from "@stylexjs/stylex";

/** How high the parts of the composer may get. `FloatingComposer` shares out the room for them. */
export const composerRoom = stylex.defineVars({
  // A long draft scrolls before the rest of the column gives way, down to a short draft's height.
  draftLeast: "0px",
  draftMost: "none",
  // A request leaves the resting draft and Stop visible when both can fit.
  request: "none",
});
