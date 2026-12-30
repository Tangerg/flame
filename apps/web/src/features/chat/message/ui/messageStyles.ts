import * as stylex from "@stylexjs/stylex";
import { color, layout, leading, motion, space } from "@flame/ui/tokens.stylex";

export const seamStep = stylex.create({
  tight: { marginTop: space.s1 },
  close: { marginTop: space.s3 },
  apart: { marginTop: space.s5 },
  wide: { marginTop: space.s6 },
});

const columnGap = space.s2;

export const messageStyles = stylex.create({
  cardClip: { overflow: "hidden" },
  cardHead: { paddingInline: space.s4, paddingTop: space.s4, paddingBottom: space.s3 },
  cardBody: {
    display: "flex",
    flexDirection: "column",
    gap: space.s2,
    paddingInline: space.s4,
    paddingBottom: space.s2,
  },
  identity: {
    display: "flex",
    minWidth: 0,
    alignItems: "center",
    gap: space.s2,
    lineHeight: leading.body,
    color: color.muted,
  },

  body: { minWidth: 0, textWrap: "pretty", lineHeight: leading.prose, color: color.foreground },
  // The gap opens along with what comes in.
  changes: {
    marginBlockStart: `calc(-1 * ${columnGap})`,
    paddingBlockStart: `calc(${columnGap} + ${space.s2})`,
  },
  column: {
    position: "relative",
    display: "flex",
    minWidth: 0,
    flexDirection: "column",
    gap: columnGap,
    "::before": {
      insetBlockStart: layout.readingFade,
      marginBlockEnd: `calc(-1 * (var(--control-height-sm) + ${columnGap}))`,
      marginInlineStart: `calc(-1 * ${space.s4})`,
    },
  },
  // The end of a reply stays where it is as its actions come in.
  roomForActions: { paddingBlockEnd: `calc(${columnGap} + var(--control-height-sm))` },
  // Where the reply would have started.
  unanswered: { marginTop: space.s4 },
  replaceable: {
    transitionProperty: "opacity",
    transitionDuration: motion.med,
    transitionTimingFunction: motion.easeState,
  },
  // It goes once the message above that is being changed is sent.
  replaced: { opacity: 0.4 },
  columnUser: {
    alignItems: "flex-end",
    containerType: "inline-size",
    "::before": {
      marginInlineEnd: `calc(-1 * ${space.s2_5})`,
      translate: `0 ${space.s2}`,
    },
  },
  unselectable: { userSelect: "none" },
});
