import * as stylex from "@stylexjs/stylex";
import { controlStyles } from "../control.styles";
import {
  color,
  fontSize,
  layout,
  motion,
  radius,
  space,
  surface,
  weight,
} from "../tokens.stylex";

const icon = ':where(*) svg:not([data-slot="spinner"] svg)';
const softIcon =
  ':where(*) svg:not([data-glyph="full"], [data-slot="spinner"] svg)';

// An open menu inserts focus guards among the buttons.
const first = ":nth-child(1 of :not([data-base-ui-focus-guard]))";
const last = ":nth-last-child(1 of :not([data-base-ui-focus-guard]))";
const afterFirst = ":nth-child(n + 2 of :not([data-base-ui-focus-guard]))";

const styles = stylex.create({
  base: {
    "@layer components": {
      position: "relative",
      isolation: "isolate",
      display: "inline-flex",
      alignItems: "center",
      justifyContent: "center",
      gap: space.s2,
      width: "fit-content",
      paddingInline: "var(--button-inset)",
      borderRadius: radius.button,
      fontSize: fontSize.uiMd,
      fontWeight: weight.medium,
      lineHeight: "var(--control-line-height-sm)",
      textAlign: "center",
      cursor: "var(--cursor-interactive)",
      color: "var(--button-fg)",
      backgroundColor: {
        default: "var(--button-bg)",
        ":active": "var(--button-bg-hover)",
        "@media (hover: hover)": { ":hover": "var(--button-bg-hover)" },
      },
      transform: { ":active": motion.press },
      transitionProperty: "transform, background-color, border-color, color",
      transitionDuration: `${motion.fast}, ${motion.color}, ${motion.color}, ${motion.color}`,
      transitionTimingFunction: `${motion.easeOut}, ${motion.easeState}, ${motion.easeState}, ${motion.easeState}`,
      [icon]: {
        marginInline: `calc(-1 * ${space.s0_5})`,
        pointerEvents: "none",
      },
      // Beside its label a glyph would look bolder than the words.
      [softIcon]: { opacity: 0.8 },
    },
  },
  sm: {
    "@layer components": {
      "--button-size": layout.controlHeightSm,
      "--button-inset": space.s3,
    },
  },
  md: {
    "@layer components": {
      "--button-size": layout.controlHeight,
      "--button-inset": space.s4,
    },
  },
  wrapping: {
    "@layer components": {
      maxWidth: "100%",
      minHeight: "var(--button-size)",
      // One line makes exactly this height. Wrapped lines keep the same room around them.
      paddingBlock:
        "max(0px, (var(--button-size) - 1lh) / 2 - var(--button-edge))",
      whiteSpace: "normal",
      overflowWrap: "break-word",
    },
  },
  iconOnly: {
    "@layer components": {
      "--button-inset": "calc((var(--button-size) - var(--icon-md)) / 2)",
      flexShrink: 0,
      width: "var(--button-size)",
      height: "var(--button-size)",
      paddingInline: 0,
    },
  },
  filled: {
    "@layer components": {
      "--button-edge": "0px",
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
      "--button-fg": color.accentForeground,
    },
  },
  tertiary: {
    "@layer components": {
      "--button-bg": surface.default,
      "--button-bg-hover": surface.defaultHover,
      "--button-fg": color.foreground,
    },
  },
  danger: {
    "@layer components": {
      "--button-bg": "var(--danger-solid)",
      "--button-bg-hover": "var(--danger-hover)",
      "--button-fg": "var(--danger-foreground)",
    },
  },
  "danger-soft": {
    "@layer components": {
      "--button-bg": surface.dangerSoft,
      "--button-bg-hover": "var(--danger-soft-hover)",
      "--button-fg": color.dangerSoftForeground,
    },
  },
  ghost: {
    "@layer components": {
      "--button-edge": "0px",
      "--button-bg": {
        default: "transparent",
        '[aria-haspopup][aria-expanded="true"]': "var(--button-bg-hover)",
      },
      "--button-bg-hover": surface.default,
      "--button-fg": color.foreground,
    },
  },
  outline: {
    "@layer components": {
      "--button-edge": "1px",
      "--button-bg-hover": `color-mix(in srgb, ${surface.default} 60%, transparent)`,
      borderWidth: "var(--button-edge)",
      borderStyle: "solid",
      borderColor: surface.border,
    },
  },
  selected: {
    "@layer components": {
      "--button-bg": surface.accentSoft,
      "--button-bg-hover": "var(--accent-soft-hover)",
      "--button-fg": color.accentSoftForeground,
      borderColor: "transparent",
    },
  },
  pressed: {
    "@layer components": {
      transform: motion.press,
      backgroundColor: "var(--button-bg-hover)",
    },
  },
  joined: {
    "@layer components": {
      alignSelf: "stretch",
      height: "auto",
      minHeight: "var(--button-size)",
      transform: "none",
      zIndex: { ":focus-visible": 1 },
      borderStartStartRadius: { default: 0, [first]: radius.button },
      borderEndStartRadius: { default: 0, [first]: radius.button },
      borderStartEndRadius: { default: 0, [last]: radius.button },
      borderEndEndRadius: { default: 0, [last]: radius.button },
      "::before": {
        content: { default: "none", [afterFirst]: '""' },
        position: "absolute",
        insetInlineStart: -1,
        insetBlock: "25%",
        width: 1,
        backgroundColor: "currentcolor",
        opacity: 0.15,
        pointerEvents: "none",
      },
    },
  },
  // Off for a moment, while other work ends, it does not blink.
  off: {
    "@layer components": {
      transitionProperty:
        "transform, background-color, border-color, color, opacity",
      transitionDuration: motion.fast,
      transitionDelay: "0ms, 150ms, 150ms, 150ms, 150ms",
    },
  },
  // It still answers the pointer with its hint.
  offInReach: {
    "@layer components": {
      "--button-bg-hover": "var(--button-bg)",
      transform: "none",
      pointerEvents: "auto",
    },
  },
});

export interface ButtonLook {
  isIconOnly?: boolean;
  size?: "sm" | "md";
  variant?:
    "primary" | "tertiary" | "ghost" | "outline" | "danger" | "danger-soft";
}

export interface ButtonState {
  disabled?: boolean;
  focusableWhenDisabled?: boolean;
  /** At work: it takes no press, and does not look disabled. */
  pending?: boolean;
  /** Held down with a key or a finger. */
  pressed?: boolean;
  /** Switched on. */
  selected?: boolean;
  /** Its neighbours stand too close for a focus ring outside. */
  crowded?: boolean;
  /** Shares its edges with the buttons beside it. */
  joined?: boolean;
}

/** The look of a button, for whatever element takes the press. */
export function buttonClassName(
  { isIconOnly, size = "md", variant = "primary" }: ButtonLook,
  {
    disabled,
    focusableWhenDisabled,
    pending,
    pressed,
    selected,
    crowded,
    joined,
  }: ButtonState = {},
) {
  const isOff = disabled && !pending;
  // A button that cannot be pressed must not be the loudest one.
  const fill =
    isOff && (variant === "primary" || variant === "danger")
      ? "tertiary"
      : variant;
  const isFilled = variant !== "ghost" && variant !== "outline";
  return stylex.props(
    styles.base,
    crowded || joined ? controlStyles.ringInside : controlStyles.ringOutside,
    styles[size],
    isIconOnly ? styles.iconOnly : styles.wrapping,
    isFilled ? [styles.filled, styles[fill]] : styles.ghost,
    variant === "ghost" && controlStyles.hangingGhost,
    variant === "outline" && styles.outline,
    selected && styles.selected,
    pressed && !disabled && styles.pressed,
    joined && styles.joined,
    isOff && [styles.off, controlStyles.disabled],
    isOff && focusableWhenDisabled && styles.offInReach,
    pending && controlStyles.inert,
  ).className;
}
