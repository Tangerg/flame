import * as stylex from "@stylexjs/stylex";
import { controlStyles } from "./control.styles";
import { fieldGroupStyles as field } from "./field-group.styles";

const styles = stylex.create({
  // The fill and the tinted glyph already show focus on a quiet field.
  secondary: {
    "@layer components": {
      "--group-field-focus-fill": "var(--fill-hover)",
      "--search-icon-ink": { ":focus-within": "var(--accent-soft-foreground)" },
      boxShadow: {
        default: "var(--group-field-shadow)",
        ":focus-within": "none",
      },
    },
  },
  icon: {
    "@layer components": {
      pointerEvents: "none",
      flexShrink: 0,
      color: "var(--search-icon-ink, var(--field-placeholder, var(--muted)))",
      marginInlineStart: "var(--search-field-inset, 0.75rem)",
    },
  },
  input: {
    "@layer components": {
      paddingInlineStart: "0.5rem",
      "::-webkit-search-cancel-button": { appearance: "none" },
      "::-webkit-search-decoration": { appearance: "none" },
    },
  },
  clearableInput: { "@layer components": { paddingInlineEnd: "0.5rem" } },
  clear: {
    "@layer components": {
      marginInlineEnd: "0.5rem",
      "--close-button-size": "1.25rem",
      flexShrink: 0,
    },
  },
  nothingToClear: {
    "@layer components": {
      "--close-button-disabled-opacity": 0,
      pointerEvents: "none",
    },
  },
});

export interface SearchFieldVariants {
  variant?: "primary" | "secondary";
}

export const searchFieldClasses = {
  group: ({
    variant,
    invalid,
    disabled,
  }: SearchFieldVariants & { invalid: boolean; disabled: boolean }) =>
    stylex.props(
      field.group,
      variant === "secondary" && field.secondary,
      variant === "secondary" && !invalid && styles.secondary,
      invalid && field.invalidGroup,
      disabled && controlStyles.disabled,
      controlStyles.reduceTransition,
    ).className,
  icon: stylex.props(styles.icon).className,
  input: (clearable: boolean) =>
    stylex.props(field.input, styles.input, clearable && styles.clearableInput)
      .className,
  clear: (empty: boolean) =>
    stylex.props(styles.clear, empty && styles.nothingToClear).className,
};
