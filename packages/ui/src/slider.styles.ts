import * as stylex from "@stylexjs/stylex";
import type { Slider } from "@base-ui/react/slider";
import { controlStyles } from "./control.styles";
import { thumbPress } from "./thumb-press.stylex";

const motionOff =
  ':is([data-motion="off"], [data-motion="off"] *, [data-reduce-motion="true"], [data-reduce-motion="true"] *)';

const styles = stylex.create({
  root: {
    "@layer components": {
      display: "grid",
      width: "100%",
      gap: "0.25rem",
      gridTemplateAreas: '"label output" "track track"',
      gridTemplateColumns: "1fr auto",
      ':where(*) [data-slot="label"]': {
        width: "fit-content",
        fontSize: "0.875rem",
        lineHeight: "var(--control-line-height-sm)",
        fontWeight: 500,
        gridArea: "label",
      },
    },
  },
  vertical: {
    "@layer components": {
      height: "100%",
      gap: "0.5rem",
      gridTemplateAreas: '"output" "track" "label"',
      gridTemplateRows: "auto 1fr auto",
      gridTemplateColumns: "1fr",
      ':where(*) [data-slot="label"]': { textAlign: "center" },
    },
  },
  output: {
    "@layer components": {
      fontSize: "0.875rem",
      lineHeight: "var(--control-line-height-sm)",
      fontWeight: 500,
      fontVariantNumeric: "tabular-nums",
      gridArea: "output",
    },
  },
  verticalOutput: { "@layer components": { textAlign: "center" } },
  track: {
    "@layer components": {
      position: "relative",
      borderRadius: "var(--radius-xl)",
      backgroundColor: "var(--default)",
      gridArea: "track",
    },
  },
  horizontalTrack: {
    "@layer components": {
      height: "1.25rem",
      width: "100%",
      borderInlineWidth: "0.75rem",
      borderInlineStyle: "solid",
      borderInlineStartColor: {
        default: "transparent",
        ":is([data-fill-start])": "var(--accent)",
      },
      borderInlineEndColor: {
        default: "transparent",
        ":is([data-fill-end])": "var(--accent)",
      },
    },
  },
  verticalTrack: {
    "@layer components": {
      height: "100%",
      width: "1.25rem",
      borderBlockWidth: "0.75rem",
      borderBlockStyle: "solid",
      borderBlockEndColor: {
        default: "transparent",
        ":is([data-fill-start])": "var(--accent)",
      },
      borderBlockStartColor: {
        default: "transparent",
        ":is([data-fill-end])": "var(--accent)",
      },
      justifySelf: "center",
    },
  },
  fill: {
    "@layer components": {
      position: "absolute",
      backgroundColor: "var(--accent)",
      pointerEvents: "none",
    },
  },
  fullWidth: { "@layer components": { width: "100%" } },
  fullHeight: { "@layer components": { height: "100%" } },
  thumb: {
    "@layer components": {
      position: "absolute",
      zIndex: { default: 2, ":has(:focus-visible)": 10 },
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
        borderRadius: "var(--radius)",
        backgroundColor: "var(--control-thumb, var(--accent-foreground))",
        color: "#000",
        boxShadow: "var(--field-shadow)",
        width: "var(--slider-thumb-width)",
        height: "var(--slider-thumb-height)",
        transition: "var(--slider-thumb-transition)",
        scale: "var(--slider-thumb-scale, 1)",
      },
    },
  },
  horizontalThumb: {
    "@layer components": {
      top: "50%",
      width: "1.75rem",
      height: "100%",
      "--slider-thumb-width": "1.5rem",
      "--slider-thumb-height": "1rem",
    },
  },
  verticalThumb: {
    "@layer components": {
      left: "50%",
      width: "100%",
      height: "1.75rem",
      "--slider-thumb-width": "1rem",
      "--slider-thumb-height": "1.5rem",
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

type Orientation = Pick<Slider.Root.State, "orientation">;

export const sliderClasses = {
  root: ({ orientation, disabled }: Slider.Root.State) =>
    stylex.props(
      styles.root,
      orientation === "vertical" && styles.vertical,
      disabled && controlStyles.disabled,
    ).className,
  output: ({ orientation }: Orientation) =>
    stylex.props(
      styles.output,
      orientation === "vertical" && styles.verticalOutput,
    ).className,
  track: ({ orientation }: Orientation) =>
    stylex.props(
      styles.track,
      orientation === "vertical"
        ? styles.verticalTrack
        : styles.horizontalTrack,
    ).className,
  fill: ({ orientation }: Orientation) =>
    stylex.props(
      styles.fill,
      orientation === "vertical" ? styles.fullWidth : styles.fullHeight,
    ).className,
  thumb: ({ orientation, disabled, dragging }: Slider.Thumb.State) =>
    stylex.props(
      styles.thumb,
      orientation === "vertical"
        ? styles.verticalThumb
        : styles.horizontalThumb,
      dragging && styles.dragging,
      disabled && styles.disabledThumb,
      controlStyles.reduceTransition,
    ).className,
};
