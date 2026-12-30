import type { Slider } from "@base-ui/react/slider";
import * as stylex from "@stylexjs/stylex";
import { controlStyles } from "../control.styles";
import { color, type } from "../tokens.stylex";
import { thumbPress } from "./thumb-press.stylex";

const motionOff =
  ':is([data-motion="off"], [data-motion="off"] *, [data-reduce-motion="true"], [data-reduce-motion="true"] *)';

const styles = stylex.create({
  root: { "@layer components": { width: "100%" } },
  rootWithValue: {
    "@layer components": {
      display: "grid",
      gridTemplateColumns: "minmax(0,1fr) minmax(3ch,auto)",
      alignItems: "center",
      gap: "0.75rem",
    },
  },
  value: {
    color: color.muted,
    fontVariantNumeric: "tabular-nums",
    textAlign: "end",
  },
  // The borders give the thumb room at each end of the bar: filled where the
  // range starts, open where it stops.
  control: {
    "@layer components": {
      position: "relative",
      height: "1.25rem",
      width: "100%",
      borderRadius: "var(--radius-xl)",
      backgroundColor: "var(--default)",
      borderInlineWidth: "0.75rem",
      borderInlineStyle: "solid",
      borderInlineStartColor: {
        default: "var(--accent)",
        "@media (forced-colors: active)": "Highlight",
      },
      borderInlineEndColor: {
        default: "transparent",
        "@media (forced-colors: active)": "Canvas",
      },
      outline: {
        "@media (forced-colors: active)": {
          default: "1px solid CanvasText",
          ":focus-within": "var(--focus-ring)",
        },
      },
      outlineOffset: {
        "@media (forced-colors: active)": { ":focus-within": 2 },
      },
    },
  },
  track: {
    "@layer components": {
      position: "relative",
      height: "100%",
      width: "100%",
    },
  },
  fill: {
    "@layer components": {
      position: "absolute",
      height: "100%",
      backgroundColor: {
        default: "var(--accent)",
        "@media (forced-colors: active)": "Highlight",
      },
      pointerEvents: "none",
    },
  },
  thumb: {
    "@layer components": {
      position: "absolute",
      zIndex: { default: 2, ":has(:focus-visible)": 10 },
      top: "50%",
      width: "1.75rem",
      height: "100%",
      display: "flex",
      alignItems: "center",
      justifyContent: "center",
      cursor: "grab",
      borderRadius: "var(--radius-xl)",
      backgroundColor: "var(--accent)",
      WebkitTapHighlightColor: "transparent",
      boxShadow: {
        ":has(:focus-visible)":
          "0 0 0 var(--ring-offset-width) var(--background), 0 0 0 calc(2px + var(--ring-offset-width)) var(--focus)",
      },
      transition:
        "background-color 250ms var(--ease-smooth), transform 250ms var(--ease-out), box-shadow 150ms var(--ease-out)",
      "--slider-thumb-transition": {
        default: thumbPress.transition,
        [motionOff]: "none",
        "@media (prefers-reduced-motion: reduce)": "none",
      },
      "::after": {
        content: '""',
        position: "relative",
        zIndex: 10,
        width: "1.5rem",
        height: "1rem",
        borderRadius: "var(--radius)",
        backgroundColor: "var(--control-thumb, var(--accent-foreground))",
        color: "#000",
        boxShadow: "var(--field-shadow)",
        outline: { "@media (forced-colors: active)": "2px solid ButtonText" },
        outlineOffset: { "@media (forced-colors: active)": -2 },
        transition: "var(--slider-thumb-transition)",
        scale: "var(--slider-thumb-scale, 1)",
      },
    },
  },
  dragging: {
    "@layer components": {
      cursor: "grabbing",
      "--slider-thumb-scale": {
        default: thumbPress.scale,
        [motionOff]: 1,
        "@media (prefers-reduced-motion: reduce)": 1,
      },
    },
  },
  disabledThumb: { "@layer components": { cursor: "default" } },
});

export const sliderClasses = {
  root: ({ disabled }: Slider.Root.State, showsValue: boolean) =>
    stylex.props(
      styles.root,
      showsValue && styles.rootWithValue,
      disabled && controlStyles.disabled,
    ).className,
  value: stylex.props(styles.value, type.uiMd).className,
  control: stylex.props(styles.control).className,
  track: stylex.props(styles.track).className,
  fill: stylex.props(styles.fill).className,
  thumb: ({ disabled, dragging }: Slider.Thumb.State) =>
    stylex.props(
      styles.thumb,
      dragging && styles.dragging,
      disabled && styles.disabledThumb,
      controlStyles.reduceTransition,
    ).className,
};
