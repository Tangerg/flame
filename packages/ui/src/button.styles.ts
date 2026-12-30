import * as stylex from "@stylexjs/stylex";
import { layout } from "./tokens.stylex";
import { clsx, type ClassValue } from "clsx";
import { controlStyles } from "./control.styles";
import { joinedButtonStyles } from "./button-group.styles";
const active = ':where(:not(:disabled, [aria-disabled="true"])):active';
const icon =
  ':where(*) svg:not([data-slot="spinner"] svg, [data-slot="link-icon"] svg)';
const styles = stylex.create({
  base: {
    "@layer components": {
      position: "relative",
      isolation: "isolate",
      display: "inline-flex",
      width: "fit-content",
      alignItems: "center",
      justifyContent: "center",
      gap: "0.5rem",
      "--button-inset": "1rem",
      paddingInline: "var(--button-inset)",
      borderRadius: "var(--button-radius, var(--radius-3xl))",
      fontSize: "0.875rem",
      lineHeight: "var(--control-line-height-sm)",
      fontWeight: 500,
      textAlign: "center",
      userSelect: "none",
      WebkitTapHighlightColor: "transparent",
      cursor: "var(--cursor-interactive)",
      outline: {
        default: "none",
        "@media (forced-colors: active)": "revert-layer",
      },
      transform: {
        default: "var(--button-rest-transform, translateZ(0))",
        [active]:
          "var(--button-active-transform, scale(var(--button-press-scale, 0.97)))",
      },
      transition:
        "transform 250ms var(--ease-smooth), background-color 100ms var(--ease-out), box-shadow 100ms var(--ease-out)",
      backgroundColor: {
        default: "var(--button-rest-bg, var(--button-bg))",
        [active]: "var(--button-bg-pressed)",
        "@media (hover: hover)": {
          ":hover": "var(--button-bg-hover)",
        },
      },
      color: "var(--button-fg, currentColor)",
      willChange: {
        [active]: "transform",
      },
      [icon]: {
        pointerEvents: "none",
        flexShrink: 0,
        alignSelf: "center",
        width: "var(--control-icon-size, 1rem)",
        height: "var(--control-icon-size, 1rem)",
        marginInline: "-0.125rem",
      },
    },
  },
  sm: {
    "@layer components": {
      "--button-size":
        "max(var(--control-target-min, 0px), var(--control-height-sm, 2rem))",
      "--button-press-scale": 0.98,
      "--button-inset": "0.75rem",
      [icon]: {
        width: "1rem",
        height: "1rem",
      },
    },
  },
  md: {
    "@layer components": {
      "--button-size": layout.controlHeight,
    },
  },
  lg: {
    "@layer components": {
      "--button-size":
        "max(var(--control-target-min, 0px), var(--control-height-lg, 2.5rem))",
      "--button-press-scale": 0.96,
      fontSize: "1rem",
      lineHeight: 1.5,
    },
  },
  wrapping: {
    "@layer components": {
      maxWidth: "100%",
      minHeight: "var(--button-size)",
      // One line makes exactly this height. Wrapped lines keep the same room around them.
      paddingBlock:
        "max(0px, (var(--button-size) - 1lh) / 2 - var(--button-border, 0px))",
      whiteSpace: "normal",
      overflowWrap: "break-word",
    },
  },
  iconOnly: {
    "@layer components": {
      width: "var(--button-size)",
      height: "var(--button-size)",
      flexShrink: 0,
      paddingInline: 0,
      paddingBlock: 0,
      whiteSpace: "nowrap",
    },
  },
  fullWidth: {
    "@layer components": {
      width: "100%",
    },
  },
  filled: {
    "@layer components": {
      "--kbd-fg": "color-mix(in oklab, var(--button-fg) 75%, transparent)",
      outline: {
        "@media (forced-colors: active)": {
          ":not(:focus-visible)": "1px solid ButtonText",
        },
      },
    },
  },
  primary: {
    "@layer components": {
      "--button-bg": "var(--accent)",
      "--button-bg-hover": "var(--accent-hover)",
      "--button-bg-pressed": "var(--accent-hover)",
      "--button-fg": "var(--accent-foreground)",
    },
  },
  tertiary: {
    "@layer components": {
      "--button-bg": "var(--default)",
      "--button-bg-hover": "var(--default-hover)",
      "--button-bg-pressed": "var(--default-hover)",
      "--button-fg": "var(--default-foreground)",
    },
  },
  ghost: {
    "@layer components": {
      "--button-bg": {
        default: "transparent",
        '[aria-haspopup][aria-expanded="true"]': "var(--button-bg-hover)",
      },
      "--button-bg-hover": "var(--default)",
      "--button-bg-pressed": "var(--default)",
      "--button-fg": "var(--default-foreground)",
    },
  },
  leadingGhost: {
    "@layer components": {
      // Keep the text edge steady while the hover fill can extend into the gutter. An open
      // popup inserts focus guards before its trigger; they must not end the trigger's lead.
      marginInlineStart: {
        ":nth-child(1 of :not([data-base-ui-focus-guard]))":
          "calc(-1 * var(--ghost-hang, 0) * var(--button-inset))",
      },
      // The hung part sits outside a parent that fits its content.
      maxWidth: {
        default: "100%",
        ":nth-child(1 of :not([data-base-ui-focus-guard]))":
          "calc(100% + var(--ghost-hang, 0) * var(--button-inset))",
      },
    },
  },
  outline: {
    "@layer components": {
      "--button-bg-hover":
        "color-mix(in srgb, var(--default) 60%, transparent)",
      "--button-border": "1px",
      borderWidth: "var(--button-border)",
      borderStyle: "solid",
      borderColor: "var(--border)",
    },
  },
  danger: {
    "@layer components": {
      "--button-bg": "var(--danger-solid)",
      "--button-bg-hover": "var(--danger-hover)",
      "--button-bg-pressed": "var(--danger-hover)",
      "--button-fg": "var(--danger-foreground)",
    },
  },
  dangerSoft: {
    "@layer components": {
      "--button-bg": "var(--danger-soft)",
      "--button-bg-hover": "var(--danger-soft-hover)",
      "--button-bg-pressed": "var(--danger-soft-hover)",
      "--button-fg": "var(--danger-soft-foreground)",
    },
  },
  joinedOutlineHorizontal: {
    "@layer components": {
      borderInlineStartWidth: {
        ":is(:last-child, :not(:first-child):not(:last-child))": 0,
      },
      borderInlineEndWidth: {
        ":is(:first-child, :not(:first-child):not(:last-child))": 0,
      },
    },
  },
  joinedOutlineVertical: {
    "@layer components": {
      borderBlockStartWidth: {
        ":is(:last-child, :not(:first-child):not(:last-child))": 0,
      },
      borderBlockEndWidth: {
        ":is(:first-child, :not(:first-child):not(:last-child))": 0,
      },
    },
  },
  joined: {
    "@layer components": {
      "--button-active-transform": "none",
      zIndex: {
        ":focus-visible": 10,
      },
    },
  },
  off: {
    "@layer components": {
      // Off for a moment, while other work ends, it does not blink.
      transition:
        "transform 250ms var(--ease-smooth), background-color 150ms 150ms var(--ease-out), color 150ms 150ms var(--ease-out), opacity 150ms 150ms var(--ease-out)",
    },
  },
  // It still answers the pointer with its hint.
  offInReach: {
    "@layer components": {
      "--button-bg-hover": "var(--button-bg)",
      pointerEvents: "auto",
    },
  },
  pendingLabel: {
    "@layer components": { opacity: 0 },
  },
  pendingSpinner: {
    "@layer components": { position: "absolute", inset: 0, margin: "auto" },
  },
  pressed: {
    "@layer components": {
      "--button-rest-transform":
        "var(--button-active-transform, scale(var(--button-press-scale, 0.97)))",
      "--button-rest-bg": "var(--button-bg-pressed)",
      willChange: "transform",
    },
  },
});
export const pendingLabel = stylex.props(styles.pendingLabel);
export const pendingSpinner = stylex.props(styles.pendingSpinner);

export interface ButtonVariants {
  fullWidth?: boolean;
  isIconOnly?: boolean;
  size?: "sm" | "md" | "lg";
  variant?:
    "primary" | "tertiary" | "ghost" | "outline" | "danger" | "danger-soft";
}
export function buttonClassName(
  { fullWidth, isIconOnly, size = "md", variant = "primary" }: ButtonVariants,
  {
    disabled,
    focusableWhenDisabled,
    pending,
    pressed,
    orientation,
  }: {
    disabled?: boolean;
    focusableWhenDisabled?: boolean;
    pending?: boolean;
    pressed?: boolean;
    orientation?: "horizontal" | "vertical";
  } = {},
) {
  const isOff = disabled && !pending;
  // A button that cannot be pressed must not be the loudest one.
  const fill =
    isOff && (variant === "primary" || variant === "danger")
      ? "tertiary"
      : variant;
  return stylex.props(
    styles.base,
    controlStyles.buttonFocus,
    variant !== "ghost" && variant !== "outline" && styles.filled,
    styles[size],
    isIconOnly ? styles.iconOnly : styles.wrapping,
    fullWidth && styles.fullWidth,
    fill === "danger-soft"
      ? styles.dangerSoft
      : fill === "outline"
        ? styles.ghost
        : styles[fill],
    variant === "ghost" && !isIconOnly && !fullWidth && styles.leadingGhost,
    variant === "outline" && styles.outline,
    pressed && styles.pressed,
    isOff && styles.off,
    orientation && styles.joined,
    orientation && joinedButtonStyles[orientation],
    variant === "outline" &&
      orientation === "horizontal" &&
      styles.joinedOutlineHorizontal,
    variant === "outline" &&
      orientation === "vertical" &&
      styles.joinedOutlineVertical,
    controlStyles.reduceTransition,
    isOff && controlStyles.disabled,
    isOff && focusableWhenDisabled && styles.offInReach,
    pending && controlStyles.inert,
  ).className;
}
export function buttonVariants({
  class: customClass,
  className,
  ...options
}: ButtonVariants & {
  class?: ClassValue;
  className?: ClassValue;
} = {}) {
  return clsx(buttonClassName(options), customClass, className);
}
