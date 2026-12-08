import * as stylex from "@stylexjs/stylex";

const styles = stylex.create({
  abbr: {
    "@layer components": {
      display: "flex",
      justifyContent: "center",
      alignItems: "center",
      width: "100%",
      height: "100%",
      textDecoration: "none",
    },
  },
  base: {
    "@layer components": {
      display: "inline-flex",
      height: "1.5rem",
      alignItems: "center",
      borderRadius: "calc(var(--radius) * 1)",
      backgroundColor: "var(--default)",
      paddingInline: "0.5rem",
      textAlign: "center",
      fontFamily: "var(--font-sans)",
      fontSize: ".875rem",
      lineHeight: "var(--control-line-height-sm)",
      fontWeight: 500,
      whiteSpace: "nowrap",
      color: "var(--muted)",
      wordSpacing: "-0.25rem",
    },
  },
  content: {
    "@layer components": {
      display: "flex",
      justifyContent: "center",
      alignItems: "center",
    },
  },
  light: {
    "@layer components": {
      backgroundColor: "transparent",
    },
  },
});

export interface KbdVariants {
  variant?: "default" | "light";
}

export function kbdVariants({ variant }: KbdVariants = {}) {
  return {
    abbr: () => stylex.props(styles.abbr).className,
    base: () =>
      stylex.props(styles.base, variant === "light" && styles.light).className,
    content: () => stylex.props(styles.content).className,
  };
}
