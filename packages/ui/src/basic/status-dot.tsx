import * as stylex from "@stylexjs/stylex";
import { clsx } from "clsx";
import type { ReactNode } from "react";
import { useContentVisible } from "../content-visibility";
import { color, corner, space, type } from "../tokens.stylex";
import { vocab } from "../vocabulary";

const pulse = stylex.keyframes({
  "50%": { opacity: 0.6, scale: 0.9 },
});

const styles = stylex.create({
  dot: {
    display: "inline-block",
    width: space.s1_5,
    height: space.s1_5,
    flexShrink: 0,
  },
  idle: { backgroundColor: color.foregroundFaint },
  running: {
    backgroundColor: color.accentSoftForeground,
    animationName: pulse,
    animationDuration: "calc(1600ms * var(--motion-scale))",
    animationTimingFunction: "ease-in-out",
    animationIterationCount: "infinite",
  },
  warning: { backgroundColor: color.warningSoftForeground },
  success: { backgroundColor: color.successSoftForeground },
  danger: { backgroundColor: color.dangerSoftForeground },
  line: {
    display: "inline-flex",
    minWidth: 0,
    maxWidth: "100%",
    gap: space.s1_5,
    alignItems: "start",
  },
  firstLine: { marginBlockStart: `calc((1lh - ${space.s1_5}) / 2)` },
});

export type StatusDotState =
  "idle" | "running" | "warning" | "success" | "danger";
export type StatusDotProps = {
  state?: StatusDotState;
  className?: string;
} & (
  { label?: string; children?: never } | { children: ReactNode; label?: never }
);

export function StatusDot({
  state = "idle",
  label,
  className,
  children,
}: StatusDotProps) {
  const isSeen = useContentVisible();
  const inline = children != null;
  const dot = (
    <span
      data-slot="status-dot"
      data-state={state}
      role={label ? "img" : undefined}
      aria-label={label}
      title={label}
      aria-hidden={label ? undefined : true}
      className={clsx(
        stylex.props(
          styles.dot,
          corner.pill,
          styles[state],
          !isSeen && vocab.paused,
          inline && styles.firstLine,
        ).className,
        !inline && className,
      )}
    />
  );
  if (!inline) return dot;
  return (
    <span
      className={clsx(
        stylex.props(styles.line, vocab.muted, type.uiSm).className,
        className,
      )}
    >
      {dot}
      <span {...stylex.props(vocab.min, vocab.wrapText)}>{children}</span>
    </span>
  );
}
