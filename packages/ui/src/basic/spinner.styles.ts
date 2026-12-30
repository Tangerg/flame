import * as stylex from "@stylexjs/stylex";
import { motion } from "../tokens.stylex";
const spin = stylex.keyframes({
  to: {
    transform: "rotate(360deg)",
  },
});
const appear = stylex.keyframes({ from: { opacity: 0 } });
const styles = stylex.create({
  base: {
    "@layer components": {
      pointerEvents: "none",
      display: "inline-flex",
      width: "1.5rem",
      height: "1.5rem",
      flexShrink: 0,
      animationName: {
        default: spin,
        ':is([data-motion="off"], [data-motion="off"] *, [data-reduce-motion="true"], [data-reduce-motion="true"] *)':
          "none",
        "@media (prefers-reduced-motion: reduce)": "none",
      },
      animationDuration: "750ms",
      animationTimingFunction: "linear",
      animationIterationCount: "infinite",
    },
  },
  accent: {
    "@layer components": {
      color: "var(--accent)",
    },
  },
  current: {
    "@layer components": {
      color: "inherit",
    },
  },
  danger: {
    "@layer components": {
      color: "var(--danger)",
    },
  },
  success: {
    "@layer components": {
      color: "var(--success)",
    },
  },
  warning: {
    "@layer components": {
      color: "var(--warning)",
    },
  },
  lg: {
    "@layer components": {
      width: "2rem",
      height: "2rem",
    },
  },
  sm: {
    "@layer components": {
      width: "1rem",
      height: "1rem",
    },
  },
  xl: {
    "@layer components": {
      width: "2.5rem",
      height: "2.5rem",
    },
  },
});
export const spinnerIcon = stylex.create({
  delayed: {
    "@layer components": {
      animationName: appear,
      animationDuration: motion.med,
      animationDelay: "250ms",
      animationFillMode: "backwards",
    },
  },
});
const colorStyles = {
  accent: styles.accent,
  current: styles.current,
  danger: styles.danger,
  success: styles.success,
  warning: styles.warning,
};
const sizeStyles = {
  lg: styles.lg,
  sm: styles.sm,
  xl: styles.xl,
  md: undefined,
};
export interface SpinnerVariants {
  color?: "accent" | "current" | "danger" | "success" | "warning";
  size?: "lg" | "md" | "sm" | "xl";
}
export function spinnerVariants({
  color = "accent",
  size = "md",
}: SpinnerVariants = {}) {
  return stylex.props(styles.base, colorStyles[color], sizeStyles[size])
    .className;
}
