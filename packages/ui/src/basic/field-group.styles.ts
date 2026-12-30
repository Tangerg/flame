import * as stylex from "@stylexjs/stylex";
import {
  fieldFace,
  fieldInput,
  type FieldCondition,
} from "./field-face.styles";
import { layout, space } from "../tokens.stylex";

const styles = stylex.create({
  group: {
    "@layer components": {
      position: "relative",
      display: "flex",
      height: layout.controlHeight,
      alignItems: "center",
      overflow: "hidden",
    },
  },
  input: {
    "@layer components": {
      // The group has the edge and the ring.
      "--field-edge": "0 0 transparent",
      outline: "none",
      flex: "1 1 0%",
      minWidth: "var(--control-target-min)",
      height: "100%",
      paddingInline: space.s3,
    },
  },
});

/** An input and what stands beside it, dressed as one field. */
export const fieldGroup = (condition: FieldCondition) => [
  fieldFace(condition),
  styles.group,
];

export const groupInput = [fieldInput, styles.input];
