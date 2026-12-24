import * as stylex from "@stylexjs/stylex";
const sweep = stylex.keyframes({
  from: {
    transform: "translateX(calc(var(--progress-bar-sweep-direction) * -100%))",
  },
  to: {
    transform: "translateX(calc(var(--progress-bar-sweep-direction) * 350%))",
  },
});
const styles = stylex.create({
  root: {
    "@layer components": {
      display: "grid",
      width: "100%",
      gap: "0.25rem",
      gridTemplateAreas: '"label value" "track track"',
      gridTemplateColumns: "minmax(0, 1fr) auto",
      minWidth: 0,
      overflowWrap: "anywhere",
      fontSize: "0.875rem",
      lineHeight: "var(--control-line-height-sm)",
      fontWeight: 500,
    },
  },
  label: { "@layer components": { gridArea: "label", width: "fit-content" } },
  value: {
    "@layer components": {
      gridArea: "value",
      fontVariantNumeric: "tabular-nums",
    },
  },
  track: {
    "@layer components": {
      position: "relative",
      overflow: "hidden",
      borderRadius: "calc(var(--radius) * 0.5)",
      backgroundColor: "var(--default)",
      gridArea: "track",
      height: "0.5rem",
    },
  },
  trackSm: {
    "@layer components": {
      height: "0.25rem",
      borderRadius: "calc(var(--radius) * 0.25)",
    },
  },
  fill: {
    "@layer components": {
      position: "absolute",
      insetInlineStart: 0,
      top: 0,
      height: "100%",
      borderRadius: "inherit",
      backgroundColor: "var(--accent)",
      transition: "width 300ms var(--ease-out)",
      transitionProperty: {
        ':is([data-motion="off"], [data-motion="off"] *, [data-reduce-motion="true"], [data-reduce-motion="true"] *)':
          "none",
        "@media (prefers-reduced-motion: reduce)": "none",
      },
    },
  },
  indeterminate: {
    "@layer components": {
      width: "40%",
      "--progress-bar-sweep-direction": {
        default: 1,
        ":dir(rtl)": -1,
      },
      animationName: {
        default: sweep,
        ':is([data-motion="off"], [data-motion="off"] *, [data-reduce-motion="true"], [data-reduce-motion="true"] *)':
          "none",
        "@media (prefers-reduced-motion: reduce)": "none",
      },
      animationDuration: "1500ms",
      animationTimingFunction: "cubic-bezier(0.65, 0, 0.35, 1)",
      animationIterationCount: "infinite",
    },
  },
});
export interface ProgressBarVariants {
  size?: "md" | "sm";
}

export const progressBarClasses = {
  root: stylex.props(styles.root).className,
  label: stylex.props(styles.label).className,
  value: stylex.props(styles.value).className,
  track: (size: ProgressBarVariants["size"]) =>
    stylex.props(styles.track, size === "sm" && styles.trackSm).className,
  fill: (indeterminate: boolean) =>
    stylex.props(styles.fill, indeterminate && styles.indeterminate).className,
};
