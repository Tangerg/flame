import * as stylex from "@stylexjs/stylex";
import { color, fontSize, motion, weight } from "./tokens.stylex";

// An open popup inserts focus guards around its trigger; they do not take its place in the row.
const first = ":nth-child(1 of :not([data-base-ui-focus-guard]))";
const last = ":nth-last-child(1 of :not([data-base-ui-focus-guard]))";

export const controlStyles = stylex.create({
  // The document draws the focus ring. A control with a shape of its own keeps it outside where
  // a pane turns the rings of its rows inwards.
  ringOutside: {
    "@layer components": {
      outlineOffset: { ":focus-visible": "var(--focus-ring-offset)" },
      scrollMarginInline: {
        ":focus-visible": "calc(var(--focus-ring-offset) + 2px)",
      },
    },
  },
  ringInside: {
    "@layer components": {
      outlineOffset: { ":focus-visible": "var(--focus-inset-offset)" },
    },
  },
  // For what marks the focus itself.
  ringless: {
    "@layer components": {
      outline: {
        ":focus-visible": {
          default: "none",
          "@media (forced-colors: active)": "var(--focus-ring)",
        },
      },
    },
  },
  // Takes the press of all that is around it, up to what is positioned, and rings all of that.
  cover: {
    "@layer components": {
      outline: "none",
      "::after": {
        content: '""',
        position: "absolute",
        inset: 0,
        borderRadius: "inherit",
        outlineOffset: "var(--focus-inset-offset)",
      },
      ":focus-visible::after": { outline: "var(--focus-ring)" },
    },
  },
  // The words of a control beside it.
  label: {
    "@layer components": {
      color: color.foreground,
      fontSize: fontSize.uiMd,
      fontWeight: weight.medium,
      lineHeight: "var(--control-line-height-sm)",
    },
  },
  // What is said below the name of a control or of an option.
  description: {
    "@layer components": {
      color: color.muted,
      fontSize: fontSize.uiXs,
      lineHeight: "var(--control-line-height-xs)",
      overflowWrap: "break-word",
    },
  },
  disabled: {
    "@layer components": {
      opacity: "var(--disabled-opacity)",
      cursor: "var(--cursor-disabled)",
      pointerEvents: "none",
      // The control dims as a whole, so its parts must not dim again.
      ":where(*) *": { "--disabled-opacity": 1 },
    },
  },
  inert: { "@layer components": { pointerEvents: "none" } },
  // In a row that asks for it, the label of a borderless control at either end keeps the edge
  // of the text, and only its fill reaches past it.
  hangingGhost: {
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
  checkmark: {
    "@layer components": {
      clipPath: "inset(0 100% 0 0)",
      transitionProperty: "clip-path",
      transitionDuration: motion.color,
      transitionTimingFunction: motion.easeOut,
    },
  },
  checked: {
    "@layer components": {
      clipPath: "inset(0)",
      transitionDuration: motion.fast,
    },
  },
});
