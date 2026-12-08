import * as stylex from "@stylexjs/stylex";
const styles = stylex.create({
  base: {
    "@layer components": {
      fontSize: ".875rem",
      lineHeight: "var(--control-line-height-sm)",
      fontWeight: 500,
      color: "var(--foreground)",
    },
  },
  isDisabled: {
    "@layer components": {
      opacity: "var(--disabled-opacity)",
      cursor: "var(--cursor-disabled)",
      pointerEvents: "none",
    },
  },
  isInvalid: {
    "@layer components": {
      color: "var(--danger)",
    },
  },
  isRequired: {
    "@layer components": {
      "::after": {
        marginInlineStart: "0.125rem",
        color: "var(--danger)",
        content: '"*"',
      },
    },
  },
});
export interface LabelVariants {
  isDisabled?: boolean;
  isInvalid?: boolean;
  isRequired?: boolean;
}
export function labelVariants({
  isDisabled,
  isInvalid,
  isRequired,
}: LabelVariants = {}) {
  return stylex.props(
    styles.base,
    isDisabled && styles.isDisabled,
    isInvalid && styles.isInvalid,
    isRequired && styles.isRequired,
  ).className;
}
