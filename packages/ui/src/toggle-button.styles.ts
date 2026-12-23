import * as stylex from "@stylexjs/stylex";
import { controlStyles } from "./control.styles";
import { joinedButtonStyles } from "./button-group.styles";

const desktop = "@media (min-width: 48rem)";
const active = ':where(:not(:disabled, [aria-disabled="true"])):active';
const icon = ":where(*) svg";

const styles = stylex.create({
  base: {
    "@layer components": {
      "--toggle-bg": "var(--default)",
      "--toggle-hover": "var(--default-hover)",
      "--toggle-ink": "currentColor",
      "--toggle-press-scale": 0.97,
      position: "relative",
      isolation: "isolate",
      display: "inline-flex",
      height: "var(--button-size)",
      width: "fit-content",
      alignItems: "center",
      justifyContent: "center",
      gap: "0.5rem",
      borderRadius: "var(--radius-3xl)",
      paddingInline: "1rem",
      fontSize: "0.875rem",
      lineHeight: "var(--control-line-height-sm)",
      fontWeight: 500,
      whiteSpace: "nowrap",
      outline: "none",
      userSelect: "none",
      WebkitTapHighlightColor: "transparent",
      cursor: "var(--cursor-interactive)",
      transform: {
        default: "var(--toggle-rest-transform, translateZ(0))",
        [active]:
          "var(--toggle-active-transform, scale(var(--toggle-press-scale)))",
      },
      transition:
        "transform 250ms var(--ease-smooth), background-color 100ms var(--ease-out), box-shadow 100ms var(--ease-out), opacity var(--dur-fast, 100ms) var(--ease-out)",
      backgroundColor: {
        default: "var(--toggle-rest-bg, var(--toggle-bg))",
        [active]: "var(--toggle-hover)",
        "@media (hover: hover)": { ":hover": "var(--toggle-hover)" },
      },
      color: "var(--toggle-ink)",
      boxShadow: {
        ":focus-visible":
          "0 0 0 var(--ring-offset-width) var(--background), 0 0 0 calc(2px + var(--ring-offset-width)) var(--focus)",
      },
    },
  },
  icon: {
    "@layer components": {
      [icon]: {
        pointerEvents: "none",
        flexShrink: 0,
        alignSelf: "center",
        width: {
          default: "var(--toggle-glyph, 1.25rem)",
          "@media (min-width: 40rem)": "1rem",
        },
        height: {
          default: "var(--toggle-glyph, 1.25rem)",
          "@media (min-width: 40rem)": "1rem",
        },
        marginInline: "-0.125rem",
        marginBlock: {
          default: "0.125rem",
          "@media (min-width: 40rem)": "0.25rem",
        },
      },
    },
  },
  sm: {
    "@layer components": {
      "--button-size": {
        default: "2.25rem",
        [desktop]:
          "max(var(--control-target-min, 0px), var(--control-height-sm, 2rem))",
      },
      "--toggle-press-scale": 0.98,
      "--toggle-glyph": "1rem",
      paddingInline: "0.75rem",
    },
  },
  md: {
    "@layer components": {
      "--button-size": {
        default: "2.5rem",
        [desktop]:
          "max(var(--control-target-min, 0px), var(--control-height-md, 2.25rem))",
      },
    },
  },
  lg: {
    "@layer components": {
      "--button-size": {
        default: "2.75rem",
        [desktop]:
          "max(var(--control-target-min, 0px), var(--control-height-lg, 2.5rem))",
      },
      "--toggle-press-scale": 0.96,
      fontSize: "1rem",
      lineHeight: 1.5,
    },
  },
  iconOnly: {
    "@layer components": { width: "var(--button-size)", paddingInline: 0 },
  },
  fullWidth: { "@layer components": { width: "100%" } },
  ghost: {
    "@layer components": {
      "--toggle-bg": "transparent",
      "--toggle-hover": "var(--default)",
      "--toggle-ink": "var(--default-foreground)",
    },
  },
  selected: {
    "@layer components": {
      "--toggle-bg": "var(--accent-soft)",
      "--toggle-hover": "var(--accent-soft-hover)",
      "--toggle-ink": "var(--accent-soft-foreground)",
    },
  },
  pressed: {
    "@layer components": {
      "--toggle-rest-transform":
        "var(--toggle-active-transform, scale(var(--toggle-press-scale)))",
      "--toggle-rest-bg": "var(--toggle-hover)",
    },
  },
  groupedLabel: {
    "@layer components": {
      maxWidth: "100%",
      minHeight: "var(--button-size)",
      height: "auto",
      whiteSpace: "normal",
      overflowWrap: "anywhere",
    },
  },
  grouped: {
    "@layer components": {
      "--toggle-active-transform": "none",
      boxShadow: { ":focus-visible": "inset 0 0 0 2px var(--focus)" },
    },
  },
  stretch: { "@layer components": { flex: "1 1 0%" } },
});

export interface ToggleButtonVariants {
  fullWidth?: boolean;
  isIconOnly?: boolean;
  size?: "sm" | "md" | "lg";
  variant?: "default" | "ghost";
}

interface ToggleGroupLayout {
  orientation: "horizontal" | "vertical";
  isDetached?: boolean;
  fullWidth?: boolean;
}

export function toggleButtonVariants(
  { fullWidth, isIconOnly, size = "md", variant }: ToggleButtonVariants,
  { pressed, disabled }: { pressed: boolean; disabled: boolean },
  group: ToggleGroupLayout | null,
  keyboardPressed: boolean,
) {
  return stylex.props(
    styles.base,
    styles.icon,
    styles[size],
    isIconOnly && styles.iconOnly,
    fullWidth && styles.fullWidth,
    variant === "ghost" && styles.ghost,
    pressed && styles.selected,
    keyboardPressed && !disabled && styles.pressed,
    disabled && controlStyles.disabled,
    group && styles.grouped,
    group && !isIconOnly && styles.groupedLabel,
    group && !group.isDetached && joinedButtonStyles[group.orientation],
    group?.fullWidth && styles.stretch,
    controlStyles.reduceTransition,
  ).className;
}
