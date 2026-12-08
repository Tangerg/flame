import * as stylex from "@stylexjs/stylex";

const styles = stylex.create({
  base: {
    "@layer components": {
      fontSize: ".75rem",
      lineHeight: "var(--control-line-height-xs)",
      textWrap: "wrap",
      overflowWrap: "break-word",
      color: "var(--muted)",
    },
  },
});

export function descriptionVariants() {
  return stylex.props(styles.base).className;
}
