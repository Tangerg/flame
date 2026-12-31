import * as stylex from "@stylexjs/stylex";
import { fieldGroup, groupInput } from "./field-group.styles";
import type { FieldCondition } from "./field-face.styles";
import { fontSize, layout, motion, radius, space } from "../tokens.stylex";

const styles = stylex.create({
  sm: {
    "@layer components": {
      height: layout.controlHeightSm,
      fontSize: fontSize.uiSm,
    },
  },
  leading: { "@layer components": { borderRadius: radius.menu } },
  icon: {
    "@layer components": {
      pointerEvents: "none",
      color: "var(--field-placeholder)",
      marginInlineStart: space.s3,
      transitionProperty: "color",
      transitionDuration: motion.color,
      transitionTimingFunction: motion.easeState,
    },
  },
  litIcon: {
    "@layer components": {
      color: {
        default: "var(--field-placeholder)",
        ":is(:focus-within > *)": "var(--foreground)",
      },
    },
  },
  leadingIcon: { "@layer components": { marginInlineStart: space.s2 } },
  input: {
    "@layer components": {
      paddingInlineStart: space.s2,
      "::-webkit-search-cancel-button": { appearance: "none" },
      "::-webkit-search-decoration": { appearance: "none" },
    },
  },
  clearableInput: { "@layer components": { paddingInlineEnd: space.s2 } },
  clear: { marginInlineEnd: space.s1 },
  nothingToClear: { opacity: 0 },
});

export interface SearchLook {
  size?: "sm" | "md";
  /** The rows of a list follow below it: it starts where their text does and has their corners. */
  leadsList?: boolean;
}

export const searchFieldClasses = {
  group: ({ size, leadsList }: SearchLook, condition: FieldCondition) =>
    stylex.props(
      fieldGroup({ ...condition, shaded: true }),
      size === "sm" && styles.sm,
      leadsList && styles.leading,
    ).className,
  icon: ({ leadsList }: SearchLook, { raised, invalid }: FieldCondition) =>
    stylex.props(
      styles.icon,
      raised && !invalid && styles.litIcon,
      leadsList && styles.leadingIcon,
    ).className,
  input: (clearable: boolean) =>
    stylex.props(groupInput, styles.input, clearable && styles.clearableInput)
      .className,
  clear: (empty: boolean) =>
    stylex.props(styles.clear, empty && styles.nothingToClear).className,
};
