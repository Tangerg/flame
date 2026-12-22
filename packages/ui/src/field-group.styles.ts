import * as stylex from "@stylexjs/stylex";

const autofill = ":is(:-webkit-autofill, :autofill)";

export const fieldGroupStyles = stylex.create({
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
      "--group-field-fill": "var(--field-background, var(--default))",
      "--group-field-hover-fill": "var(--field-hover)",
      "--group-field-focus-fill": "var(--field-focus)",
      "--group-field-shadow": "var(--field-shadow)",
      "--group-field-focus-ring": "0 0 0 2px var(--focus)",
      "--group-field-bg": {
        default: "var(--group-field-fill)",
        "@media (hover: hover)": {
          ":hover:not(:focus-within)": "var(--group-field-hover-fill)",
        },
        ":focus-within": "var(--group-field-focus-fill)",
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
      backgroundColor: "var(--group-field-bg)",
      color: "var(--field-foreground, var(--foreground))",
      fontSize: "0.875rem",
      lineHeight: "var(--control-line-height-sm)",
      boxShadow: {
        default: "var(--group-field-shadow)",
        ":focus-within":
          "var(--group-field-focus-ring), var(--group-field-shadow)",
      },
      outline: {
        default: "none",
        "@media (forced-colors: active)": {
          ":focus-within": "var(--focus-ring)",
        },
      },
      transition:
        "background-color 150ms ease, border-color 150ms ease, box-shadow 150ms var(--ease-out)",
    },
  },
  secondary: {
    "@layer components": {
      "--group-field-fill": "var(--fill)",
      "--group-field-autofill-base": "var(--surface)",
      "--group-field-hover-fill": "var(--fill-hover)",
      "--group-field-focus-fill": "var(--fill)",
      "--group-field-shadow": "0 0 transparent",
    },
  },
  invalidGroup: {
    "@layer components": {
      "--group-field-fill": "var(--group-field-focus-fill)",
      "--group-field-hover-fill": "var(--group-field-focus-fill)",
      "--group-field-focus-ring": "0 0 0 2px var(--danger)",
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
      [autofill]: {
        boxShadow:
          "0 0 0 1000px var(--group-field-bg) inset, 0 0 0 1000px var(--group-field-autofill-base, transparent) inset",
        WebkitTextFillColor: "var(--field-foreground)",
        caretColor: "var(--field-foreground)",
        transition: "background-color 9999s ease-in-out",
      },
    },
  },
});
