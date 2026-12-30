import * as stylex from "@stylexjs/stylex";
const styles = stylex.create({
  base: {
    "@layer components": {
      display: "inline-flex",
      height: "auto",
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
});
const orientationStyles = {
  horizontal: styles.horizontal,
  vertical: styles.vertical,
};
const separatorStyles = {
  horizontal: styles.separatorHorizontal,
  vertical: styles.separatorVertical,
};
export interface ButtonGroupVariants {
  fullWidth?: boolean;
  orientation?: "horizontal" | "vertical";
}
export function buttonGroupVariants({
  fullWidth,
  orientation = "horizontal",
}: ButtonGroupVariants = {}) {
  return {
    base: () =>
      stylex.props(
        styles.base,
        fullWidth && styles.fullWidth,
        orientationStyles[orientation],
      ).className,
    separator: () =>
      stylex.props(styles.separator, separatorStyles[orientation]).className,
  };
}

// Menu triggers insert focus guards among the buttons while open.
const first = ":nth-child(1 of :not([data-base-ui-focus-guard]))";
const last = ":nth-last-child(1 of :not([data-base-ui-focus-guard]))";
const radius = "var(--button-radius, var(--radius-3xl))";

export const joinedButtonStyles = stylex.create({
  horizontal: {
    "@layer components": {
      alignSelf: "stretch",
      height: "auto",
      minHeight: "var(--button-size)",
      borderStartStartRadius: {
        default: 0,
        [first]: radius,
      },
      borderEndStartRadius: {
        default: 0,
        [first]: radius,
      },
      borderStartEndRadius: {
        default: 0,
        [last]: radius,
      },
      borderEndEndRadius: {
        default: 0,
        [last]: radius,
      },
    },
  },
  vertical: {
    "@layer components": {
      borderStartStartRadius: {
        default: 0,
        [first]: radius,
      },
      borderStartEndRadius: {
        default: 0,
        [first]: radius,
      },
      borderEndStartRadius: {
        default: 0,
        [last]: radius,
      },
      borderEndEndRadius: {
        default: 0,
        [last]: radius,
      },
    },
  },
});
