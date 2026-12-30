import * as stylex from "@stylexjs/stylex";
import { color, motion, space } from "@flame/ui/tokens.stylex";

const arrive = stylex.keyframes({ from: { opacity: 0, transform: "translateY(6px)" } });

export const pageStyles = stylex.create({
  page: {
    maxWidth: 1064,
    marginInline: "auto",
    animationName: arrive,
    animationDuration: motion.med,
    animationTimingFunction: motion.easeOut,
  },
  header: { display: "flex", alignItems: "center", gap: space.s2, minHeight: 36 },
  title: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "baseline",
    columnGap: space.s3,
    flex: 1,
    minWidth: 0,
    fontSize: 28,
    fontWeight: 600,
    lineHeight: 1.3,
    letterSpacing: "-0.02em",
  },
  identifier: { color: color.muted, fontWeight: 400 },
  summary: {
    maxWidth: "60ch",
    marginBlockStart: space.s2,
    color: color.muted,
    fontSize: 15,
    lineHeight: 1.6,
    textWrap: "pretty",
  },
  heading: { fontSize: 18, fontWeight: 600, lineHeight: 1.45, letterSpacing: "-0.01em" },
});
