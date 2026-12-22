import * as stylex from "@stylexjs/stylex";
import { controlStyles } from "./control.styles";
import { fieldGroupStyles as field } from "./field-group.styles";

const styles = stylex.create({
  group: {
    "@layer components": {
      ':has([data-slot="search-field-search-icon"]) [data-slot="search-field-input"]':
        {
          paddingInlineStart: "0.5rem",
        },
      ':has([slot="clear"]) [data-slot="search-field-input"]': {
        paddingInlineEnd: "0.5rem",
      },
    },
  },
  secondary: {
    "@layer components": {
      ':focus-within:not([data-invalid]):has([data-slot="search-field-search-icon"])':
        {
          "--group-field-focus-fill": "var(--fill-hover)",
          "--search-icon-ink": "var(--accent-soft-foreground)",
          boxShadow: "none",
        },
    },
  },
  input: {
    "@layer components": {
      "::-webkit-search-cancel-button": { appearance: "none" },
      "::-webkit-search-decoration": { appearance: "none" },
    },
  },
  searchIcon: {
    "@layer components": {
      pointerEvents: "none",
      flexShrink: 0,
      color: "var(--search-icon-ink, var(--field-placeholder, var(--muted)))",
      marginInlineStart: "0.75rem",
      marginInlineEnd: 0,
    },
  },
  clearButton: {
    "@layer components": {
      marginInlineEnd: "0.5rem",
      "--close-button-size": "1.25rem",
      flexShrink: 0,
    },
  },
  empty: {
    "@layer components": {
      "--close-button-disabled-opacity": 0,
      pointerEvents: "none",
    },
  },
});

export interface SearchFieldVariants {
  fullWidth?: boolean;
  variant?: "primary" | "secondary";
}

export function searchFieldVariants({
  fullWidth,
  variant,
}: SearchFieldVariants = {}) {
  return {
    base: (invalid?: boolean) =>
      stylex.props(
        field.root,
        fullWidth && field.fullWidth,
        invalid && field.invalidRoot,
      ).className,
    group: (invalid?: boolean, disabled?: boolean) =>
      stylex.props(
        field.group,
        styles.group,
        variant === "secondary" && field.secondary,
        variant === "secondary" && styles.secondary,
        fullWidth && field.fullWidth,
        invalid && field.invalidGroup,
        disabled && controlStyles.disabled,
        controlStyles.reduceTransition,
      ).className,
    input: () => stylex.props(field.input, styles.input).className,
    searchIcon: () => stylex.props(styles.searchIcon).className,
    clearButton: (empty: boolean) =>
      stylex.props(styles.clearButton, empty && styles.empty).className,
  };
}
