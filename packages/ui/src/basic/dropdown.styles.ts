import * as stylex from "@stylexjs/stylex";
import {
  optionPopupStyles,
  overlayPlacement,
  overlayMotion,
  type OverlayState,
} from "../overlay.styles";
const styles = stylex.create({
  menu: {
    "@layer components": {
      position: "relative",
      display: "flex",
      width: {
        default: "100%",
        ':where(*) [data-slot="separator"]': "94%",
      },
      flexDirection: "column",
      gap: "0.125rem",
      padding: "var(--option-popup-inset, 0.25rem)",
      marginInlineStart: {
        ':where(*) [data-slot="separator"]': "3%",
      },
    },
  },
  popover: {
    "@layer components": {
      transformOrigin: "var(--transform-origin)",
      padding: 0,
      fontSize: ".875rem",
      lineHeight: "var(--control-line-height-sm)",
      minWidth: "min(13.75rem, 100%, calc(100svw - 2rem))",
      maxWidth: "min(100%, calc(100svw - 2rem))",
      outlineStyle: {
        ":focus-visible": "none",
        ':where(*) [data-slot="dropdown-menu"]': "none",
      },
      fill: {
        ':where(*) [data-slot="popover-overlay-arrow"]': "var(--overlay)",
      },
      rotate: {
        ':where(*) [data-slot="popover-overlay-arrow"]':
          "var(--overlay-arrow-rotation, none)",
      },
      paddingInline: {
        ':where(*) [data-slot="menu-item"]': "0.625rem",
      },
    },
  },
});
export function dropdownVariants() {
  return {
    menu: () => stylex.props(styles.menu, optionPopupStyles.list).className,
    popover: (state?: OverlayState) =>
      stylex.props(
        optionPopupStyles.surface,
        styles.popover,
        overlayPlacement(state?.side),
        overlayMotion(state),
      ).className,
  };
}
