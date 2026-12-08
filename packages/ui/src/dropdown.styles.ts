import * as stylex from "@stylexjs/stylex";
import { controlStyles } from "./control.styles";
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
      padding: "var(--dropdown-inset, 0.25rem)",
      marginInlineStart: {
        ':where(*) [data-slot="separator"]': "3%",
      },
    },
  },
  popover: {
    "@layer components": {
      "--dropdown-inset": "var(--layout-menu-inset, 0.375rem)",
      "--dropdown-radius":
        "var(--floating-panel-radius, min(32px, calc(var(--radius-2xl) + var(--dropdown-inset))))",
      transformOrigin: "var(--transform-origin)",
      scrollPaddingBlock: "var(--dropdown-inset)",
      scrollbarWidth: "var(--scrollbar-width)",
      scrollbarColor: "var(--scrollbar-color)",
      scrollbarGutter: "var(--scrollbar-gutter)",
      overflowY: "auto",
      overscrollBehavior: "contain",
      backgroundColor: "var(--overlay)",
      padding: 0,
      fontSize: ".875rem",
      lineHeight: "var(--control-line-height-sm)",
      minWidth: "min(13.75rem, 100%, calc(100svw - 2rem))",
      maxWidth: "min(100%, calc(100svw - 2rem))",
      borderRadius: "var(--dropdown-radius)",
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
        default: "var(--dropdown-trigger-transform, translateZ(0))",
        ':where(:not(:disabled, [aria-disabled="true"])):active': "scale(0.97)",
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
  triggerPressed: {
    "@layer components": { "--dropdown-trigger-transform": "scale(0.97)" },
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
    trigger: (pressed: boolean) =>
      stylex.props(
        styles.trigger,
        pressed && styles.triggerPressed,
        controlStyles.reduceTransition,
      ).className,
  };
}
