import * as stylex from "@stylexjs/stylex";

const styles = stylex.create({
  base: {
    "@layer components": {
      display: "flex",
      flexDirection: "column",
      alignItems: "flex-start",
      gap: "0.125rem",
    },
  },
});

export function menuSectionVariants() {
  return stylex.props(styles.base).className;
}
