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
  base: {
    "@layer components": {
      display: "grid",
      width: {
        default: "100%",
        ':where(*) [data-slot="label"]': "fit-content",
      },
      gap: "0.25rem",
      gridTemplateAreas: '"label output" "track track"',
      gridTemplateColumns: "minmax(0, 1fr) auto",
      minWidth: 0,
      overflowWrap: "anywhere",
      "--progress-bar-fill": "var(--accent)",
      fontSize: {
        ':where(*) [data-slot="label"]': ".875rem",
      },
      lineHeight: {
        ':where(*) [data-slot="label"]': "1.25rem",
      },
      fontWeight: {
        ':where(*) [data-slot="label"]': 500,
      },
      gridArea: {
        ':where(*) [data-slot="label"]': "label",
      },
      opacity: {
        ":disabled": "var(--disabled-opacity)",
        ':disabled [data-slot="label"]': 1,
      },
      cursor: {
        ":disabled": "var(--cursor-disabled)",
      },
      pointerEvents: {
        ":disabled": "none",
      },
    },
  },
  fill: {
    "@layer components": {
      position: "absolute",
      insetInlineStart: "0rem",
      top: 0,
      height: "100%",
      borderRadius: "calc(var(--radius) * 0.5)",
      backgroundColor: "var(--progress-bar-fill)",
      transition: "width 300ms var(--ease-out)",
      transitionProperty: {
        ':is([data-motion="off"], [data-motion="off"] *, [data-reduce-motion="true"], [data-reduce-motion="true"] *)':
          "none",
        "@media (prefers-reduced-motion: reduce)": "none",
      },
    },
  },
  output: {
    "@layer components": {
      fontSize: ".875rem",
      lineHeight: "var(--control-line-height-sm)",
      fontWeight: 500,
      fontVariantNumeric: "tabular-nums",
      gridArea: "output",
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
  accent: {
    "@layer components": {
      "--progress-bar-fill": "var(--accent)",
    },
  },
  danger: {
    "@layer components": {
      "--progress-bar-fill": "var(--danger)",
    },
  },
  default: {
    "@layer components": {
      "--progress-bar-fill": "var(--default-foreground)",
    },
  },
  success: {
    "@layer components": {
      "--progress-bar-fill": "var(--success)",
    },
  },
  warning: {
    "@layer components": {
      "--progress-bar-fill": "var(--warning)",
    },
  },
  fillSm: {
    "@layer components": {
      borderRadius: "calc(var(--radius) * 0.25)",
    },
  },
  fillLg: {
    "@layer components": {
      borderRadius: "calc(var(--radius) * 0.75)",
    },
  },
  trackSm: {
    "@layer components": {
      height: "0.25rem",
      borderRadius: "calc(var(--radius) * 0.25)",
    },
  },
  trackLg: {
    "@layer components": {
      height: "0.75rem",
      borderRadius: "calc(var(--radius) * 0.75)",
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
const colorStyles = {
  accent: styles.accent,
  danger: styles.danger,
  default: styles.default,
  success: styles.success,
  warning: styles.warning,
};
const fillSizes = {
  sm: styles.fillSm,
  lg: styles.fillLg,
  md: undefined,
};
const trackSizes = {
  sm: styles.trackSm,
  lg: styles.trackLg,
  md: undefined,
};
export interface ProgressBarVariants {
  color?: "accent" | "danger" | "default" | "success" | "warning";
  size?: "lg" | "md" | "sm";
}
export function progressBarVariants({
  color = "accent",
  size = "md",
}: ProgressBarVariants = {}) {
  return {
    base: () => stylex.props(styles.base, colorStyles[color]).className,
    fill: (indeterminate?: boolean) =>
      stylex.props(
        styles.fill,
        fillSizes[size],
        indeterminate && styles.indeterminate,
      ).className,
    output: () => stylex.props(styles.output).className,
    track: () => stylex.props(styles.track, trackSizes[size]).className,
  };
}
