import * as stylex from "@stylexjs/stylex";
import { controlStyles } from "./control.styles";

const autofill = ":is(:-webkit-autofill, :autofill)";

const styles = stylex.create({
  root: {
    "@layer components": {
      display: "flex",
      flexDirection: "column",
      gap: "0.25rem",
      ':where(*) [data-slot="label"]': { width: "fit-content" },
    },
  },
  fullWidth: { "@layer components": { width: "100%" } },
  invalidRoot: {
    "@layer components": {
      ':where(*) [data-slot="description"]': { display: "none" },
    },
  },
  group: {
    "@layer components": {
      "--search-fill": "var(--field-background, var(--default))",
      "--search-hover-fill": "var(--field-hover)",
      "--search-focus-fill": "var(--field-focus)",
      "--search-shadow": "var(--field-shadow)",
      "--search-focus-ring": "0 0 0 2px var(--focus)",
      "--search-field-group-bg": {
        default: "var(--search-fill)",
        "@media (hover: hover)": {
          ":hover:not(:focus-within)": "var(--search-hover-fill)",
        },
        ":focus-within": "var(--search-focus-fill)",
      },
      position: "relative",
      display: "inline-flex",
      height:
        "max(var(--control-target-min, 0px), var(--control-height-md, 2.25rem))",
      alignItems: "center",
      overflow: "hidden",
      borderStyle: "solid",
      borderWidth: "var(--field-border-width, var(--border-width))",
      borderRadius: "var(--field-radius)",
      borderColor: {
        default: "var(--field-border)",
        "@media (hover: hover)": {
          ":hover:not(:focus-within)": "var(--field-border-hover)",
        },
      },
      backgroundColor: "var(--search-field-group-bg)",
      color: "var(--field-foreground, var(--foreground))",
      fontSize: "0.875rem",
      lineHeight: "var(--control-line-height-sm)",
      boxShadow: {
        default: "var(--search-shadow)",
        ":focus-within": "var(--search-focus-ring), var(--search-shadow)",
      },
      outline: {
        default: "none",
        "@media (forced-colors: active)": {
          ":focus-within": "var(--focus-ring)",
        },
      },
      transition:
        "background-color 150ms ease, border-color 150ms ease, box-shadow 150ms var(--ease-out)",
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
      "--search-fill": "var(--fill)",
      "--search-autofill-base": "var(--surface)",
      "--search-hover-fill": "var(--fill-hover)",
      "--search-focus-fill": "var(--fill)",
      "--search-shadow": "0 0 transparent",
      ':focus-within:not([data-invalid]):has([data-slot="search-field-search-icon"])':
        {
          "--search-focus-fill": "var(--fill-hover)",
          "--search-icon-ink": "var(--accent-soft-foreground)",
          boxShadow: "none",
        },
    },
  },
  invalidGroup: {
    "@layer components": {
      "--search-fill": "var(--search-focus-fill)",
      "--search-hover-fill": "var(--search-focus-fill)",
      "--search-focus-ring": "0 0 0 2px var(--danger)",
      outline: "1px solid var(--danger)",
    },
  },
  input: {
    "@layer components": {
      flex: "1 1 0%",
      minWidth: "var(--control-target-min, 0px)",
      borderRadius: 0,
      borderWidth: 0,
      paddingBlock: "0.5rem",
      paddingInline: "0.75rem",
      backgroundColor: "transparent",
      fontSize: { default: "1rem", "@media (min-width: 40rem)": "0.875rem" },
      lineHeight: {
        default: 1.5,
        "@media (min-width: 40rem)": "var(--control-line-height-sm)",
      },
      outline: "none",
      boxShadow: "none",
      "::placeholder": {
        color: "var(--field-placeholder, var(--muted))",
        opacity: 1,
      },
      "::-webkit-search-cancel-button": { appearance: "none" },
      "::-webkit-search-decoration": { appearance: "none" },
      [autofill]: {
        boxShadow:
          "0 0 0 1000px var(--search-field-group-bg) inset, 0 0 0 1000px var(--search-autofill-base, transparent) inset",
        WebkitTextFillColor: "var(--field-foreground)",
        caretColor: "var(--field-foreground)",
        transition: "background-color 9999s ease-in-out",
      },
    },
  },
  searchIcon: {
    "@layer components": {
      pointerEvents: "none",
      flexShrink: 0,
      color: "var(--search-icon-ink, var(--field-placeholder, var(--muted)))",
      marginInlineStart: "0.75rem",
      marginInlineEnd: 0,
      width: "1rem",
      height: "1rem",
    },
  },
  clearButton: {
    "@layer components": {
      marginInlineEnd: "0.5rem",
      "--close-button-size": "1.25rem",
      "--close-button-icon-size": "0.75rem",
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
        styles.root,
        fullWidth && styles.fullWidth,
        invalid && styles.invalidRoot,
      ).className,
    group: (invalid?: boolean, disabled?: boolean) =>
      stylex.props(
        styles.group,
        variant === "secondary" && styles.secondary,
        fullWidth && styles.fullWidth,
        invalid && styles.invalidGroup,
        disabled && controlStyles.disabled,
        controlStyles.reduceTransition,
      ).className,
    input: () => stylex.props(styles.input).className,
    searchIcon: () => stylex.props(styles.searchIcon).className,
    clearButton: (empty: boolean) =>
      stylex.props(styles.clearButton, empty && styles.empty).className,
  };
}
