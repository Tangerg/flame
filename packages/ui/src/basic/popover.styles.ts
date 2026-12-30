import * as stylex from "@stylexjs/stylex";
import {
  overlayPlacement,
  overlayMotion,
  type OverlayState,
} from "../overlay.styles";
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
});
export function popoverVariants() {
  return {
    base: (state?: OverlayState) =>
      stylex.props(
        styles.base,
        overlayPlacement(state?.side),
        overlayMotion(state),
      ).className,
    dialog: () => stylex.props(styles.dialog).className,
    heading: () => stylex.props(styles.heading).className,
  };
}
