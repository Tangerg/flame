import * as stylex from "@stylexjs/stylex";

/** What the surface around an editor tells it. */
export const draftPlace = stylex.defineVars({
  // From the edge of the surface to the text. The editor itself reaches up to that edge.
  inset: "0px",
  // How far its height may run ahead of the surface.
  travel: "0px",
  placeholder: 1,
});

/**
 * Goes on what a draft is written in, so that its surface can show that someone
 * writes.
 */
export const draftEditor = stylex.defineMarker();

/** Goes on the attachments of a draft, as long as there are some. */
export const draftAttached = stylex.defineMarker();

/** Goes on the actions of a draft that say in words what one of them does. */
export const draftWords = stylex.defineMarker();
