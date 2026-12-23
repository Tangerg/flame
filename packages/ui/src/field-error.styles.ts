import * as stylex from "@stylexjs/stylex";

const styles = stylex.create({
  base: {
    "@layer components": {
      paddingInline: "0.25rem",
      fontSize: ".75rem",
      lineHeight: "var(--control-line-height-xs)",
      overflowWrap: "break-word",
      color: "var(--danger-soft-foreground)",
    },
  },
});

export function fieldErrorVariants() {
  return stylex.props(styles.base).className;
}
