import * as stylex from "@stylexjs/stylex";
import { controlStyles } from "../control.styles";
import { color, layout, motion, radius } from "../tokens.stylex";

// A control has the focus itself, a group has it in its input.
const FOCUSED = ":is(:focus-visible, :has(input:focus-visible))";

const styles = stylex.create({
  base: {
    "@layer components": {
      "--field-fill": "var(--field-background)",
      "--field-hover-fill": "var(--field-hover)",
      "--field-edge": "var(--field-shadow)",
      "--field-bg": {
        default: "var(--field-fill)",
        "@media (hover: hover)": {
          ":hover:not(:focus-within)": "var(--field-hover-fill)",
        },
      },
      borderRadius: radius.field,
      backgroundColor: "var(--field-bg)",
      boxShadow: "var(--field-edge)",
      outline: {
        default: null,
        [FOCUSED]: "var(--focus-ring)",
        "@media (forced-colors: active)": {
          default: "1px solid FieldText",
          [FOCUSED]: "var(--focus-ring)",
        },
      },
      outlineOffset: 0,
      color: color.foreground,
      fontSize: "var(--field-text-size)",
      lineHeight: "var(--control-line-height-sm)",
      transitionProperty: "background-color",
      transitionDuration: motion.color,
      transitionTimingFunction: motion.easeState,
    },
  },
  // One line stands in the middle, and a longer text starts as high.
  line: {
    "@layer components": {
      minHeight: layout.controlHeight,
      paddingBlock: "max(0px, (var(--control-height-md) - 1lh) / 2)",
    },
  },
  raised: {
    "@layer components": {
      "--field-fill": "var(--fill)",
      "--field-hover-fill": "var(--fill-hover)",
      "--field-edge": "0 0 transparent",
      "--fill-read-only": "color-mix(in oklab, var(--fill) 50%, transparent)",
    },
  },
  quiet: {
    "@layer components": {
      "--field-fill": "transparent",
      "--field-hover-fill": "var(--fill-hover)",
      "--field-edge": "0 0 transparent",
    },
  },
  // Its fill shows the focus.
  shaded: {
    "@layer components": {
      "--field-fill": {
        default: "var(--fill)",
        ":focus-within": "var(--fill-hover)",
      },
      outline: {
        default: "none",
        "@media (forced-colors: active)": {
          default: "1px solid FieldText",
          ":focus-within": "var(--focus-ring)",
        },
      },
    },
  },
  // Paler than its neighbours and without an edge, so that nobody starts typing.
  readOnly: {
    "@layer components": {
      "--field-fill": "var(--fill-read-only)",
      "--field-hover-fill": "var(--fill-read-only)",
      "--field-edge": "0 0 transparent",
      cursor: "default",
    },
  },
  quietReadOnly: {
    "@layer components": {
      "--field-hover-fill": "transparent",
      cursor: "default",
    },
  },
  invalid: {
    "@layer components": {
      "--field-hover-fill": "var(--field-fill)",
      outline: {
        default: "1px solid var(--danger)",
        [FOCUSED]: "2px solid var(--danger)",
      },
    },
  },
  input: {
    "@layer components": {
      "::placeholder": { color: "var(--field-placeholder)" },
      // Browsers paint an autofilled input, and only an inset shadow covers that.
      ":is(:-webkit-autofill, :autofill)": {
        boxShadow:
          "0 0 0 1000px var(--field-bg) inset, 0 0 0 1000px var(--field-background) inset, var(--field-edge)",
        WebkitTextFillColor: "var(--foreground)",
        caretColor: "var(--foreground)",
        transition: "background-color 9999s ease-in-out",
      },
    },
  },
  grouped: {
    "@layer components": { "--field-edge": "0 0 transparent", outline: "none" },
  },
});

/** How high a field is, and where its text stands in it. */
export const fieldLine = styles.line;

export const fieldInput = styles.input;

/** An input whose group has the edge and the ring. */
export const groupedInput = [styles.input, styles.grouped];

export interface FieldCondition {
  /** It stands on a card, a dialog or a popover, whose surface is the fill of a field. */
  raised?: boolean;
  /** It reads like the text around it until it is pointed at. */
  quiet?: boolean;
  /** On a raised surface it shows the focus with its fill instead of a ring. */
  shaded?: boolean;
  readOnly?: boolean;
  invalid?: boolean;
  disabled?: boolean;
}

/** The look of whatever takes a value: an input, a group around one, or a button with a choice. */
export function fieldFace({
  raised,
  quiet,
  shaded,
  readOnly,
  invalid,
  disabled,
}: FieldCondition) {
  return [
    styles.base,
    raised && styles.raised,
    raised && shaded && !invalid && styles.shaded,
    quiet && styles.quiet,
    readOnly && (quiet ? styles.quietReadOnly : styles.readOnly),
    invalid && styles.invalid,
    disabled && controlStyles.disabled,
  ];
}
