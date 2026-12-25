import * as stylex from "@stylexjs/stylex";
import { color, leading, motion, space, weight } from "@flame/ui/tokens.stylex";
export const seamStep = stylex.create({
  none: {},
  tight: { marginTop: space.s1 },
  close: { marginTop: space.s3_5 },
  apart: { marginTop: space.s5 },
  wide: { marginTop: space.s6 },
});

const roomForPromptActions = "@container message (min-width: 18rem)";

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
    color: color.foreground,
  },
  cardPromptFlush: {
    minWidth: 0,
    textWrap: "pretty",
    overflowWrap: "anywhere",
    fontWeight: weight.medium,
    lineHeight: leading.body,
    color: color.foreground,
  },
  quote: { lineHeight: leading.prose, color: color.foregroundFaint },
  identity: {
    display: "flex",
    minWidth: 0,
    alignItems: "center",
    gap: space.s2,
    lineHeight: leading.body,
    color: color.muted,
  },

  body: { minWidth: 0, textWrap: "pretty", lineHeight: leading.prose, color: color.foreground },
  promptContent: {
    gridArea: "message",
    display: "flex",
    flexDirection: "column",
    alignItems: "flex-end",
    gap: space.s2,
    minWidth: 0,
  },
  // The buttons beside it come out from under it when it gets narrower.
  bubble: {
    position: "relative",
    zIndex: 1,
    maxInlineSize: "min(100cqi, max(75cqi, 24rem))",
    backgroundColor: "var(--app-user-message-surface)",
    paddingInline: space.s4,
    paddingBlock: space.s2_5,
  },
  bubbleOpen: { width: "100%", maxInlineSize: "none" },
  changes: { position: "relative", minWidth: 0, marginBlockStart: space.s2 },
  column: {
    position: "relative",
    display: "flex",
    minWidth: 0,
    flexDirection: "column",
    gap: space.s2,
  },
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
    containerName: "message",
  },
  prompt: {
    display: { default: "flex", [roomForPromptActions]: "grid" },
    flexDirection: "column",
    gridTemplateAreas: '"actions message"',
    gridTemplateColumns: "fit-content(28cqi) minmax(0, max-content)",
    alignItems: "end",
    justifyItems: "end",
    maxInlineSize: "100%",
    gap: space.s2,
    isolation: "isolate",
  },
  promptOpen: { display: "flex", alignItems: "stretch", width: "100%" },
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
    marginBlockEnd: { default: 0, [roomForPromptActions]: space.s1 },
    marginInlineEnd: {
      default: "calc((var(--control-height-sm) - var(--icon-sm)) / -2)",
      [roomForPromptActions]: 0,
    },
  },
  unselectable: { userSelect: "none" },
});
