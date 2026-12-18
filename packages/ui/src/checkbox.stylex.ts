import * as stylex from "@stylexjs/stylex";
import { controlStyles } from "./control.styles";
export const checkbox = stylex.defineMarker();
// Focus reaches the control by descent; an ancestor `:has()` restyles the page on every insertion.
export const checkboxFocus = stylex.defineMarker();
const styles = stylex.create({
  root: {
    "@layer components": {
      display: "flex",
      flexDirection: "column",
      alignItems: "start",
      gap: "0.25rem",
      outline: "none",
      WebkitTapHighlightColor: "transparent",
      cursor: {
        default: "var(--cursor-interactive)",
        ':where(*) > :is([data-slot="description"], [data-slot="field-error"])':
          "default",
      },
      width: {
        ':where(*) > :is([data-slot="description"], [data-slot="field-error"])':
          "100%",
      },
      minWidth: {
        ':where(*) > :is([data-slot="description"], [data-slot="field-error"])': 0,
      },
      paddingInlineStart: {
        ':where(*) > :is([data-slot="description"], [data-slot="field-error"])':
          "1.75rem",
      },
      fontSize: {
        ':where(*) > :is([data-slot="description"], [data-slot="field-error"])':
          "0.75rem",
      },
      textWrap: {
        ':where(*) > :is([data-slot="description"], [data-slot="field-error"])':
          "wrap",
      },
      overflowWrap: {
        ':where(*) > :is([data-slot="description"], [data-slot="field-error"])':
          "break-word",
      },
      color: {
        ':where(*) > :is([data-slot="description"], [data-slot="field-error"])':
          "var(--muted)",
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
      "--checkbox-fill": "var(--field-background, var(--default))",
      "--checkbox-shadow": "var(--field-shadow)",
      "--checkbox-mark": "var(--accent)",
      "--checkbox-mark-hover": "var(--accent-hover)",
      position: {
        default: "relative",
        "::before": "absolute",
      },
      display: "inline-flex",
      width: "1rem",
      height: "1rem",
      flexShrink: 0,
      alignItems: "center",
      justifyContent: "center",
      overflow: "hidden",
      borderRadius: {
        default: "calc(var(--radius) * 0.75)",
        "::before": "calc(var(--radius) * 0.75)",
      },
      borderStyle: "solid",
      borderWidth: "var(--field-border-width, var(--border-width))",
      borderColor: {
        default: "var(--field-border)",
        [stylex.when.ancestor(":hover", checkbox)]: "var(--field-border-hover)",
      },
      backgroundColor: {
        default: "var(--checkbox-fill)",
        "::before": {
          default: "var(--checkbox-mark)",
          [stylex.when.ancestor(":hover", checkbox)]:
            "var(--checkbox-mark-hover)",
        },
      },
      boxShadow: {
        default: "var(--checkbox-shadow)",
        [stylex.when.ancestor(":focus-visible", checkboxFocus)]:
          "0 0 0 var(--ring-offset-width) var(--background), 0 0 0 calc(2px + var(--ring-offset-width)) var(--focus), var(--checkbox-shadow)",
      },
      outline: "none",
      cursor: "var(--cursor-interactive)",
      WebkitTapHighlightColor: "transparent",
      "--checkbox-mark-transition": {
        default:
          "scale 100ms linear, opacity 200ms linear, background-color 200ms var(--ease-out)",
        ':is([data-motion="off"], [data-motion="off"] *, [data-reduce-motion="true"], [data-reduce-motion="true"] *)':
          "none",
        "@media (prefers-reduced-motion: reduce)": "none",
      },
      transition: {
        default:
          "background-color 200ms var(--ease-out), border-color 200ms var(--ease-out), transform 100ms var(--ease-out)",
        "::before": "var(--checkbox-mark-transition)",
      },
      content: {
        "::before": '""',
      },
      pointerEvents: {
        "::before": "none",
      },
      inset: {
        "::before": 0,
      },
      zIndex: {
        "::before": 0,
      },
      scale: {
        "::before": 0.7,
      },
      opacity: {
        "::before": 0,
      },
    },
  },
  secondary: {
    "@layer components": {
      "--checkbox-fill": "var(--default)",
      "--checkbox-shadow": "0 0 transparent",
      "--checkbox-mark-hover": "var(--accent)",
    },
  },
  marked: {
    "@layer components": {
      borderColor: "transparent",
      color: "var(--accent-foreground)",
      opacity: {
        "::before": 1,
      },
      scale: {
        "::before": 1,
      },
    },
  },
  invalidEmpty: {
    "@layer components": {
      outline: "1px solid var(--danger)",
      boxShadow: {
        [stylex.when.ancestor(":focus-within", checkbox)]:
          "0 0 0 2px var(--danger), var(--checkbox-shadow)",
      },
    },
  },
  invalidMarked: {
    "@layer components": {
      "--checkbox-mark": "var(--danger)",
      "--checkbox-mark-hover": "var(--danger)",
      color: "var(--danger-foreground)",
    },
  },
  indicator: {
    "@layer components": {
      position: "relative",
      zIndex: 10,
      display: "flex",
      width: "0.75rem",
      height: "0.75rem",
      alignItems: "center",
      justifyContent: "center",
      transform: {
        ":where(*) svg": "translateZ(0)",
      },
    },
  },
  checkmark: {
    "@layer components": {
      width: "0.625rem",
      height: "0.625rem",
      strokeWidth: "2.5px",
      color: "var(--accent-foreground)",
      transition: "stroke-dashoffset 200ms cubic-bezier(0.4, 0, 0.2, 1)",
    },
  },
  visibleCheckmark: {
    "@layer components": {
      transition: "stroke-dashoffset 150ms linear 15ms",
    },
  },
  indeterminateMark: {
    "@layer components": {
      position: "absolute",
      width: "0.75rem",
      height: "0.75rem",
      opacity: 0,
      color: "var(--accent-foreground)",
      transition: "opacity 200ms linear",
    },
  },
  visibleIndeterminateMark: {
    "@layer components": {
      opacity: 1,
    },
  },
  invalidIcon: {
    "@layer components": {
      color: "var(--danger-foreground)",
    },
  },
});
export interface CheckboxVariants {
  variant?: "primary" | "secondary";
}
export function checkboxVariants({ variant }: CheckboxVariants = {}) {
  return {
    base: (disabled?: boolean) =>
      stylex.props(
        checkbox,
        styles.root,
        disabled && [controlStyles.disabled, styles.disabledHelp],
      ).className,
    content: () => stylex.props(styles.content, checkboxFocus).className,
    control: (checked: boolean, indeterminate?: boolean, invalid?: boolean) => {
      const marked = checked || indeterminate;
      return stylex.props(
        styles.control,
        variant === "secondary" && styles.secondary,
        marked && styles.marked,
        invalid && (marked ? styles.invalidMarked : styles.invalidEmpty),
        controlStyles.reduceTransition,
      ).className;
    },
    indicator: () => stylex.props(styles.indicator).className,
    checkmark: (visible: boolean, invalid?: boolean) =>
      stylex.props(
        styles.checkmark,
        visible && styles.visibleCheckmark,
        invalid && styles.invalidIcon,
        controlStyles.reduceTransition,
      ).className,
    indeterminateMark: (visible?: boolean, invalid?: boolean) =>
      stylex.props(
        styles.indeterminateMark,
        visible && styles.visibleIndeterminateMark,
        invalid && styles.invalidIcon,
        controlStyles.reduceTransition,
      ).className,
  };
}
