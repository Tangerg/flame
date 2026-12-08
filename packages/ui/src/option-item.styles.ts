import * as stylex from "@stylexjs/stylex";
import { controlStyles } from "./control.styles";
const styles = stylex.create({
  item: {
    "@layer components": {
      position: "relative",
      display: "flex",
      width: {
        default: "100%",
        ':where(*) [data-slot="label"]': "fit-content",
      },
      minHeight: "2.25rem",
      alignItems: "center",
      justifyContent: "start",
      gap: "0.75rem",
      borderRadius: "var(--radius-2xl)",
      paddingInline: "0.5rem",
      paddingBlock: "0.375rem",
      outline: "none",
      WebkitTapHighlightColor: "transparent",
      cursor: "var(--cursor-interactive)",
      transition:
        "transform 250ms var(--ease-out-quart), box-shadow 150ms var(--ease-out)",
      pointerEvents: {
        ':where(*) [data-slot="label"]': "none",
        ':where(*) [data-slot="description"]': "none",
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
      boxShadow: {
        ":focus-visible":
          "0 0 0 var(--ring-offset-width) var(--background), 0 0 0 calc(2px + var(--ring-offset-width)) var(--focus)",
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
      minHeight:
        "max(var(--control-target-min, 0px), var(--menu-row-height, 2.25rem))",
      borderRadius:
        "max(0px, calc(var(--dropdown-radius, var(--radius-2xl)) - var(--dropdown-inset, 0px)))",
      willChange: {
        ":active": "transform",
      },
      paddingInlineStart: {
        ':has([data-slot="menu-item-indicator"])': "1.75rem",
      },
      paddingInlineEnd: {
        ':has([data-slot="submenu-indicator"])': "1.75rem",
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
  dangerLabel: {
    "@layer components": {
      color: {
        ':where(*) [data-slot="label"]': "var(--danger)",
      },
    },
  },
  danger: {
    "@layer components": {
      color: "var(--danger)",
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
  submenuIndicator: {
    "@layer components": {
      insetInlineEnd: "0.5rem",
      color: "var(--muted)",
      width: {
        ":where(*) svg": "0.875rem",
      },
      height: {
        ":where(*) svg": "0.875rem",
      },
    },
  },
  checkmark: {
    "@layer components": {
      width: "0.625rem",
      height: "0.625rem",
    },
  },
  listCheckmark: {
    "@layer components": {
      transition: "stroke-dashoffset 250ms linear",
    },
  },
  leavingCheckmark: {
    "@layer components": {
      transition: "stroke-dashoffset 300ms cubic-bezier(0.4, 0, 0.2, 1)",
    },
  },
  menuCheckmark: {
    "@layer components": {
      transition: "stroke-dashoffset 100ms linear",
    },
  },
  dot: {
    "@layer components": {
      width: "0.5rem",
      height: "0.5rem",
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
        danger && styles.dangerLabel,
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
    checkmark: (selected: boolean) =>
      stylex.props(
        styles.checkmark,
        selected ? styles.listCheckmark : styles.leavingCheckmark,
        controlStyles.reduceTransition,
      ).className,
  };
}
export function menuItemVariants({ variant }: OptionItemVariants = {}) {
  const danger = variant === "danger";
  return {
    item: (state: ItemState, pressed: boolean) =>
      stylex.props(
        styles.item,
        styles.menuItem,
        danger && styles.dangerLabel,
        state.highlighted && styles.highlighted,
        pressed && !state.disabled && styles.pressed,
        state.disabled && controlStyles.disabled,
        controlStyles.reduceTransition,
      ).className,
    indicator: () =>
      stylex.props(
        styles.indicator,
        styles.menuIndicator,
        danger && styles.danger,
        controlStyles.reduceTransition,
      ).className,
    submenuIndicator: () =>
      stylex.props(
        styles.indicator,
        styles.submenuIndicator,
        controlStyles.reduceTransition,
      ).className,
    checkmark: (selected: boolean, multiple: boolean) =>
      stylex.props(
        styles.checkmark,
        selected ? styles.menuCheckmark : multiple && styles.leavingCheckmark,
        controlStyles.reduceTransition,
      ).className,
    dot: (selected: boolean, multiple: boolean) =>
      stylex.props(
        styles.dot,
        multiple && styles.animatedDot,
        selected && styles.visibleDot,
        controlStyles.reduceTransition,
      ).className,
  };
}
