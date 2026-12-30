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
  fullWidth: { "@layer components": { width: "100%" } },
});

export interface InputLayout {
  /**
   * A `quiet` one reads like the text around it until it is pointed at, as in a table. What stands
   * around a `bare` one is the field, with the fill, the edge, the room and the focus ring.
   */
  face?: "quiet" | "bare";
  fullWidth?: boolean;
  /** Holds an exact text, such as a path or a key. */
  literal?: boolean;
}

export function fieldControlClassName(
  { face, fullWidth, literal }: InputLayout,
  condition: Omit<FieldCondition, "quiet">,
  /** Of a text area. */
  rows?: number,
) {
  return stylex.props(
    face === "bare"
      ? styles.bare
      : [fieldFace({ ...condition, quiet: face === "quiet" }), styles.base],
    fieldInput,
    rows !== undefined && styles.textarea,
    rows === 1 && styles.oneLine,
    literal && vocab.mono,
    fullWidth && styles.fullWidth,
  ).className;
}
