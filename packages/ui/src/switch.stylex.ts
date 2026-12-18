import * as stylex from "@stylexjs/stylex";
import { controlStyles } from "./control.styles";
import { thumbPress } from "./thumb-press.stylex";

const operableContent =
  '[data-slot="switch-content"]:not(:disabled, [data-disabled], [aria-disabled="true"], [aria-readonly="true"])';

export const toggle = stylex.defineMarker();
export const toggleFocus = stylex.defineMarker();
const styles = stylex.create({
  root: {
    "@layer components": {
      display: "flex",
      flexDirection: "column",
      alignItems: "start",
      gap: "0.25rem",
      "--switch-thumb-scale": {
        default: 1,
        [`:has(> ${operableContent}:active)`]: thumbPress.scale,
      },
      cursor: {
        default: "var(--cursor-interactive)",
        ':where(*) > :is([data-slot="description"], [data-slot="field-error"])':
          "default",
      },
      WebkitTapHighlightColor: "transparent",
      width: {
        ':where(*) > :is([data-slot="description"], [data-slot="field-error"])':
          "100%",
      },
      minWidth: {
        ':where(*) > :is([data-slot="description"], [data-slot="field-error"])': 0,
      },
      paddingInlineStart: {
        ':where(*) > :is([data-slot="description"], [data-slot="field-error"])':
          "calc(var(--switch-width) + 0.75rem)",
      },
      userSelect: {
        ':where(*) > :is([data-slot="description"], [data-slot="field-error"])':
          "none",
      },
      margin: {
        ':where(*) > [data-slot="field-error"]': 0,
      },
      paddingBlock: {
        ':where(*) > [data-slot="field-error"]': 0,
      },
      paddingInlineEnd: {
        ':where(*) > [data-slot="field-error"]': 0,
      },
      fontSize: {
        ':where(*) > [data-slot="field-error"]': "0.75rem",
      },
      color: {
        ':where(*) > [data-slot="field-error"]': "var(--muted)",
      },
    },
  },
  pressed: {
    "@layer components": {
      "--switch-thumb-scale": {
        default: 1,
        [`:has(> ${operableContent})`]: thumbPress.scale,
      },
    },
  },
  sm: {
    "@layer components": {
      "--switch-width": "2rem",
      "--switch-height": "1rem",
      "--switch-thumb-width": "1.03125rem",
      "--switch-edge": "var(--radius)",
      "--switch-thumb-radius": "calc(var(--radius) * 0.75)",
    },
  },
  md: {
    "@layer components": {
      "--switch-width": "2.5rem",
      "--switch-height": "1.25rem",
      "--switch-thumb-width": "1.375rem",
      "--switch-edge": "calc(var(--radius) * 1.5)",
      "--switch-thumb-radius": "var(--radius)",
    },
  },
  lg: {
    "@layer components": {
      "--switch-width": "3rem",
      "--switch-height": "1.5rem",
      "--switch-thumb-width": "1.71875rem",
      "--switch-edge": "calc(var(--radius) * 1.5)",
      "--switch-thumb-radius": "calc(var(--radius) * 1.5)",
    },
  },
  content: {
    "@layer components": {
      position: "relative",
      display: "inline-flex",
      cursor: "inherit",
      alignItems: "center",
      gap: "0.75rem",
      fontSize: "0.875rem",
      lineHeight: "var(--control-line-height-sm)",
      fontWeight: 500,
      color: "var(--foreground)",
      outline: "none",
      userSelect: "none",
      WebkitTapHighlightColor: "transparent",
    },
  },
  control: {
    "@layer components": {
      "--switch-fill": "var(--default)",
      "--switch-fill-hover":
        "color-mix(in oklab, var(--default), transparent 20%)",
      position: "relative",
      display: "flex",
      flexShrink: 0,
      alignItems: "center",
      overflow: "hidden",
      borderRadius: "var(--switch-edge)",
      width: "var(--switch-width)",
      height: "var(--switch-height)",
      backgroundColor: {
        default: "var(--switch-fill)",
        [stylex.when.ancestor(":hover", toggle)]: "var(--switch-fill-hover)",
        [stylex.when.ancestor(":active", toggle)]: "var(--switch-fill-hover)",
      },
      boxShadow: {
        [stylex.when.ancestor(":focus-visible", toggleFocus)]:
          "0 0 0 var(--ring-offset-width) var(--background), 0 0 0 calc(2px + var(--ring-offset-width)) var(--focus)",
      },
      transition:
        "background-color 250ms ease, box-shadow 150ms var(--ease-out)",
    },
  },
  checkedControl: {
    "@layer components": {
      "--switch-fill": "var(--accent)",
      "--switch-fill-hover": "var(--accent-hover)",
    },
  },
  thumb: {
    "@layer components": {
      position: "relative",
      display: "flex",
      marginInlineStart: "0.125rem",
      insetInlineStart: 0,
      width: "var(--switch-thumb-width)",
      height: "calc(var(--switch-height) - 0.25rem)",
      backgroundColor: "#fff",
      color: "#000",
      borderRadius: "var(--switch-thumb-radius)",
      boxShadow: "var(--field-shadow)",
      transform: "translateZ(0)",
      scale: {
        default: "var(--switch-thumb-scale)",
        ':is([data-motion="off"], [data-motion="off"] *, [data-reduce-motion="true"], [data-reduce-motion="true"] *)': 1,
        "@media (prefers-reduced-motion: reduce)": 1,
      },
      transition: `inset-inline-start 300ms var(--ease-out-fluid), background-color 200ms var(--ease-out), ${thumbPress.transition}`,
    },
  },
  checkedThumb: {
    "@layer components": {
      insetInlineStart: "calc(100% - var(--switch-thumb-width) - 0.25rem)",
      backgroundColor: "var(--control-thumb, var(--accent-foreground))",
      color: "var(--accent)",
      boxShadow:
        "0 0 5px rgb(0 0 0 / 0.02), 0 2px 10px rgb(0 0 0 / 0.06), 0 0 1px rgb(0 0 0 / 0.3)",
    },
  },
  disabledHelp: {
    "@layer components": {
      ':where(*) :is([data-slot="label"], [data-slot="description"], [data-slot="field-error"])':
        {
          opacity: "var(--disabled-opacity)",
          cursor: "var(--cursor-disabled)",
          pointerEvents: "none",
        },
    },
  },
  disabledThumb: {
    "@layer components": {
      backgroundColor:
        "color-mix(in oklab, var(--default-foreground) 20%, transparent)",
    },
  },
  disabledCheckedThumb: {
    "@layer components": {
      opacity: 0.4,
    },
  },
  icon: {
    "@layer components": {
      display: "flex",
      width: "100%",
      height: "100%",
      alignItems: "center",
      justifyContent: "center",
    },
  },
});
export interface SwitchVariants {
  size?: "sm" | "md" | "lg";
}
export function switchVariants({ size = "md" }: SwitchVariants = {}) {
  return {
    base: (disabled?: boolean, pressed?: boolean) =>
      stylex.props(
        toggle,
        styles.root,
        styles[size],
        pressed && styles.pressed,
        disabled && [controlStyles.disabled, styles.disabledHelp],
      ).className,
    content: () => stylex.props(styles.content, toggleFocus).className,
    control: (checked: boolean) =>
      stylex.props(
        styles.control,
        checked && styles.checkedControl,
        controlStyles.reduceTransition,
      ).className,
    thumb: (checked: boolean, disabled?: boolean) =>
      stylex.props(
        styles.thumb,
        checked && styles.checkedThumb,
        disabled && styles.disabledThumb,
        disabled && checked && styles.disabledCheckedThumb,
        controlStyles.reduceTransition,
      ).className,
    icon: () => stylex.props(styles.icon).className,
  };
}
