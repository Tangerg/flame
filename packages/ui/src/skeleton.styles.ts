import * as stylex from "@stylexjs/stylex";

const pulse = stylex.keyframes({ "50%": { opacity: 0.5 } });
const sweep = stylex.keyframes({
  to: {
    transform: "translateX(calc(var(--skeleton-shimmer-direction) * 200%))",
  },
});
const motionOff =
  ':is([data-motion="off"], [data-motion="off"] *, [data-reduce-motion="true"], [data-reduce-motion="true"] *)';
const groupedShimmer = ':has([data-slot="skeleton"])::before';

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
      animationName: {
        default: pulse,
        [motionOff]: "none",
        "@media (prefers-reduced-motion: reduce)": "none",
      },
      animationDuration: "2s",
      animationTimingFunction: "cubic-bezier(0.4, 0, 0.6, 1)",
      animationIterationCount: "infinite",
    },
  },
  shimmer: {
    "@layer components": {
      "--skeleton-shimmer-direction": { default: 1, ":dir(rtl)": -1 },
      "--skeleton-shimmer-animation": {
        default: sweep,
        [motionOff]: "none",
        "@media (prefers-reduced-motion: reduce)": "none",
      },
      "::after": {
        content: '""',
        position: "absolute",
        inset: 0,
        translate: "calc(var(--skeleton-shimmer-direction) * -100%) 0",
        animationDuration: "2s",
        animationTimingFunction: "linear",
        animationIterationCount: "infinite",
        backgroundImage:
          "linear-gradient(90deg, transparent, var(--surface-tertiary), transparent)",
      },
      ':has([data-slot="skeleton"])::after': { content: "none" },
      ':has([data-slot="skeleton"]) [data-slot="skeleton"]::after': {
        content: "none",
      },
      [groupedShimmer]: {
        content: '""',
        position: "absolute",
        inset: 0,
        translate: "calc(var(--skeleton-shimmer-direction) * -100%) 0",
        animationDuration: "2s",
        animationTimingFunction: "linear",
        animationIterationCount: "infinite",
        backgroundImage:
          "linear-gradient(90deg, transparent, rgb(255 255 255 / 0.5), transparent)",
        zIndex: 10,
        pointerEvents: "none",
        mixBlendMode: "overlay",
      },
      animationName: {
        "::after": "var(--skeleton-shimmer-animation)",
        [groupedShimmer]: "var(--skeleton-shimmer-animation)",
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
    animationType === "shimmer" && styles.shimmer,
  ).className;
}
