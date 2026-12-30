import * as stylex from "@stylexjs/stylex";
import { controlStyles } from "./control.styles";

export const optionPopupStyles = stylex.create({
  surface: {
    "@layer components": {
      "--option-popup-inset": "var(--layout-menu-inset, 0.375rem)",
      "--option-popup-row-height":
        "max(var(--control-target-min, 0px), var(--menu-row-height, 2.25rem))",
      // Keep the derived row radius within half of the shortest row's height.
      "--option-popup-radius":
        "min(var(--floating-panel-radius, calc(var(--radius-2xl) + var(--option-popup-inset))), calc(var(--option-popup-inset) + var(--option-popup-row-height) / 2))",
      backgroundColor: "var(--overlay)",
      borderRadius: "var(--option-popup-radius)",
      display: "flex",
      flexDirection: "column",
      overflowY: "auto",
      overscrollBehavior: "contain",
      boxShadow: "var(--overlay-shadow)",
    },
  },
  // A descendant scrollbar is clipped by the rounded popup, including classic scrollbars.
  list: {
    "@layer components": {
      minHeight: 0,
      scrollPaddingBlock: "var(--option-popup-inset)",
      scrollbarWidth: "var(--scrollbar-width)",
      scrollbarColor: "var(--scrollbar-color)",
      scrollbarGutter: "var(--scrollbar-gutter)",
      overflowY: "auto",
      overscrollBehavior: "contain",
    },
  },
});

const enter = stylex.keyframes({
  from: {
    opacity: 0,
    transform: "var(--overlay-offset, translate(0)) scale(0.96)",
  },
});
const exit = stylex.keyframes({
  to: {
    opacity: 0,
    transform: "var(--overlay-offset, translate(0)) scale(0.96)",
  },
});
const fadeIn = stylex.keyframes({
  from: {
    opacity: 0,
  },
});
const fadeOut = stylex.keyframes({
  to: {
    opacity: 0,
  },
});
const dialogEnter = stylex.keyframes({
  from: {
    opacity: 0,
    transform: "translateY(var(--dialog-offset)) scale(var(--dialog-scale))",
  },
});
const dialogExit = stylex.keyframes({
  to: {
    opacity: 0,
    transform: "translateY(var(--dialog-offset)) scale(var(--dialog-scale))",
  },
});

const styles = stylex.create({
  enter: {
    "@layer components": {
      animationName: {
        default: enter,
        ':is([data-motion="off"], [data-motion="off"] *, [data-reduce-motion="true"], [data-reduce-motion="true"] *)':
          "none",
        "@media (prefers-reduced-motion: reduce)": "none",
      },
      animationDuration: "var(--dur-fast, 150ms)",
      animationTimingFunction: "var(--ease-out)",
    },
  },
  exit: {
    "@layer components": {
      animationName: {
        default: exit,
        ':is([data-motion="off"], [data-motion="off"] *, [data-reduce-motion="true"], [data-reduce-motion="true"] *)':
          "none",
        "@media (prefers-reduced-motion: reduce)": "none",
      },
      animationDuration: "var(--dur-color, 100ms)",
      animationTimingFunction: "var(--ease-state, ease)",
      animationFillMode: "forwards",
    },
  },
  fadeIn: {
    "@layer components": {
      animationName: {
        default: fadeIn,
        ':is([data-motion="off"], [data-motion="off"] *, [data-reduce-motion="true"], [data-reduce-motion="true"] *)':
          "none",
        "@media (prefers-reduced-motion: reduce)": "none",
      },
      animationDuration: "var(--dur-fast, 150ms)",
      animationTimingFunction: "var(--ease-out)",
    },
  },
  fadeOut: {
    "@layer components": {
      animationName: {
        default: fadeOut,
        ':is([data-motion="off"], [data-motion="off"] *, [data-reduce-motion="true"], [data-reduce-motion="true"] *)':
          "none",
        "@media (prefers-reduced-motion: reduce)": "none",
      },
      animationDuration: "var(--dur-color, 100ms)",
      animationTimingFunction: "var(--ease-state, ease)",
      animationFillMode: "forwards",
    },
  },
  dialog: {
    "@layer components": {
      "--dialog-scale": 0.98,
      "--dialog-offset": "0.25rem",
      animationName: {
        default: dialogEnter,
        ":is([data-ending-style])": dialogExit,
        ':is([data-motion="off"], [data-motion="off"] *, [data-reduce-motion="true"], [data-reduce-motion="true"] *)':
          "none",
        "@media (prefers-reduced-motion: reduce)": "none",
      },
      animationDuration: {
        default: "var(--dur-med, 200ms)",
        ":is([data-ending-style])": "var(--dur-color, 100ms)",
      },
      animationTimingFunction: {
        default: "var(--ease-out)",
        ":is([data-ending-style])": "var(--ease-state, ease)",
      },
      animationFillMode: {
        ":is([data-ending-style])": "forwards",
      },
    },
  },
  dialogFull: { "@layer components": { "--dialog-scale": 1 } },
  // WebKit can displace a scrolling list when its dialog moves during entry.
  dialogTop: {
    "@layer components": {
      animationName: {
        default: fadeIn,
        ":is([data-ending-style])": fadeOut,
        ':is([data-motion="off"], [data-motion="off"] *, [data-reduce-motion="true"], [data-reduce-motion="true"] *)':
          "none",
        "@media (prefers-reduced-motion: reduce)": "none",
      },
    },
  },
  dialogBottom: { "@layer components": { transformOrigin: "center bottom" } },
  dialogAuto: {
    "@layer components": {
      transformOrigin: { "@media (width < 40rem)": "center bottom" },
    },
  },
});

export interface OverlayState {
  open: boolean;
  side: string;
  instant?: string;
  transitionStatus?: "starting" | "ending" | "idle";
}

export function overlayMotion(state: OverlayState | undefined) {
  if (state?.transitionStatus === "ending") {
    return [controlStyles.inert, styles.exit];
  }
  return state?.open && styles.enter;
}

export type DialogPlacement = "auto" | "top" | "center" | "bottom";
export const backdropMotion = { enter: styles.fadeIn, exit: styles.fadeOut };

export function dialogMotion(placement: DialogPlacement, full: boolean) {
  return [
    styles.dialog,
    full && styles.dialogFull,
    placement === "top" && styles.dialogTop,
    placement === "bottom" && styles.dialogBottom,
    placement === "auto" && styles.dialogAuto,
  ];
}

const positions = stylex.create({
  top: {
    "@layer components": {
      "--overlay-arrow-top": "100%",
      "--overlay-offset": "translateY(0.1875rem)",
    },
  },
  bottom: {
    "@layer components": {
      "--overlay-arrow-bottom": "100%",
      "--overlay-offset": "translateY(-0.1875rem)",
      "--overlay-arrow-rotation": "180deg",
    },
  },
  left: {
    "@layer components": {
      "--overlay-arrow-left": "100%",
      "--overlay-offset": "translateX(0.1875rem)",
      "--overlay-arrow-rotation": "-90deg",
    },
  },
  right: {
    "@layer components": {
      "--overlay-arrow-right": "100%",
      "--overlay-offset": "translateX(-0.1875rem)",
      "--overlay-arrow-rotation": "90deg",
    },
  },
});

export function overlayPlacement(side?: string) {
  switch (side) {
    case "top":
      return positions.top;
    case "bottom":
      return positions.bottom;
    case "left":
    case "inline-start":
      return positions.left;
    case "right":
    case "inline-end":
      return positions.right;
    default:
      return undefined;
  }
}
