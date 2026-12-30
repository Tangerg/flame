import * as stylex from "@stylexjs/stylex";
import { checkmarkClass, controlStyles } from "../control.styles";
/** One choice in a popup list, whether a menu or a select owns it. */
export const optionItemStyles = stylex.create({
  item: {
    "@layer components": {
      position: "relative",
      display: "flex",
      width: "100%",
      minHeight: "var(--option-popup-row-height, 2.25rem)",
      alignItems: "center",
      justifyContent: "start",
      gap: "0.75rem",
      borderRadius:
        "max(0px, calc(var(--option-popup-radius, var(--radius-2xl)) - var(--option-popup-inset, 0px)))",
      paddingInline: "0.5rem",
      paddingBlock: "0.375rem",
      outline: { default: "none", ":focus-visible": "var(--focus-ring)" },
      outlineOffset: "var(--focus-inset-offset)",
      WebkitTapHighlightColor: "transparent",
      cursor: "var(--cursor-interactive)",
      transition: "transform var(--dur-fast, 150ms) var(--ease-out-quart)",
      userSelect: "none",
      flexShrink: { ":where(*) > svg": 0 },
      transform: {
        ':where(:not(:disabled, [data-disabled], [aria-disabled="true"])):active':
          "scale(0.98)",
      },
      backgroundColor: {
        "@media (hover: hover)": { ":hover": "var(--default)" },
      },
    },
  },
  highlighted: { "@layer components": { backgroundColor: "var(--default)" } },
  pressed: { "@layer components": { transform: "scale(0.98)" } },
});

const styles = stylex.create({
  menuItem: {
    "@layer components": {
      willChange: { ":active": "transform" },
      paddingInlineStart: {
        ':has([data-slot="menu-item-indicator"]:not([data-placement="end"]))':
          "1.75rem",
      },
      paddingInlineEnd: {
        ':has([data-slot="submenu-indicator"], [data-slot="menu-item-indicator"][data-placement="end"])':
          "1.75rem",
      },
      // A label here names one choice in a list; it does not head a field.
      ':where(*) [data-slot="label"]': {
        width: "fit-content",
        minWidth: 0,
        maxWidth: "100%",
        fontWeight: 400,
        overflowWrap: "break-word",
        pointerEvents: "none",
      },
      ':where(*) [data-slot="description"]': {
        textWrap: "wrap",
        pointerEvents: "none",
      },
      ':where(*) > :has([data-slot="label"])': { minWidth: 0 },
    },
  },
  danger: {
    "@layer components": {
      color: {
        default: "var(--danger-soft-foreground)",
        ':where(*) [data-slot="label"]': "var(--danger-soft-foreground)",
      },
    },
  },
  indicator: {
    "@layer components": {
      position: "absolute",
      top: "50%",
      display: "flex",
      width: "1rem",
      height: "1rem",
      flexShrink: 0,
      translate: "0 -50%",
      alignItems: "center",
      justifyContent: "center",
      color: "var(--muted)",
      transition: "color 250ms",
    },
  },
  startIndicator: { "@layer components": { insetInlineStart: "0.5rem" } },
  endIndicator: { "@layer components": { insetInlineEnd: "0.5rem" } },
  shortcut: { "@layer components": { marginInlineStart: "auto" } },
  dot: {
    "@layer components": {
      width: "0.4375rem",
      height: "0.4375rem",
      backgroundColor: "currentColor",
      borderRadius: "50%",
      scale: 0.7,
      opacity: 0,
    },
  },
  animatedDot: {
    "@layer components": {
      transition:
        "scale 250ms cubic-bezier(0.4, 0, 0.2, 1), opacity 250ms cubic-bezier(0.4, 0, 0.2, 1)",
    },
  },
  visibleDot: { "@layer components": { scale: 1, opacity: 1 } },
});

export interface OptionItemVariants {
  variant?: "default" | "danger";
}

export function menuItemVariants({ variant }: OptionItemVariants = {}) {
  const danger = variant === "danger";
  return {
    item: (
      { disabled, highlighted }: { disabled: boolean; highlighted: boolean },
      pressed: boolean,
    ) =>
      stylex.props(
        optionItemStyles.item,
        styles.menuItem,
        danger && styles.danger,
        highlighted && optionItemStyles.highlighted,
        pressed && !disabled && optionItemStyles.pressed,
        disabled && controlStyles.disabled,
        controlStyles.reduceTransition,
      ).className,
    indicator: (placement: "start" | "end" = "start") =>
      stylex.props(
        styles.indicator,
        placement === "end" ? styles.endIndicator : styles.startIndicator,
        danger && styles.danger,
        controlStyles.reduceTransition,
      ).className,
    submenuIndicator: () =>
      stylex.props(
        styles.indicator,
        styles.endIndicator,
        controlStyles.reduceTransition,
      ).className,
    shortcut: () => stylex.props(styles.shortcut).className,
    checkmark: checkmarkClass,
    dot: (selected: boolean, multiple: boolean) =>
      stylex.props(
        styles.dot,
        multiple && styles.animatedDot,
        selected && styles.visibleDot,
        controlStyles.reduceTransition,
      ).className,
  };
}
