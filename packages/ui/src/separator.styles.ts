import * as stylex from "@stylexjs/stylex";
const styles = stylex.create({
  base: {
    "@layer components": {
      flexShrink: 0,
      borderRadius: "calc(var(--radius) * 0.5)",
      borderTopWidth: 0,
      borderBottomWidth: 0,
      backgroundColor: "var(--separator)",
      height: "1px",
      width: "100%",
    },
  },
  horizontal: {
    "@layer components": {
      height: "1px",
      width: "100%",
    },
  },
  vertical: {
    "@layer components": {
      height: "auto",
      minHeight: "0.5rem",
      width: "1px",
      alignSelf: "stretch",
    },
  },
  default: {
    "@layer components": {
      backgroundColor: "var(--separator)",
    },
  },
  secondary: {
    "@layer components": {
      backgroundColor: "var(--separator-secondary)",
    },
  },
  tertiary: {
    "@layer components": {
      backgroundColor: "var(--separator-tertiary)",
    },
  },
});
const orientationStyles = {
  horizontal: styles.horizontal,
  vertical: styles.vertical,
};
const variantStyles = {
  default: styles.default,
  secondary: styles.secondary,
  tertiary: styles.tertiary,
};
export interface SeparatorVariants {
  orientation?: "horizontal" | "vertical";
  variant?: "default" | "secondary" | "tertiary";
}
export function separatorVariants({
  orientation = "horizontal",
  variant = "default",
}: SeparatorVariants = {}) {
  return stylex.props(
    styles.base,
    orientationStyles[orientation],
    variantStyles[variant],
  ).className;
}
