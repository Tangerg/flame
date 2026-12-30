import * as stylex from "@stylexjs/stylex";
import { fieldGroup, groupInput } from "./field-group.styles";
import type { FieldCondition } from "./field-face.styles";
import { motion, space } from "../tokens.stylex";

const styles = stylex.create({
  // On a raised surface the fill and the darker glyph show the focus.
  quiet: {
    "@layer components": {
      "--field-fill": {
        default: "var(--fill)",
        ":focus-within": "var(--fill-hover)",
      },
      "--search-icon-ink": { ":focus-within": "var(--foreground)" },
      outline: {
        default: null,
        "@media (forced-colors: active)": {
          default: "1px solid FieldText",
          ":focus-within": "var(--focus-ring)",
        },
      },
    },
  },
  icon: {
    "@layer components": {
      pointerEvents: "none",
      color: "var(--search-icon-ink, var(--field-placeholder))",
      marginInlineStart: "var(--search-field-inset, calc(var(--spacing) * 3))",
      transitionProperty: "color",
      transitionDuration: motion.color,
      transitionTimingFunction: motion.easeState,
    },
  },
  input: {
    "@layer components": {
      paddingInlineStart: space.s2,
      "::-webkit-search-cancel-button": { appearance: "none" },
      "::-webkit-search-decoration": { appearance: "none" },
    },
  },
  clearableInput: { "@layer components": { paddingInlineEnd: space.s2 } },
  clear: { width: space.s5, height: space.s5, marginInlineEnd: space.s2 },
  nothingToClear: { opacity: 0 },
});

export const searchFieldClasses = {
  group: (condition: FieldCondition) =>
    stylex.props(
      fieldGroup(condition),
      condition.raised && !condition.invalid && styles.quiet,
    ).className,
  icon: stylex.props(styles.icon).className,
  input: (clearable: boolean) =>
    stylex.props(groupInput, styles.input, clearable && styles.clearableInput)
      .className,
  clear: (empty: boolean) =>
    stylex.props(styles.clear, empty && styles.nothingToClear).className,
};
