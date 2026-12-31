import * as stylex from "@stylexjs/stylex";

/** What the arrangement of the window decides. `globals.css` has the values of each one. */
export const shell = stylex.defineConsts({
  // The floor that shows between two planes, the corners of a plane, and the line where two meet.
  gap: "var(--shell-gap)",
  corner: "var(--shell-corner)",
  line: "var(--shell-line)",
  // What the headers of the work stand on.
  head: "var(--shell-head)",
  floor: "var(--background)",
});

const narrowGutter = "16px";
const button = "max(var(--control-target-min), var(--control-height-sm))";
const barHeight = `max(46px, ${button} + 2 * var(--spacing))`;
const sidebarButton = `max(${narrowGutter}, var(--window-controls-gutter))`;

/** The bar along the top of the window: its own buttons, and the header of what it shows. */
export const windowBar = stylex.defineConsts({
  height: barHeight,
  // The buttons of the window are in line with those of the system, whose place the host tells.
  centre: `var(--window-controls-centre, calc(${barHeight} / 2))`,
  sidebarButton,
  // Where a header may start after that button, and what the two at the other end take of it.
  afterSidebarButton: `calc(${sidebarButton} + ${button} + var(--spacing) * 2.5)`,
  dockButtons: `calc(2 * ${button} + var(--spacing) * 3.5)`,
});

/** The margins of a conversation, before and after its pane is wide enough to be generous. */
export const readingGutter = stylex.defineVars({ narrow: narrowGutter, wide: "24px" });
