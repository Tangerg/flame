import * as stylex from "@stylexjs/stylex";
import {
  overlayArrowPlacement,
  overlayMotion,
  type OverlayState,
} from "./overlay.styles";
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
      overflow: "clip",
      padding: "0.25rem",
      marginInlineStart: {
        ':where(*) [data-slot="separator"]': "3%",
      },
    },
  },
  popover: {
    "@layer components": {
      transformOrigin: "var(--transform-origin)",
      scrollPaddingBlock: "0.25rem",
      scrollbarWidth: "var(--scrollbar-width)",
      scrollbarColor: "var(--scrollbar-color)",
      scrollbarGutter: "var(--scrollbar-gutter)",
      overflowY: "auto",
      overscrollBehavior: "contain",
      backgroundColor: "var(--overlay)",
      padding: {
        default: 0,
        ':where(*) [data-slot="dropdown-menu"]': "0.375rem",
      },
      fontSize: ".875rem",
      lineHeight: "var(--control-line-height-sm)",
      minWidth: "min(13.75rem, 100%, calc(100svw - 2rem))",
      maxWidth: "min(100%, calc(100svw - 2rem))",
      borderRadius: "min(32px, calc(var(--radius-2xl) + 0.25rem * 1.5))",
      boxShadow: "var(--overlay-shadow)",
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
  root: {
    "@layer components": {
      display: "flex",
      flexDirection: "column",
      gap: "0.25rem",
    },
  },
  trigger: {
    "@layer components": {
      display: "inline-block",
      outlineStyle: {
        default: "none",
        ":focus-visible": "none",
      },
      transition:
        "transform 250ms var(--ease-out-quart), background-color 150ms var(--ease-smooth), box-shadow 150ms var(--ease-out)",
      transform: {
        default: "translateZ(0)",
        ":active": "scale(0.97)",
      },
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
      opacity: {
        ":disabled": "var(--disabled-opacity)",
        ':is([aria-disabled="true"])': "var(--disabled-opacity)",
      },
      pointerEvents: {
        ":disabled": "none",
        ':is([aria-disabled="true"])': "none",
        ":is([data-pending])": "none",
      },
    },
  },
});
export function dropdownVariants() {
  return {
    menu: () => stylex.props(styles.menu).className,
    popover: (state?: OverlayState) =>
      stylex.props(
        styles.popover,
        overlayArrowPlacement(state?.side),
        overlayMotion(state, 90, true),
      ).className,
    root: () => stylex.props(styles.root).className,
    trigger: () => stylex.props(styles.trigger).className,
  };
}
