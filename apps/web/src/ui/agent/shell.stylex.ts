import * as stylex from "@stylexjs/stylex";
import { layer, layout, space } from "@flame/ui/tokens.stylex";

/** What the arrangement of the window decides. `globals.css` has the values of each one. */
export const shell = stylex.defineConsts({
  // The floor that shows between two planes, the corners of a plane, and the line where two meet.
  gap: "var(--shell-gap)",
  corner: "var(--shell-corner)",
  line: "var(--shell-line)",
  // What the headers of the work stand on.
  head: "var(--shell-head)",
});

/** A window so low that what is in it stands closer. */
export const lowWindow = stylex.defineConsts({ media: "@media (max-height: 27rem)" });

const NARROW_GUTTER = "16px";
const WIDE_GUTTER = "24px";
const button = layout.controlHeightSm;
const barHeight = `max(46px, ${button} + ${space.s2})`;
const sidebarButton = `max(${NARROW_GUTTER}, ${layout.windowControlsGutter})`;

/** The bar along the top of the window: its own buttons, and the header of what it shows. */
export const windowBar = stylex.defineVars({
  // Variables, as a constant of StyleX cannot refer to the tokens of another file.
  height: barHeight,
  // The buttons of the window are in line with those of the system, whose place the host tells.
  centre: `var(--window-controls-centre, calc(${barHeight} / 2))`,
  // Over what the window shows, and under a drawer.
  layer: `calc(${layer.drawer} - 1)`,
  sidebarButton,
  // Where a header may start after that button, and what the two at the other end take of it.
  afterSidebarButton: `calc(${sidebarButton} + ${button} + ${space.s2_5})`,
  dockButtons: `calc(2 * ${button} + ${space.s3_5})`,
});

/** What a conversation keeps free between its end and the composer. */
export const conversationEnd = stylex.defineVars({
  // In it floats the button back to the end, this far above the composer.
  jumpGap: space.s2,
  room: `calc(${space.s2} + ${layout.controlGap})`,
});

/** The margins of a conversation. They get generous once its pane is 640 pixels wide. */
export const readingGutter = stylex.defineVars({
  inline: `clamp(${NARROW_GUTTER}, 100% - (640px - ${WIDE_GUTTER}), ${WIDE_GUTTER})`,
});
