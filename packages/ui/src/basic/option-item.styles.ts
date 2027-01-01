import * as stylex from "@stylexjs/stylex";
import { controlStyles } from "../control.styles";
import {
  color,
  layout,
  motion,
  radius,
  space,
  surface,
} from "../tokens.stylex";

const styles = stylex.create({
  item: {
    "@layer components": {
      position: "relative",
      display: "flex",
      alignItems: "center",
      gap: space.s2,
      width: "100%",
      minHeight: layout.menuRowHeight,
      paddingInline: space.s2,
      paddingBlock: "max(0px, (var(--menu-row-height) - 1lh) / 2)",
      borderRadius: radius.menu,
      color: color.foreground,
      textAlign: "start",
      overflowWrap: "anywhere",
      cursor: "var(--cursor-interactive)",
      transform: { ":active": motion.press },
      transitionProperty: "transform",
      transitionDuration: motion.fast,
      transitionTimingFunction: motion.easeOut,
    },
  },
  highlighted: { "@layer components": { backgroundColor: surface.default } },
  pressed: { "@layer components": { transform: motion.press } },
});

export interface OptionState {
  disabled?: boolean;
  /** The arrow keys or the pointer stand on it. */
  highlighted: boolean;
}

/**
 * One row of a list to choose from, whether a menu, a select or a search owns it. The arrow
 * keys and the pointer move one highlight, so there is no fill for `:hover`.
 */
export function optionItem(
  { disabled, highlighted }: OptionState,
  pressed = false,
) {
  return [
    styles.item,
    controlStyles.ringInside,
    highlighted && styles.highlighted,
    pressed && !disabled && styles.pressed,
    disabled && controlStyles.disabled,
  ];
}
