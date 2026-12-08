import * as stylex from "@stylexjs/stylex";

const pulse = stylex.keyframes({ "50%": { opacity: 0.5 } });
const sweep = stylex.keyframes({
  to: {
    transform: "translateX(calc(var(--skeleton-shimmer-direction) * 200%))",
  },
});

const styles = stylex.create({
  base: {
    "@layer components": {
      pointerEvents: "none",
      position: "relative",
      overflow: "hidden",
      borderRadius: "calc(var(--radius) * 0.5)",
      backgroundColor:
        "color-mix(in oklab, var(--surface-tertiary) 70%, transparent)",
    },
  },
  pulse: {
    "@layer components": {
      animationName: pulse,
      animationDuration: "2s",
      animationTimingFunction: "cubic-bezier(0.4, 0, 0.6, 1)",
      animationIterationCount: "infinite",
    },
  },
  shimmer: {
    "@layer components": {
      "--skeleton-shimmer-direction": { default: 1, ":dir(rtl)": -1 },
      "::after": {
        content: '""',
        position: "absolute",
        inset: 0,
        translate: "calc(var(--skeleton-shimmer-direction) * -100%) 0",
        animationName: sweep,
        animationDuration: "2s",
        animationTimingFunction: "linear",
        animationIterationCount: "infinite",
        backgroundImage:
          "linear-gradient(90deg, transparent, var(--surface-tertiary), transparent)",
      },
    },
  },
  group: {
    "@layer components": {
      ':has([data-slot="skeleton"])::after': { content: "none" },
      ':has([data-slot="skeleton"]) [data-slot="skeleton"]::after': {
        content: "none",
      },
      ':has([data-slot="skeleton"])::before': {
        content: '""',
        position: "absolute",
        inset: 0,
        translate: "calc(var(--skeleton-shimmer-direction) * -100%) 0",
        animationName: sweep,
        animationDuration: "2s",
        animationTimingFunction: "linear",
        animationIterationCount: "infinite",
        backgroundImage:
          "linear-gradient(90deg, transparent, rgb(255 255 255 / 0.5), transparent)",
        zIndex: 10,
        pointerEvents: "none",
        mixBlendMode: "overlay",
      },
    },
  },
});

export interface SkeletonVariants {
  animationType?: "none" | "pulse" | "shimmer";
}

export function skeletonVariants({
  animationType = "shimmer",
}: SkeletonVariants = {}) {
  return stylex.props(
    styles.base,
    animationType === "pulse" && styles.pulse,
    animationType === "shimmer" && [styles.shimmer, styles.group],
  ).className;
}
