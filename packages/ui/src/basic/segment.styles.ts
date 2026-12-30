import * as stylex from "@stylexjs/stylex";
import {
  color,
  layout,
  leading,
  motion,
  radius,
  space,
  surface,
  weight,
} from "../tokens.stylex";

const inset = space.s0_5;

/** A track on which a thumb lies under the chosen one of several names. */
export const segmentStyles = stylex.create({
  track: {
    "--segment-height": layout.controlHeight,
    position: "relative",
    display: "inline-flex",
    gap: inset,
    boxSizing: "border-box",
    width: "fit-content",
    minWidth: 0,
    maxWidth: "100%",
    padding: inset,
    borderRadius: radius.button,
    backgroundColor: surface.default,
  },
  small: {
    "--segment-height":
      "max(var(--control-target-min), var(--control-height-sm))",
  },
  segment: {
    position: "relative",
    display: "inline-flex",
    flexShrink: 0,
    alignItems: "center",
    justifyContent: "center",
    gap: space.s1_5,
    minWidth: 0,
    maxWidth: "100%",
    minHeight: `calc(var(--segment-height) - 2 * ${inset})`,
    // With the track's own inset the first name starts where a field's text does.
    paddingInline: `calc(${space.s3} - ${inset})`,
    borderRadius: `max(0px, calc(${radius.button} - ${inset}))`,
    color: {
      default: color.muted,
      ":hover": {
        default: null,
        "@media (hover: hover)": color.foreground,
      },
    },
    fontWeight: weight.medium,
    lineHeight: leading.snug,
    textAlign: "center",
    cursor: "var(--cursor-interactive)",
    transitionProperty: "color",
    transitionDuration: motion.color,
    transitionTimingFunction: motion.easeState,
  },
  chosen: { color: color.foreground },
  disabled: { color: color.muted, cursor: "var(--cursor-disabled)" },
  thumb: {
    borderRadius: "inherit",
    backgroundColor: surface.segment,
    boxShadow: "var(--surface-shadow)",
    // Forced colors drop the fill and shadow, and draw this outline instead.
    outline: "2px solid transparent",
    outlineOffset: -2,
  },
});
