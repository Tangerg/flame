import * as stylex from "@stylexjs/stylex";

const styles = stylex.create({
  base: {
    "@layer components": {
      width: "100%",
      paddingInline: "0.5rem",
      paddingTop: "0.375rem",
      paddingBottom: "0.25rem",
      textAlign: "start",
      fontSize: ".75rem",
      lineHeight: "var(--control-line-height-xs)",
      fontWeight: 500,
      color: "var(--muted)",
    },
  },
});

export function headerVariants() {
  return stylex.props(styles.base).className;
}
