import * as stylex from "@stylexjs/stylex";
const styles = stylex.create({
  base: {
    "@layer components": {
      display: "inline-flex",
      height: "auto",
      width: "fit-content",
      alignItems: "center",
      justifyContent: "center",
      gap: 0,
    },
  },
  separator: {
    "@layer components": {
      borderRadius: "calc(var(--radius) * 0.5)",
      backgroundColor: "currentcolor",
      opacity: 0.15,
      position: "absolute",
      pointerEvents: "none",
      transition: "opacity 150ms var(--ease-smooth)",
      transitionProperty: {
        ':is([data-motion="off"], [data-motion="off"] *, [data-reduce-motion="true"], [data-reduce-motion="true"] *)':
          "none",
        "@media (prefers-reduced-motion: reduce)": "none",
      },
    },
  },
  fullWidth: {
    "@layer components": {
      width: "100%",
    },
  },
  isDetached: {
    "@layer components": {
      gap: "0.25rem",
    },
  },
  horizontal: {
    "@layer components": {
      flexDirection: "row",
    },
  },
  vertical: {
    "@layer components": {
      flexDirection: "column",
    },
  },
  separatorHorizontal: {
    "@layer components": {
      insetInlineStart: "-1px",
      top: "25%",
      width: "1px",
      height: "50%",
    },
  },
  separatorVertical: {
    "@layer components": {
      insetInlineStart: "25%",
      top: "-1px",
      width: "50%",
      height: "1px",
    },
  },
  separatorDetached: {
    "@layer components": {
      display: "none",
    },
  },
});
const orientationStyles = {
  horizontal: styles.horizontal,
  vertical: styles.vertical,
};
const separatorStyles = {
  horizontal: styles.separatorHorizontal,
  vertical: styles.separatorVertical,
};
export interface ToggleButtonGroupVariants {
  fullWidth?: boolean;
  isDetached?: boolean;
  orientation?: "horizontal" | "vertical";
}
export function toggleButtonGroupVariants({
  fullWidth,
  isDetached,
  orientation = "horizontal",
}: ToggleButtonGroupVariants = {}) {
  return {
    base: () =>
      stylex.props(
        styles.base,
        fullWidth && styles.fullWidth,
        isDetached && styles.isDetached,
        orientationStyles[orientation],
      ).className,
    separator: () =>
      stylex.props(
        styles.separator,
        separatorStyles[orientation],
        isDetached && styles.separatorDetached,
      ).className,
  };
}
