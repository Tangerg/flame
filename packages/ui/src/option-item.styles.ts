import * as stylex from "@stylexjs/stylex";
import { checkmarkClass, controlStyles } from "./control.styles";
const styles = stylex.create({
  item: {
    "@layer components": {
      position: "relative",
      display: "flex",
      width: {
        default: "100%",
        ':where(*) [data-slot="label"]': "fit-content",
      },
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
      pointerEvents: {
        ':where(*) [data-slot="label"]': "none",
        ':where(*) [data-slot="description"]': "none",
      },
      // A label here names one choice in a list; it does not head a field.
      fontWeight: {
        ':where(*) [data-slot="label"]': 400,
      },
      maxWidth: {
        ':where(*) [data-slot="label"]': "100%",
      },
      minWidth: {
        ':where(*) [data-slot="label"]': 0,
        ':where(*) > :has([data-slot="label"])': 0,
      },
      userSelect: {
        ':where(*) [data-slot="label"]': "none",
        ':where(*) [data-slot="description"]': "none",
      },
      overflowWrap: {
        ':where(*) [data-slot="label"]': "break-word",
      },
      textWrap: {
        ':where(*) [data-slot="description"]': "wrap",
      },
      flexShrink: {
        ":where(*) > svg": 0,
      },
      transform: {
        ':where(:not(:disabled, [data-disabled], [aria-disabled="true"])):active':
          "scale(0.98)",
      },
      backgroundColor: {
        "@media (hover: hover)": {
          ":hover": "var(--default)",
        },
      },
    },
  },
  pressed: {
    "@layer components": { transform: "scale(0.98)" },
  },
  menuItem: {
    "@layer components": {
      willChange: {
        ":active": "transform",
      },
      paddingInlineStart: {
        ':has([data-slot="menu-item-indicator"]:not([data-placement="end"]))':
          "1.75rem",
      },
      paddingInlineEnd: {
        ':has([data-slot="submenu-indicator"], [data-slot="menu-item-indicator"][data-placement="end"])':
          "1.75rem",
      },
    },
  },
  listItem: {
    "@layer components": {
      paddingInlineEnd: {
        ':has([data-slot="list-box-item-indicator"])': "1.75rem",
      },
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
  highlighted: {
    "@layer components": {
      backgroundColor: "var(--default)",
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
      transition: "color 250ms",
    },
  },
  listIndicator: {
    "@layer components": {
      insetInlineEnd: "0.5rem",
      color: "var(--default-foreground)",
    },
  },
  menuIndicator: {
    "@layer components": {
      insetInlineStart: "0.5rem",
      color: "var(--muted)",
    },
  },
  menuEndIndicator: {
    "@layer components": {
      insetInlineEnd: "0.5rem",
      color: "var(--muted)",
    },
  },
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
  visibleDot: {
    "@layer components": {
      scale: 1,
      opacity: 1,
    },
  },
});
export interface OptionItemVariants {
  variant?: "default" | "danger";
}
type ItemState = {
  disabled: boolean;
  highlighted: boolean;
};
export function listboxItemVariants({ variant }: OptionItemVariants = {}) {
  const danger = variant === "danger";
  return {
    item: (state: ItemState, pressed: boolean) =>
      stylex.props(
        styles.item,
        styles.listItem,
        danger && styles.danger,
        state.highlighted && styles.highlighted,
        pressed && !state.disabled && styles.pressed,
        state.disabled && controlStyles.disabled,
        controlStyles.reduceTransition,
      ).className,
    indicator: () =>
      stylex.props(
        styles.indicator,
        styles.listIndicator,
        danger && styles.danger,
        controlStyles.reduceTransition,
      ).className,
    checkmark: checkmarkClass,
  };
}
export function menuItemVariants({ variant }: OptionItemVariants = {}) {
  const danger = variant === "danger";
  return {
    item: (state: ItemState, pressed: boolean) =>
      stylex.props(
        styles.item,
        styles.menuItem,
        danger && styles.danger,
        state.highlighted && styles.highlighted,
        pressed && !state.disabled && styles.pressed,
        state.disabled && controlStyles.disabled,
        controlStyles.reduceTransition,
      ).className,
    indicator: (placement: "start" | "end" = "start") =>
      stylex.props(
        styles.indicator,
        placement === "end" ? styles.menuEndIndicator : styles.menuIndicator,
        danger && styles.danger,
        controlStyles.reduceTransition,
      ).className,
    submenuIndicator: () =>
      stylex.props(
        styles.indicator,
        styles.menuEndIndicator,
        controlStyles.reduceTransition,
      ).className,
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
