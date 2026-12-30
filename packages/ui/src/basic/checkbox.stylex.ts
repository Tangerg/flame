import type { Checkbox } from "@base-ui/react/checkbox";
import * as stylex from "@stylexjs/stylex";
import { checkmarkClass, controlStyles } from "../control.styles";
import { edge, surface } from "../tokens.stylex";

export const checkbox = stylex.defineMarker();

const styles = stylex.create({
  root: {
    "@layer components": {
      display: "flex",
      width: "fit-content",
      alignItems: "center",
      gap: "0.75rem",
      minWidth: 0,
      fontSize: "0.875rem",
      lineHeight: "var(--control-line-height-sm)",
      fontWeight: 500,
      color: "var(--foreground)",
      cursor: "var(--cursor-interactive)",
      userSelect: "none",
      WebkitTapHighlightColor: "transparent",
    },
  },
  box: {
    "@layer components": {
      "--checkbox-mark": "var(--accent)",
      "--checkbox-mark-hover": "var(--accent-hover)",
      "--checkbox-mark-transition": {
        default:
          "scale 100ms linear, opacity 200ms linear, background-color 200ms var(--ease-out)",
        ':is([data-motion="off"], [data-motion="off"] *, [data-reduce-motion="true"], [data-reduce-motion="true"] *)':
          "none",
        "@media (prefers-reduced-motion: reduce)": "none",
      },
      position: "relative",
      display: "inline-grid",
      placeItems: "center",
      placeContent: "center",
      flexShrink: 0,
      width: "1rem",
      height: "1rem",
      overflow: "hidden",
      borderRadius: "calc(var(--radius) * 0.75)",
      borderStyle: "solid",
      borderWidth: edge.control,
      borderColor: {
        default: surface.controlEdge,
        [stylex.when.ancestor(":hover", checkbox)]: "var(--muted)",
      },
      backgroundColor: surface.canvas,
      boxShadow: {
        [stylex.when.ancestor(":focus-visible", checkbox)]:
          "0 0 0 var(--ring-offset-width) var(--background), 0 0 0 calc(2px + var(--ring-offset-width)) var(--focus)",
      },
      transition:
        "background-color 200ms var(--ease-out), border-color 200ms var(--ease-out)",
      "::before": {
        content: '""',
        position: "absolute",
        inset: 0,
        borderRadius: `calc(var(--radius) * 0.75 - ${edge.control})`,
        backgroundColor: {
          default: "var(--checkbox-mark)",
          [stylex.when.ancestor(":hover", checkbox)]:
            "var(--checkbox-mark-hover)",
        },
        scale: 0.7,
        opacity: 0,
        transition: "var(--checkbox-mark-transition)",
        pointerEvents: "none",
      },
    },
  },
  marked: {
    "@layer components": {
      borderColor: {
        default: "var(--checkbox-mark)",
        [stylex.when.ancestor(":hover", checkbox)]:
          "var(--checkbox-mark-hover)",
      },
      backgroundColor: {
        default: "var(--checkbox-mark)",
        [stylex.when.ancestor(":hover", checkbox)]:
          "var(--checkbox-mark-hover)",
      },
      color: "var(--accent-foreground)",
      "::before": { opacity: 1, scale: 1 },
    },
  },
  invalidEmpty: {
    "@layer components": {
      borderColor: "var(--danger)",
      boxShadow: {
        [stylex.when.ancestor(":focus-visible", checkbox)]:
          "0 0 0 2px var(--danger)",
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
  // Both marks share the box, so one can take over from the other.
  mark: {
    "@layer components": {
      gridArea: "1 / 1",
      position: "relative",
      transform: "translateZ(0)",
    },
  },
  partial: {
    "@layer components": {
      opacity: 0,
      transition: "opacity 100ms var(--ease-out)",
    },
  },
  shown: { "@layer components": { opacity: 1 } },
});

export const checkboxClasses = {
  root: ({ disabled }: Checkbox.Root.State) =>
    stylex.props(
      checkbox,
      styles.root,
      controlStyles.toggleFocus,
      disabled && controlStyles.disabled,
    ).className,
  box: ({ checked, indeterminate, valid }: Checkbox.Root.State) => {
    const marked = checked || indeterminate;
    return stylex.props(
      styles.box,
      marked && styles.marked,
      valid === false && (marked ? styles.invalidMarked : styles.invalidEmpty),
      controlStyles.reduceTransition,
    ).className;
  },
  checkmark: (shown: boolean) =>
    [stylex.props(styles.mark).className, checkmarkClass(shown)].join(" "),
  partial: (shown: boolean) =>
    stylex.props(
      styles.mark,
      styles.partial,
      shown && styles.shown,
      controlStyles.reduceTransition,
    ).className,
};
