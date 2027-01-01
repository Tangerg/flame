import * as stylex from "@stylexjs/stylex";
import {
  fieldFace,
  fieldInput,
  type FieldCondition,
} from "./field-face.styles";
import { layout, space } from "../tokens.stylex";
import { vocab } from "../vocabulary";

const styles = stylex.create({
  base: {
    "@layer components": {
      minHeight: layout.controlHeight,
      paddingInline: space.s3,
      paddingBlock: "max(0px, (var(--control-height-md) - 1lh) / 2)",
      // NumberField is the control with steppers.
      appearance: {
        ':is([type="number"])': "textfield",
        "::-webkit-inner-spin-button": "none",
      },
      margin: { "::-webkit-inner-spin-button": 0 },
    },
  },
  quiet: {
    "@layer components": {
      paddingInline: space.s1_5,
      textOverflow: "ellipsis",
    },
  },
  bare: {
    "@layer components": {
      minWidth: 0,
      outline: "none",
      fontSize: "var(--field-text-size)",
      lineHeight: "var(--control-line-height-sm)",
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
  numeric: {
    "@layer components": {
      textAlign: "end",
      fontVariantNumeric: "tabular-nums",
    },
  },
  fullWidth: { "@layer components": { width: "100%" } },
  hanging: {
    "@layer components": {
      width: `calc(100% + 2 * ${space.s2})`,
      marginInline: `calc(-1 * ${space.s2})`,
      paddingInline: space.s2,
    },
  },
});

export interface InputLayout {
  /**
   * A `quiet` one reads like the text around it until it is pointed at, as in a
   * table. Around a `bare` one stands the field itself, with the fill, the
   * edge, the room and the focus ring.
   */
  face?: "quiet" | "bare";
  fullWidth?: boolean;
  /**
   * As wide as its column with its text, so that the text stands on the edge of
   * the column and the fill reaches out around it.
   */
  hang?: boolean;
  /** Holds an exact text, such as a path or a key. */
  literal?: boolean;
  /** Holds a figure, which ends where the field does. */
  numeric?: boolean;
}

export function fieldControlClassName(
  { face, fullWidth, hang, literal, numeric }: InputLayout,
  condition: Omit<FieldCondition, "quiet">,
  /** Of a text area. */
  rows?: number,
) {
  return stylex.props(
    face === "bare"
      ? styles.bare
      : [
          fieldFace({ ...condition, quiet: face === "quiet" }),
          styles.base,
          face === "quiet" && styles.quiet,
        ],
    fieldInput,
    rows !== undefined && styles.textarea,
    rows === 1 && styles.oneLine,
    literal && vocab.mono,
    numeric && styles.numeric,
    hang ? styles.hanging : fullWidth && styles.fullWidth,
  ).className;
}
