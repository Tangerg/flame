import * as stylex from "@stylexjs/stylex";
import { type DotTone } from "@/lib/tone";
import { clsx } from "clsx";
import { color, corner, edge, motion, space } from "@flame/ui/tokens.stylex";
const styles = stylex.create({
  base: {
    display: "inline-block",
    height: space.s1_5,
    width: space.s1_5,
    flexShrink: 0,
  },
  idle: { backgroundColor: color.foregroundFaint },
  running: {
    backgroundColor: color.accentSoftForeground,
    boxShadow: "var(--shadow-live-glow)",
    animation: motion.pulseDot,
  },
  waiting: { backgroundColor: color.warningSoftForeground },
  ok: { backgroundColor: color.successSoftForeground },
  err: { backgroundColor: color.dangerSoftForeground },
  ring: {
    borderWidth: edge.control,
    borderStyle: "solid",
    borderColor: color.accentSoftForeground,
    animation: motion.pulseDot,
  },
});

export function StatusDot({
  tone = "idle",
  ring = false,
  label,
  className,
}: {
  tone?: DotTone;
  ring?: boolean;
  label?: string;
  className?: string;
}) {
  const styled = stylex.props(styles.base, corner.pill, ring ? styles.ring : styles[tone]);
  const a11y = label
    ? { role: "img" as const, "aria-label": label, title: label }
    : { "aria-hidden": "true" as const };
  return <span {...a11y} {...styled} className={clsx(styled.className, className)} />;
}
