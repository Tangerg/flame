import * as stylex from "@stylexjs/stylex";
import {
  color,
  layout,
  motion,
  radius,
  room,
  space,
  surface,
} from "../tokens.stylex";

/** A row that opens. With an end of its own, the button covers the row and the end lies above. */
export const recordRow = stylex.create({
  row: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "center",
    columnGap: layout.contentGap,
    rowGap: space.s2,
    position: "relative",
    minWidth: 0,
    paddingInline: room.rowInset,
    paddingBlock: layout.rowPadding,
    borderRadius: radius.row,
    color: color.foreground,
    backgroundColor: "transparent",
    transitionProperty: "background-color",
    transitionDuration: motion.color,
    transitionTimingFunction: motion.easeState,
  },
  opens: {
    backgroundColor: {
      default: "transparent",
      ":hover": { default: null, "@media (hover: hover)": surface.hover },
    },
  },
  current: { backgroundColor: surface.navCurrent },
  subject: { flex: "1 1 12rem", minWidth: 0 },
  // What belongs to a row with an icon starts in line with its title.
  underTitle: {
    paddingInlineStart: `calc(${room.rowInset} + var(--icon-md) + ${layout.contentGap})`,
  },
  cover: { borderRadius: radius.row },
});
