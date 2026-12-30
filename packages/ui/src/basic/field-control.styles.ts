import * as stylex from "@stylexjs/stylex";
import { layout } from "../tokens.stylex";
import { controlStyles } from "../control.styles";
import { vocab } from "../vocabulary";
const styles = stylex.create({
  base: {
    "@layer components": {
      "--field-fill": "var(--field-background, var(--default))",
      "--field-hover-fill": "var(--field-hover)",
      "--field-focus-fill": "var(--field-focus)",
      "--field-control-shadow": "var(--field-shadow)",
      "--field-focus-shadow": "0 0 0 2px var(--focus)",
      "--field-current-fill": {
        default: "var(--field-fill)",
        "@media (hover: hover)": {
          ":hover:not(:focus)": "var(--field-hover-fill)",
        },
        ":focus": "var(--field-focus-fill)",
      },
      borderRadius: "var(--field-radius)",
      borderStyle: "solid",
      borderWidth: "var(--field-border-width, var(--border-width))",
      borderColor: {
        default: "var(--field-border)",
        "@media (hover: hover)": {
          ":hover:not(:focus)": "var(--field-border-hover)",
        },
        ":focus": "var(--field-border-focus)",
      },
      backgroundColor: "var(--field-current-fill)",
      minHeight: layout.controlHeight,
      paddingInline: "0.75rem",
      paddingBlock:
        "min(0.5rem, max(0px, calc((var(--control-height-md, 2.25rem) - 1lh) / 2)))",
      fontSize: "var(--field-text-size, 0.875rem)",
      lineHeight: "var(--control-line-height-sm)",
      color: {
        default: "var(--field-foreground, var(--foreground))",
        "::placeholder": "var(--field-placeholder, var(--muted))",
      },
      outline: {
        default: "none",
        "@media (forced-colors: active)": {
          default: "1px solid FieldText",
          ":focus": "var(--focus-ring)",
        },
      },
      boxShadow: {
        default: "var(--field-control-shadow)",
        ":focus": "var(--field-focus-shadow), var(--field-control-shadow)",
        ":is(:-webkit-autofill, :autofill)": {
          default:
            "0 0 0 1000px var(--field-current-fill) inset, 0 0 0 1000px var(--field-autofill-base, transparent) inset, var(--field-control-shadow)",
          ":focus":
            "0 0 0 1000px var(--field-current-fill) inset, 0 0 0 1000px var(--field-autofill-base, transparent) inset, var(--field-focus-shadow), var(--field-control-shadow)",
        },
      },
      transition: {
        default:
          "background-color 150ms ease, border-color 150ms ease, box-shadow 150ms var(--ease-out)",
        ":is(:-webkit-autofill, :autofill)":
          "background-color 9999s ease-in-out, border-color 150ms ease",
      },
      WebkitTextFillColor: {
        ":is(:-webkit-autofill, :autofill)":
          "var(--field-foreground, var(--foreground))",
      },
      caretColor: {
        ":is(:-webkit-autofill, :autofill)":
          "var(--field-foreground, var(--foreground))",
      },
      // NumberField is the control with steppers.
      appearance: {
        ':is([type="number"])': "textfield",
        "::-webkit-inner-spin-button": "none",
      },
      margin: { "::-webkit-inner-spin-button": 0 },
    },
  },
  secondary: {
    "@layer components": {
      "--field-fill": "var(--fill)",
      "--field-autofill-base": "var(--surface)",
      "--field-hover-fill": "var(--fill-hover)",
      "--field-focus-fill": "var(--fill)",
      "--field-control-shadow": "0 0 transparent",
      "--fill-read-only": "color-mix(in oklab, var(--fill) 50%, transparent)",
    },
  },
  // Paler than its neighbours and without an edge, so that nobody starts typing.
  readOnly: {
    "@layer components": {
      "--field-fill": "var(--fill-read-only)",
      "--field-hover-fill": "var(--field-fill)",
      "--field-focus-fill": "var(--field-fill)",
      "--field-control-shadow": "0 0 transparent",
      cursor: "default",
    },
  },
  invalid: {
    "@layer components": {
      "--field-fill": "var(--field-focus-fill)",
      "--field-hover-fill": "var(--field-focus-fill)",
      "--field-focus-shadow": "0 0 0 2px var(--danger)",
      outline: "1px solid var(--danger)",
      outlineOffset: 0,
    },
  },
  // As high as its rows, then as its text up to a reading height, then it scrolls.
  // A field sized by its content ignores its rows, so they set its least height.
  textarea: {
    "@layer components": {
      fieldSizing: "content",
      minHeight: `calc(${layout.controlHeight} + (var(--field-rows) - 1) * 1lh)`,
      maxHeight: "min(24lh, 60dvh)",
      resize: "vertical",
    },
  },
  // It grows by itself, so one line needs no grip.
  oneLine: {
    "@layer components": {
      resize: { default: null, "@supports (field-sizing: content)": "none" },
    },
  },
  fullWidth: {
    "@layer components": {
      width: "100%",
    },
  },
});
export interface InputVariants {
  fullWidth?: boolean;
  literal?: boolean;
  variant?: "primary" | "secondary";
}
export function fieldControlClassName(
  { fullWidth, literal, variant }: InputVariants,
  {
    disabled,
    invalid,
    readOnly,
  }: {
    disabled?: boolean;
    invalid?: boolean;
    readOnly?: boolean;
  },
  /** Of a text area. */
  rows?: number,
) {
  return stylex.props(
    styles.base,
    variant === "secondary" && styles.secondary,
    readOnly && styles.readOnly,
    invalid && styles.invalid,
    disabled && controlStyles.disabled,
    rows !== undefined && styles.textarea,
    rows === 1 && styles.oneLine,
    literal && vocab.mono,
    fullWidth && styles.fullWidth,
    controlStyles.reduceTransition,
  ).className;
}
