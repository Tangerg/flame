import * as stylex from "@stylexjs/stylex";
import { controlStyles } from "./control.styles";
import {
  overlayArrowPlacement,
  overlayMotion,
  type OverlayState,
} from "./overlay.styles";
const styles = stylex.create({
  base: {
    "@layer components": {
      maxWidth: "20rem",
      transformOrigin: "var(--transform-origin)",
      backgroundColor: "var(--overlay)",
      padding: "0.5rem",
      fontSize: ".75rem",
      lineHeight: "var(--control-line-height-xs)",
      overflowWrap: "anywhere",
      borderRadius: "min(32px, var(--radius-xl))",
      boxShadow: "var(--overlay-shadow)",
      stroke: {
        ':where(*) [data-slot="overlay-arrow"]': "var(--border)",
        "@supports (color: color-mix(in lab, red, red))": {
          ':where(*) [data-slot="overlay-arrow"]':
            "color-mix(in oklab, var(--border) 40%, transparent)",
        },
      },
      fill: {
        ':where(*) [data-slot="overlay-arrow"]': "var(--overlay)",
      },
      rotate: {
        ':where(*) [data-slot="overlay-arrow"]':
          "var(--overlay-arrow-rotation, none)",
      },
      display: {
        ':where(*) [data-slot="tooltip-arrow"]': "flex",
      },
      width: {
        ':where(*) [data-slot="tooltip-arrow"]': "0.75rem",
      },
      height: {
        ':where(*) [data-slot="tooltip-arrow"]': "0.75rem",
      },
      top: {
        ':where(*) [data-slot="tooltip-arrow"]':
          "var(--overlay-arrow-top, auto)",
      },
      bottom: {
        ':where(*) [data-slot="tooltip-arrow"]':
          "var(--overlay-arrow-bottom, auto)",
      },
      left: {
        ':where(*) [data-slot="tooltip-arrow"]':
          "var(--overlay-arrow-left, auto)",
      },
      right: {
        ':where(*) [data-slot="tooltip-arrow"]':
          "var(--overlay-arrow-right, auto)",
      },
    },
  },
  trigger: {
    "@layer components": {
      display: "inline-block",
      transition:
        "color 150ms var(--ease-smooth), background-color 150ms var(--ease-smooth), box-shadow 150ms var(--ease-out)",
      transitionProperty: {
        ':is([data-reduce-motion="true"], [data-reduce-motion="true"] *)':
          "none",
        "@media (prefers-reduced-motion: reduce)": {
          ':not(:is([data-reduce-motion="true"], [data-reduce-motion="true"] *))':
            "none",
        },
      },
      boxShadow: {
        ":focus-visible":
          "0 0 0 var(--ring-offset-width) var(--background), 0 0 0 calc(2px + var(--ring-offset-width)) var(--focus)",
      },
      outlineStyle: {
        ":focus-visible": "none",
      },
    },
  },
});
export function tooltipVariants() {
  return {
    base: (state?: OverlayState) =>
      stylex.props(
        styles.base,
        overlayArrowPlacement(state?.side),
        overlayMotion(state, 90, true),
        state?.instant === "focus" && controlStyles.inert,
      ).className,
    trigger: () => stylex.props(styles.trigger).className,
  };
}
