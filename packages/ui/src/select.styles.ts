import * as stylex from "@stylexjs/stylex";
import {
  overlayArrowPlacement,
  overlayMotion,
  type OverlayState,
} from "./overlay.styles";
import { controlStyles } from "./control.styles";
const styles = stylex.create({
  base: {
    "@layer components": {
      display: "flex",
      flexDirection: "column",
      gap: "0.25rem",
      width: {
        ':where(*) [data-slot="label"]': "fit-content",
      },
    },
  },
  clearButton: {
    "@layer components": {
      position: {
        default: "relative",
        "::after": "absolute",
      },
      isolation: "isolate",
      display: "inline-flex",
      width: {
        default: "1.25rem",
        ':where(*) [data-slot="select-clear-button-icon"]': "0.875rem",
      },
      height: {
        default: "1.25rem",
        ':where(*) [data-slot="select-clear-button-icon"]': "0.875rem",
      },
      flexShrink: 0,
      transformOrigin: "center",
      transform: {
        default: "translateZ(0)",
        ":active": "scale(0.93)",
      },
      alignItems: "center",
      justifyContent: "center",
      alignSelf: "center",
      borderRadius: "calc(var(--radius) * 1.5)",
      backgroundColor: {
        default: "transparent",
        "@media (hover: hover)": {
          ":hover": "var(--default-hover)",
        },
      },
      padding: "0.25rem",
      color: "var(--muted)",
      userSelect: "none",
      "-webkit-tap-highlight-color": "transparent",
      cursor: "var(--cursor-interactive)",
      inset: {
        "::after": "-0.125rem",
      },
      content: {
        "::after": '""',
      },
      transition: {
        ":not([data-empty])": "opacity 150ms var(--ease-smooth)",
      },
      transitionProperty: {
        ':not([data-empty]):is([data-reduce-motion="true"], [data-reduce-motion="true"] *)':
          "none",
        "@media (prefers-reduced-motion: reduce)": {
          ':not([data-empty]):not(:is([data-reduce-motion="true"], [data-reduce-motion="true"] *))':
            "none",
        },
      },
      pointerEvents: {
        ":is([data-empty])": "none",
      },
      opacity: {
        ":is([data-empty])": 0,
      },
    },
  },
  indicator: {
    "@layer components": {
      position: "absolute",
      insetBlock: 0,
      insetInlineEnd: "0.5rem",
      marginBlock: "auto",
      display: "flex",
      flexShrink: 0,
      alignItems: "center",
      justifyContent: "center",
      color: "var(--field-placeholder, var(--muted))",
      transition: "rotate 150ms cubic-bezier(0.4, 0, 0.2, 1)",
      width: {
        ':is([data-slot="select-default-indicator"])': "1rem",
      },
      height: {
        ':is([data-slot="select-default-indicator"])': "1rem",
      },
    },
  },
  popover: {
    "@layer components": {
      minWidth: "var(--anchor-width)",
      transformOrigin: "var(--transform-origin)",
      scrollPaddingBlock: "0.25rem",
      scrollbarWidth: "var(--scrollbar-width)",
      scrollbarColor: "var(--scrollbar-color)",
      scrollbarGutter: "var(--scrollbar-gutter)",
      overflowY: "auto",
      overscrollBehavior: "contain",
      backgroundColor: "var(--overlay)",
      padding: {
        default: 0,
        ':where(*) [data-slot="list-box"]': "0.375rem",
      },
      fontSize: ".875rem",
      lineHeight: "var(--control-line-height-sm)",
      borderRadius: "min(32px, calc(var(--radius-2xl) + 0.25rem * 1.5))",
      boxShadow: "var(--overlay-shadow)",
      outlineStyle: {
        ":focus-visible": "none",
        ':where(*) [data-slot="list-box"]': "none",
      },
      fill: {
        ':where(*) [data-slot="popover-overlay-arrow"]': "var(--overlay)",
      },
      rotate: {
        ':where(*) [data-slot="popover-overlay-arrow"]':
          "var(--overlay-arrow-rotation, none)",
      },
      paddingInline: {
        ':where(*) [data-slot="list-box-item"]': "0.625rem",
      },
      paddingInlineEnd: {
        ':where(*) [data-slot="list-box-item"]:has([data-slot="list-box-item-indicator"])':
          "1.75rem",
      },
      transitionProperty: {
        ':where(*) [data-slot="list-box"]:not([aria-multiselectable="true"]) [data-slot="list-box-item-indicator"]':
          "none",
        ':where(*) [data-slot="list-box"]:not([aria-multiselectable="true"]) [data-slot="list-box-item-indicator"] [data-slot="list-box-item-indicator--checkmark"]':
          "none",
      },
    },
  },
  trigger: {
    "@layer components": {
      "--select-fill": "var(--field-background, var(--default))",
      "--select-hover-fill": "var(--field-hover)",
      "--select-focus-fill": "var(--field-focus)",
      "--select-shadow": "var(--field-shadow)",
      "--select-focus-ring":
        "0 0 0 var(--ring-offset-width) var(--background), 0 0 0 calc(2px + var(--ring-offset-width)) var(--focus)",
      position: "relative",
      isolation: "isolate",
      display: "inline-flex",
      minHeight:
        "max(var(--control-target-min, 0px), var(--control-height-md, 2.25rem))",
      borderRadius: "var(--field-radius)",
      borderStyle: "solid",
      borderWidth: "var(--field-border-width, var(--border-width))",
      borderColor: {
        default: "var(--field-border)",
        "@media (hover: hover)": {
          ':hover:not(:has([data-slot="select-clear-button"]:hover))':
            "var(--field-border-hover)",
        },
        ":focus-visible": "var(--field-border-focus)",
      },
      backgroundColor: {
        default: "var(--select-fill)",
        "@media (hover: hover)": {
          ':hover:not(:has([data-slot="select-clear-button"]:hover))':
            "var(--select-hover-fill)",
        },
        ":focus-visible": "var(--select-focus-fill)",
      },
      paddingInlineStart: "0.75rem",
      paddingBlock:
        "min(0.5rem, max(0px, calc((var(--control-height-md, 2.25rem) - 1lh) / 2)))",
      paddingInlineEnd: {
        default: "0.75rem",
        ':has([data-slot="select-indicator"])': "1.75rem",
      },
      fontSize: "0.875rem",
      lineHeight: "var(--control-line-height-sm)",
      color: "var(--field-foreground, var(--foreground))",
      boxShadow: {
        default: "var(--select-shadow)",
        ":focus:not(:focus-visible)":
          "var(--select-pointer-focus-shadow, var(--select-shadow))",
        ":focus-visible": "var(--select-focus-ring), var(--select-shadow)",
      },
      outline: "none",
      userSelect: "none",
      WebkitTapHighlightColor: "transparent",
      transition:
        "background-color 150ms ease, border-color 150ms ease, box-shadow 150ms var(--ease-out)",
      cursor: "var(--cursor-interactive)",
    },
  },
  value: {
    "@layer components": {
      flex: "1 1 0%",
      textAlign: "start",
      fontSize: {
        default: "1rem",
        "@media (width >= 40rem)": ".875rem",
      },
      lineHeight: {
        default: 1.5,
        "@media (width >= 40rem)": "var(--control-line-height-sm)",
      },
      overflowWrap: "break-word",
      color: "currentcolor",
      display: {
        ':where(*) [data-slot="list-box-item-indicator"]': "none",
      },
    },
  },
  fullWidth: {
    "@layer components": {
      width: "100%",
    },
  },
  triggerFullWidth: {
    "@layer components": {
      width: "100%",
    },
  },
  triggerSecondary: {
    "@layer components": {
      "--select-fill": "var(--default)",
      "--select-hover-fill": "var(--default-hover)",
      "--select-focus-fill": "var(--default)",
      "--select-shadow": "0 0 transparent",
    },
  },
  triggerInvalid: {
    "@layer components": {
      "--select-fill": "var(--select-focus-fill)",
      "--select-focus-ring": "0 0 0 2px var(--danger)",
      "--select-pointer-focus-shadow":
        "0 0 0 2px var(--danger), var(--select-shadow)",
      outline: "1px solid var(--danger)",
    },
  },
  invalid: {
    "@layer components": {
      ':where(*) [data-slot="description"]': {
        display: "none",
      },
    },
  },
  placeholder: {
    "@layer components": {
      color: "var(--field-placeholder, var(--muted))",
    },
  },
  openIndicator: {
    "@layer components": {
      rotate: "180deg",
    },
  },
});
export interface SelectVariants {
  fullWidth?: boolean;
  variant?: "primary" | "secondary";
}
export function selectVariants({
  fullWidth,
  variant = "primary",
}: SelectVariants = {}) {
  return {
    base: (invalid?: boolean) =>
      stylex.props(
        styles.base,
        fullWidth && styles.fullWidth,
        invalid && styles.invalid,
      ).className,
    clearButton: () => stylex.props(styles.clearButton).className,
    indicator: (open?: boolean) =>
      stylex.props(
        styles.indicator,
        open && styles.openIndicator,
        controlStyles.reduceTransition,
      ).className,
    popover: (state?: OverlayState) =>
      stylex.props(
        styles.popover,
        overlayArrowPlacement(state?.side),
        overlayMotion(state, 95, true),
      ).className,
    trigger: (
      state: {
        disabled?: boolean;
        invalid?: boolean;
      } = {},
    ) =>
      stylex.props(
        styles.trigger,
        fullWidth && styles.triggerFullWidth,
        variant === "secondary" && styles.triggerSecondary,
        state.invalid && styles.triggerInvalid,
        state.disabled && controlStyles.disabled,
        controlStyles.reduceTransition,
      ).className,
    value: (placeholder?: boolean) =>
      stylex.props(styles.value, placeholder && styles.placeholder).className,
  };
}
