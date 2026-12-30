import * as stylex from "@stylexjs/stylex";
const styles = stylex.create({
  base: {
    "@layer components": {
      position: "relative",
      color: "var(--foreground)",
    },
  },
  default: {
    "@layer components": {
      backgroundColor: "var(--surface)",
      color: "var(--surface-foreground)",
    },
  },
  secondary: {
    "@layer components": {
      backgroundColor: "var(--surface-secondary)",
      color: "var(--surface-secondary-foreground)",
    },
  },
  tertiary: {
    "@layer components": {
      backgroundColor: "var(--surface-tertiary)",
      color: "var(--surface-tertiary-foreground)",
    },
  },
  transparent: {
    "@layer components": {
      backgroundColor: "transparent",
    },
  },
});
const variantStyles = {
  default: styles.default,
  secondary: styles.secondary,
  tertiary: styles.tertiary,
  transparent: styles.transparent,
};
export interface SurfaceVariants {
  variant?: "default" | "secondary" | "tertiary" | "transparent";
}
export function surfaceVariants({ variant = "default" }: SurfaceVariants = {}) {
  return stylex.props(styles.base, variantStyles[variant]).className;
}
