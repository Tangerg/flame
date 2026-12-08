import * as stylex from "@stylexjs/stylex";
import {
  overlayArrowPlacement,
  overlayMotion,
  type OverlayState,
} from "./overlay.styles";
const styles = stylex.create({
  base: {
    "@layer components": {
      transformOrigin: "var(--transform-origin)",
      backgroundColor: "var(--overlay)",
      padding: 0,
      fontSize: ".875rem",
      lineHeight: "var(--control-line-height-sm)",
      borderRadius: "min(32px, var(--radius-3xl))",
      boxShadow: "var(--overlay-shadow)",
      fill: {
        ':where(*) [data-slot="popover-overlay-arrow"]': "var(--overlay)",
      },
      rotate: {
        ':where(*) [data-slot="popover-overlay-arrow"]':
          "var(--overlay-arrow-rotation, none)",
      },
      display: {
        ':where(*) [data-slot="popover-overlay-arrow-group"]': "flex",
      },
      width: {
        ':where(*) [data-slot="popover-overlay-arrow-group"]': "0.75rem",
      },
      height: {
        ':where(*) [data-slot="popover-overlay-arrow-group"]': "0.75rem",
      },
      top: {
        ':where(*) [data-slot="popover-overlay-arrow-group"]':
          "var(--overlay-arrow-top, auto)",
      },
      bottom: {
        ':where(*) [data-slot="popover-overlay-arrow-group"]':
          "var(--overlay-arrow-bottom, auto)",
      },
      left: {
        ':where(*) [data-slot="popover-overlay-arrow-group"]':
          "var(--overlay-arrow-left, auto)",
      },
      right: {
        ':where(*) [data-slot="popover-overlay-arrow-group"]':
          "var(--overlay-arrow-right, auto)",
      },
    },
  },
  dialog: {
    "@layer components": {
      padding: "1rem",
      outlineStyle: "none",
    },
  },
  heading: {
    "@layer components": {
      fontWeight: 500,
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
      cursor: {
        default: "var(--cursor-interactive)",
        ":disabled": "var(--cursor-disabled)",
        ':is([aria-disabled="true"])': "var(--cursor-disabled)",
      },
      boxShadow: {
        ":focus-visible":
          "0 0 0 var(--ring-offset-width) var(--background), 0 0 0 calc(2px + var(--ring-offset-width)) var(--focus)",
      },
      outlineStyle: {
        ":focus-visible": "none",
      },
      opacity: {
        ":disabled": "var(--disabled-opacity)",
        ':is([aria-disabled="true"])': "var(--disabled-opacity)",
      },
      pointerEvents: {
        ":disabled": "none",
        ':is([aria-disabled="true"])': "none",
      },
    },
  },
});
export function popoverVariants() {
  return {
    base: (state?: OverlayState) =>
      stylex.props(
        styles.base,
        overlayArrowPlacement(state?.side),
        overlayMotion(state, 90, false),
      ).className,
    dialog: () => stylex.props(styles.dialog).className,
    heading: () => stylex.props(styles.heading).className,
    trigger: () => stylex.props(styles.trigger).className,
  };
}
