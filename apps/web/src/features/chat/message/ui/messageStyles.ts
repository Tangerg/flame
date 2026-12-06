import * as stylex from "@stylexjs/stylex";
import { color, leading, motion, space, weight } from "@flame/ui/tokens.stylex";
export const seamStep = stylex.create({
  none: {},
  tight: { marginTop: space.s1 },
  close: { marginTop: space.s3_5 },
  apart: { marginTop: space.s5 },
  wide: { marginTop: space.s6 },
});

const roomForPromptActions = "@container message (min-width: 38rem)";

export const messageStyles = stylex.create({
  cardClip: { overflow: "hidden" },
  cardHead: { paddingInline: space.s4, paddingTop: space.s4, paddingBottom: space.s3 },
  cardHeadTight: {
    display: "flex",
    alignItems: "flex-start",
    justifyContent: "space-between",
    gap: space.s3,
    paddingInline: space.s4,
    paddingTop: space.s4,
    paddingBottom: space.s2,
  },
  cardBody: {
    display: "flex",
    flexDirection: "column",
    gap: space.s2,
    paddingInline: space.s4,
    paddingBottom: space.s2,
  },
  cardActions: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "center",
    justifyContent: "flex-end",
    gap: space.s2,
    paddingInline: space.s4,
    paddingTop: space.s2,
    paddingBottom: space.s4,
  },
  cardPrompt: {
    marginTop: space.s2,
    textWrap: "pretty",
    overflowWrap: "anywhere",
    fontWeight: weight.medium,
    lineHeight: leading.body,
    color: color.fg,
  },
  cardPromptFlush: {
    minWidth: 0,
    textWrap: "pretty",
    overflowWrap: "anywhere",
    fontWeight: weight.medium,
    lineHeight: leading.body,
    color: color.fg,
  },
  quote: { lineHeight: leading.prose, color: color.fgFaint },
  identity: {
    display: "flex",
    minWidth: 0,
    alignItems: "center",
    gap: space.s2,
    lineHeight: leading.body,
    color: color.fgMuted,
  },

  body: { minWidth: 0, textWrap: "pretty", lineHeight: leading.prose, color: color.fg },
  bubble: {
    gridArea: "message",
    maxInlineSize: "min(100cqi, max(70cqi, 32rem))",
    backgroundColor: "var(--app-user-message-surface)",
    paddingInline: space.s4,
    paddingBlock: space.s2_5,
  },
  column: {
    position: "relative",
    display: "flex",
    minWidth: 0,
    flexDirection: "column",
    gap: space.s2,
  },
  columnUser: {
    alignItems: "flex-end",
    containerType: "inline-size",
    containerName: "message",
  },
  prompt: {
    display: { default: "flex", [roomForPromptActions]: "grid" },
    flexDirection: "column",
    gridTemplateAreas: '"actions message"',
    gridTemplateColumns: "minmax(min-content, auto) minmax(0, max-content)",
    alignItems: "end",
    justifyItems: "end",
    maxInlineSize: "100%",
    gap: space.s2,
  },
  actions: {
    display: "flex",
    flexShrink: 0,
    transitionProperty: "opacity, visibility",
    transitionDuration: motion.fast,
    transitionTimingFunction: motion.easeState,
  },
  actionsPinned: { opacity: 1 },
  actionsOutdentStart: {
    marginInlineStart: "calc((var(--control-height-sm) - var(--icon-sm)) / -2)",
  },
  actionsPrompt: {
    gridArea: "actions",
    flexWrap: "wrap",
    justifyContent: "flex-end",
    maxInlineSize: "100%",
    marginBlockEnd: { default: 0, [roomForPromptActions]: space.s2_5 },
    marginInlineEnd: {
      default: "calc((var(--control-height-sm) - var(--icon-sm)) / -2)",
      [roomForPromptActions]: 0,
    },
  },
  unselectable: { userSelect: "none" },
});
