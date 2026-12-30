import * as stylex from "@stylexjs/stylex";
const styles = stylex.create({
  base: {
    "@layer components": {
      position: "relative",
      display: "flex",
      flexDirection: "column",
      gap: "0.75rem",
      overflow: "visible",
      padding: "1rem",
      boxShadow: "var(--surface-shadow)",
      borderRadius: "min(32px, var(--radius-3xl))",
    },
  },
  content: {
    "@layer components": {
      display: "flex",
      flex: "1 1 0%",
      flexDirection: "column",
      gap: "0.25rem",
    },
  },
  description: {
    "@layer components": {
      fontSize: ".875rem",
      lineHeight: "var(--control-line-height-sm)",
      color: "var(--muted)",
    },
  },
  footer: {
    "@layer components": {
      display: "flex",
      flexDirection: "row",
      alignItems: "center",
    },
  },
  header: {
    "@layer components": {
      display: "flex",
      flexDirection: "column",
    },
  },
  title: {
    "@layer components": {
      fontSize: ".875rem",
      lineHeight: "1.5rem",
      fontWeight: 500,
      color: "var(--foreground)",
    },
  },
  default: {
    "@layer components": {
      backgroundColor: "var(--surface)",
    },
  },
  secondary: {
    "@layer components": {
      backgroundColor: "var(--surface-secondary)",
      boxShadow: "none",
    },
  },
  tertiary: {
    "@layer components": {
      backgroundColor: "var(--surface-tertiary)",
      boxShadow: "none",
    },
  },
  transparent: {
    "@layer components": {
      borderStyle: "none",
      backgroundColor: "transparent",
      boxShadow: "0 0 #0000",
    },
  },
});
const variantStyles = {
  default: styles.default,
  secondary: styles.secondary,
  tertiary: styles.tertiary,
  transparent: styles.transparent,
};
export interface CardVariants {
  variant?: "default" | "secondary" | "tertiary" | "transparent";
}
export function cardVariants({ variant = "default" }: CardVariants = {}) {
  return {
    base: () => stylex.props(styles.base, variantStyles[variant]).className,
    content: () => stylex.props(styles.content).className,
    description: () => stylex.props(styles.description).className,
    footer: () => stylex.props(styles.footer).className,
    header: () => stylex.props(styles.header).className,
    title: () => stylex.props(styles.title).className,
  };
}
