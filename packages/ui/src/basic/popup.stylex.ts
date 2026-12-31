import * as stylex from "@stylexjs/stylex";

/** What a popup measures itself by. Its positioner sets all of it. */
export const popup = stylex.defineConsts({
  /** The room beside the trigger. No popup is larger. */
  width: "var(--available-width)",
  height: "var(--available-height)",
  triggerWidth: "var(--anchor-width)",
  /** The edge or corner it grows out of. */
  origin: "var(--transform-origin)",
});
