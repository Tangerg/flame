import * as stylex from "@stylexjs/stylex";

const styles = stylex.create({
  base: {
    "@layer components": {
      display: "inline-flex",
      height: "auto",
      width: "fit-content",
      alignItems: "center",
      justifyContent: "center",
      gap: "0.25rem",
    },
  },
  fullWidth: { "@layer components": { width: "100%" } },
  vertical: { "@layer components": { flexDirection: "column" } },
});

export interface ToggleButtonGroupVariants {
  fullWidth?: boolean;
  orientation?: "horizontal" | "vertical";
}

export function toggleButtonGroupVariants({
  fullWidth,
  orientation = "horizontal",
}: ToggleButtonGroupVariants = {}) {
  return stylex.props(
    styles.base,
    fullWidth && styles.fullWidth,
    orientation === "vertical" && styles.vertical,
  ).className;
}
