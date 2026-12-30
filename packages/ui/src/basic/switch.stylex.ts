import type { Switch } from "@base-ui/react/switch";
import * as stylex from "@stylexjs/stylex";
import { controlStyles } from "../control.styles";
import { thumbPress } from "./thumb-press.stylex";

export const toggle = stylex.defineMarker();

const appear = stylex.keyframes({ from: { opacity: 0 } });

const styles = stylex.create({
  root: {
    "@layer components": {
      "--switch-width": "2.5rem",
      "--switch-height": "1.25rem",
      "--switch-thumb-width": "1.375rem",
      "--switch-thumb-scale": {
        default: 1,
        ':not([aria-disabled="true"], [aria-readonly="true"]):active':
          thumbPress.scale,
      },
      display: "flex",
      width: "fit-content",
      flexShrink: 0,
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
  labeled: { "@layer components": { flexShrink: 1 } },
  pressed: {
    "@layer components": { "--switch-thumb-scale": thumbPress.scale },
  },
  pending: { "@layer components": { cursor: "progress" } },
  track: {
    "@layer components": {
      "--switch-fill": "var(--default)",
      "--switch-fill-hover":
        "color-mix(in oklab, var(--default), transparent 20%)",
      position: "relative",
      display: "flex",
      flexShrink: 0,
      alignItems: "center",
      overflow: "hidden",
      borderRadius: "calc(var(--radius) * 1.5)",
      outline: { "@media (forced-colors: active)": "1px solid ButtonText" },
      width: "var(--switch-width)",
      height: "var(--switch-height)",
      backgroundColor: {
        default: "var(--switch-fill)",
        [stylex.when.ancestor(":hover", toggle)]: "var(--switch-fill-hover)",
        [stylex.when.ancestor(":active", toggle)]: "var(--switch-fill-hover)",
      },
      boxShadow: {
        [stylex.when.ancestor(":focus-visible", toggle)]:
          "0 0 0 var(--ring-offset-width) var(--background), 0 0 0 calc(2px + var(--ring-offset-width)) var(--focus)",
      },
      transition:
        "background-color 250ms ease, box-shadow 150ms var(--ease-out)",
    },
  },
  checkedTrack: {
    "@layer components": {
      "--switch-fill": "var(--accent)",
      "--switch-fill-hover": "var(--accent-hover)",
    },
  },
  thumb: {
    "@layer components": {
      position: "relative",
      display: "flex",
      alignItems: "center",
      justifyContent: "center",
      marginInlineStart: "0.125rem",
      insetInlineStart: 0,
      width: "var(--switch-thumb-width)",
      outline: { "@media (forced-colors: active)": "2px solid ButtonText" },
      outlineOffset: { "@media (forced-colors: active)": -2 },
      height: "calc(var(--switch-height) - 0.25rem)",
      backgroundColor: "#fff",
      color: "#000",
      borderRadius: "var(--radius)",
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
  disabledThumb: {
    "@layer components": {
      backgroundColor:
        "color-mix(in oklab, var(--default-foreground) 20%, transparent)",
    },
  },
  disabledCheckedThumb: { "@layer components": { opacity: 0.4 } },
  // Most changes settle before anyone could read a spinner, so only a slow one shows it.
  progress: {
    width: "0.75rem",
    height: "0.75rem",
  },
  progressMark: {
    display: "inline-flex",
    animationName: appear,
    animationDuration: "150ms",
    animationDelay: "250ms",
    animationFillMode: "backwards",
  },
});

export const switchProgress = stylex.props(styles.progress);
export const switchProgressMark = stylex.props(styles.progressMark);

export const switchClasses = {
  root: (
    { disabled, readOnly }: Switch.Root.State,
    { labeled, pressed }: { labeled: boolean; pressed: boolean },
  ) =>
    stylex.props(
      toggle,
      styles.root,
      controlStyles.toggleFocus,
      labeled && styles.labeled,
      pressed && !disabled && !readOnly && styles.pressed,
      readOnly && styles.pending,
      disabled && controlStyles.disabled,
    ).className,
  track: ({ checked }: Switch.Root.State) =>
    stylex.props(
      styles.track,
      checked && styles.checkedTrack,
      controlStyles.reduceTransition,
    ).className,
  thumb: ({ checked, disabled }: Switch.Root.State) =>
    stylex.props(
      styles.thumb,
      checked && styles.checkedThumb,
      disabled &&
        (checked ? styles.disabledCheckedThumb : styles.disabledThumb),
      controlStyles.reduceTransition,
    ).className,
};
