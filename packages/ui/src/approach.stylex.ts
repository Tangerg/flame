import * as stylex from "@stylexjs/stylex";

/** What a host tells its parts while a pointer or the focus is on it. Without a host they stay in sight. */
export const approach = stylex.defineVars({
  shown: 1,
  events: "auto",
  rest: 1,
  restEvents: "auto",
  pointer: 1,
  pointerVisibility: "visible",
});
