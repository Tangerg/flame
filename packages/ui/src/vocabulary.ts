import * as stylex from "@stylexjs/stylex";
import {
  color,
  font,
  motion,
  room,
  space,
  surface,
  weight,
} from "./tokens.stylex";

const appear = stylex.keyframes({ from: { opacity: 0 } });

export const vocab = stylex.create({
  fill: { minWidth: 0, flex: 1 },
  grow: { flex: 1 },
  hold: { flexShrink: 0 },
  min: { minWidth: 0 },
  sourceHeight: { maxHeight: room.source },
  // The plane of its place once more, for a part that covers what passes beneath it.
  ground: { backgroundColor: room.ground, backgroundImage: surface.texture },
  // Keeps a picture or the sample of a color apart from a plane like itself.
  mediaEdge: {
    outline: "1px solid var(--color-media-edge)",
    outlineOffset: "-1px",
  },
  column: { display: "flex", flexDirection: "column" },
  // Has what the rest of its column leaves over, and scrolls.
  scroller: {
    flex: 1,
    minHeight: 0,
    overflowY: "auto",
    overscrollBehavior: "contain",
  },
  appear: {
    animationName: appear,
    animationDuration: motion.med,
    animationTimingFunction: motion.easeState,
  },
  // Tells about a wait, once it has lasted.
  appearLate: {
    animationName: appear,
    animationDuration: motion.med,
    animationTimingFunction: motion.easeState,
    animationDelay: motion.wait,
    animationFillMode: "backwards",
  },
  // For a motion without an end, while nobody sees it.
  paused: { animationPlayState: "paused" },
  line: { display: "flex", alignItems: "center", gap: space.s2 },
  lineTight: { display: "flex", alignItems: "center", gap: space.s1_5 },
  firstLine: {
    display: "flex",
    height: "1lh",
    flexShrink: 0,
    alignItems: "center",
    alignSelf: "start",
  },

  afterLine: { marginTop: space.s1_5 },

  truncate: {
    overflow: "hidden",
    textOverflow: "ellipsis",
    whiteSpace: "nowrap",
  },
  // Loses its start instead, but still reads from left to right. The marks for
  // that stand beside the text: WebKit draws the ellipsis over an element in it.
  truncateStart: {
    display: "block",
    direction: "rtl",
    overflow: "hidden",
    textAlign: "left",
    textOverflow: "ellipsis",
    whiteSpace: "nowrap",
    "::before": { content: '"\\2066"' },
    "::after": { content: '"\\2069\\200f"' },
  },
  wrapText: { whiteSpace: "pre-wrap", overflowWrap: "break-word" },
  sentence: { textWrap: "var(--sentence-wrap)" },
  figures: { fontVariantNumeric: "tabular-nums" },
  mono: {
    fontFamily: font.mono,
    fontVariantLigatures: "none",
    textAutospace: "no-autospace",
    "::placeholder": { fontFamily: font.sans },
  },
  strong: { fontWeight: weight.semibold },

  ink: { color: color.foreground },
  soft: { color: color.foregroundSoft },
  muted: { color: color.muted },
  faint: { color: color.foregroundFaint },
  accent: { color: color.accentSoftForeground },
  success: { color: color.successSoftForeground },
  warning: { color: color.warningSoftForeground },
  danger: { color: color.dangerSoftForeground },
});

export const gap = stylex.create({
  s0_5: { gap: space.s0_5 },
  s1: { gap: space.s1 },
  s1_5: { gap: space.s1_5 },
  s2: { gap: space.s2 },
  s2_5: { gap: space.s2_5 },
  s3: { gap: space.s3 },
  s4: { gap: space.s4 },
  s6: { gap: space.s6 },
});
