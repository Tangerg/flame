import * as stylex from "@stylexjs/stylex";
import { controlStyles } from "../control.styles";
import {
  color,
  fontSize,
  layout,
  motion,
  radius,
  room,
  space,
  surface,
  weight,
} from "../tokens.stylex";

const open = '[aria-haspopup][aria-expanded="true"]';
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
      "--button-inset": "var(--button-room)",
      "--button-fg-hover": "var(--button-fg)",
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
      color: {
        default: "var(--button-fg)",
        ":active": "var(--button-fg-hover)",
        "@media (hover: hover)": { ":hover": "var(--button-fg-hover)" },
      },
      backgroundColor: {
        default: "var(--button-bg)",
        ":active": "var(--button-bg-hover)",
        "@media (hover: hover)": { ":hover": "var(--button-bg-hover)" },
      },
      transform: { ":active": motion.press },
      transitionProperty:
        "transform, background-color, border-color, color, opacity",
      transitionDuration: `${motion.fast}, ${motion.color}, ${motion.color}, ${motion.color}, ${motion.color}`,
      transitionTimingFunction: `${motion.easeOut}, ${motion.easeState}, ${motion.easeState}, ${motion.easeState}, ${motion.easeState}`,
      [icon]: {
        marginInline: `calc(-1 * ${space.s0_5})`,
        pointerEvents: "none",
      },
      // Beside its label a glyph would look bolder than the words.
      [softIcon]: { opacity: 0.8 },
    },
  },
  xs: {
    "@layer components": {
      "--button-size": layout.controlHeightXs,
      "--button-room": space.s2_5,
      borderRadius: radius.sm,
      fontSize: fontSize.uiSm,
    },
  },
  sm: {
    "@layer components": {
      "--button-size": layout.controlHeightSm,
      "--button-room": space.s3,
    },
  },
  md: {
    "@layer components": {
      "--button-size": layout.controlHeight,
      "--button-room": space.s4,
    },
  },
  ringClose: {
    "@layer components": { outlineOffset: { ":focus-visible": 0 } },
  },
  pill: { "@layer components": { borderRadius: "var(--shape-pill)" } },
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
  fullWidth: {
    "@layer components": { width: "100%", paddingInline: 0 },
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
  // The fill that tells it from the text around it is gone in forced colours.
  edged: {
    "@layer components": {
      outline: {
        "@media (forced-colors: active)": {
          ":not(:focus-visible)": "1px solid ButtonText",
        },
      },
    },
  },
  filled: { "@layer components": { "--button-edge": "0px" } },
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
  raised: {
    "@layer components": {
      "--button-bg": surface.overlay,
      "--button-bg-hover": surface.default,
      "--button-fg": color.foreground,
      boxShadow: "var(--surface-shadow)",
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
  borderless: {
    "@layer components": {
      "--button-edge": "0px",
      "--button-bg": {
        default: "transparent",
        [open]: "var(--button-bg-hover)",
      },
      "--button-bg-hover": room.ghostFill,
      "--button-fg": room.ghostInk,
    },
  },
  // Nothing shows where it ends, so its words stand closer to what is beside it.
  ghost: {
    "@layer components": {
      "--button-inset": `calc(var(--button-room) - ${space.s1})`,
      gap: space.s1_5,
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
  // In a row that asks for it, the label of a borderless button at either end keeps the edge
  // of the text, and only its fill reaches past it.
  hanging: {
    "@layer components": {
      "--ghost-hang": "inherit",
      "--ghost-hang-end": "inherit",
      "--hang-start": {
        default: "0px",
        [first]: "calc(var(--ghost-hang) * var(--button-inset))",
      },
      "--hang-end": {
        default: "0px",
        [last]: "calc(var(--ghost-hang-end) * var(--button-inset))",
      },
      marginInlineStart: "calc(-1 * var(--hang-start))",
      marginInlineEnd: "calc(-1 * var(--hang-end))",
      maxWidth: "calc(100% + var(--hang-start) + var(--hang-end))",
    },
  },
  muted: {
    "@layer components": {
      "--button-fg": { default: color.muted, [open]: color.foreground },
      "--button-fg-hover": color.foreground,
      fontWeight: weight.regular,
    },
  },
  accent: {
    "@layer components": {
      "--button-fg": color.accentSoftForeground,
      "--button-bg-hover": surface.accentSoft,
      fontWeight: weight.regular,
    },
  },
  warning: {
    "@layer components": {
      "--button-fg": color.warningSoftForeground,
      "--button-bg-hover": surface.warningSoft,
      fontWeight: weight.regular,
    },
  },
  on: {
    "@layer components": {
      "--button-bg": surface.accentSoft,
      "--button-bg-hover": "var(--accent-soft-hover)",
      "--button-fg": color.accentSoftForeground,
      "--button-fg-hover": color.accentSoftForeground,
      borderColor: "transparent",
    },
  },
  current: {
    "@layer components": {
      "--button-bg": surface.default,
      "--button-bg-hover": surface.default,
      "--button-fg": color.foreground,
      borderColor: "transparent",
    },
  },
  pressed: {
    "@layer components": {
      transform: motion.press,
      color: "var(--button-fg-hover)",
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
      "--button-fg-hover": "var(--button-fg)",
      transform: "none",
      pointerEvents: "auto",
    },
  },
});

export interface ButtonLook {
  isIconOnly?: boolean;
  /** `xs` is for a button inside a row, a tab or a field. */
  size?: "xs" | "sm" | "md";
  /** `raised` floats over what scrolls under it. */
  variant?:
    | "primary"
    | "tertiary"
    | "raised"
    | "ghost"
    | "outline"
    | "danger"
    | "danger-soft";
  /** The ink of a borderless button that stands among other text. */
  tone?: "muted" | "accent" | "warning";
  shape?: "pill";
  /** Fills the cell it stands in, up to its edges. */
  fullWidth?: boolean;
}

/** Whether it is switched on, or stands for the place where the reader is. */
export type ButtonMark = "on" | "current";

export interface ButtonState {
  mark?: ButtonMark;
  disabled?: boolean;
  focusableWhenDisabled?: boolean;
  /** At work: it takes no press, and does not look disabled. */
  pending?: boolean;
  /** Held down with a key or a finger. */
  pressed?: boolean;
  /** Its neighbours stand too close for a focus ring outside. */
  crowded?: boolean;
  /** Shares its edges with the buttons beside it. */
  joined?: boolean;
}

/** The look of a button, for whatever element takes the press. */
export function buttonClassName(
  {
    isIconOnly,
    size = "md",
    variant = "primary",
    tone,
    shape,
    fullWidth,
  }: ButtonLook,
  {
    mark,
    disabled,
    focusableWhenDisabled,
    pending,
    pressed,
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
    size === "xs" && !crowded && styles.ringClose,
    styles[size],
    shape && styles[shape],
    isIconOnly ? styles.iconOnly : styles.wrapping,
    fullWidth && styles.fullWidth,
    isFilled ? [styles.filled, styles[fill]] : styles.borderless,
    (isFilled || mark) && styles.edged,
    variant === "ghost" && [!isIconOnly && styles.ghost, styles.hanging],
    variant === "outline" && styles.outline,
    tone && styles[tone],
    mark && styles[mark],
    pressed && !disabled && styles.pressed,
    joined && styles.joined,
    isOff && [styles.off, controlStyles.disabled],
    isOff && focusableWhenDisabled && styles.offInReach,
    pending && controlStyles.inert,
  ).className;
}
