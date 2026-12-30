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
      minWidth: "1.25rem",
      height: "1.25rem",
      alignItems: "center",
      justifyContent: "center",
      borderRadius: "var(--shape-2xs)",
      backgroundColor: "var(--default)",
      paddingInline: "0.25rem",
      fontFamily: "var(--font-sans)",
      fontSize: "var(--fs-ui-sm)",
      lineHeight: 1,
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
  // The keys alone, beside the words that say what they do.
  light: {
    "@layer components": {
      minWidth: 0,
      height: "auto",
      paddingInline: 0,
      backgroundColor: "transparent",
      color: "var(--kbd-fg, var(--muted))",
      fontSize: "var(--fs-ui-xs)",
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
