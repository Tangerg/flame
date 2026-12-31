import * as stylex from "@stylexjs/stylex";
import { color, leading, motion, space } from "@flame/ui/tokens.stylex";

export const seamStep = stylex.create({
  tight: { marginTop: space.s1 },
  close: { marginTop: space.s3 },
  apart: { marginTop: space.s5 },
  wide: { marginTop: space.s6 },
});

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
  changes: { paddingBlockStart: space.s2 },
  // Where the reply would have started.
  unanswered: { marginTop: space.s4 },
  replaceable: {
    transitionProperty: "opacity",
    transitionDuration: motion.med,
    transitionTimingFunction: motion.easeState,
  },
  // It goes once the message above that is being changed is sent.
  replaced: { opacity: 0.4 },
  unselectable: { userSelect: "none" },
});
