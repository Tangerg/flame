import * as stylex from "@stylexjs/stylex";

/** What the surface around an editor tells it. */
export const draftPlace = stylex.defineVars({
  // From the edge of the surface to the text. The editor itself reaches up to that edge.
  inset: "0px",
  // How far its height may run ahead of the surface.
  travel: "0px",
  placeholder: 1,
});
