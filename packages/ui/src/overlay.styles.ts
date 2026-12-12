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
      boxShadow: "var(--menu-shadow, var(--overlay-shadow))",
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

const exit = stylex.keyframes({
  from: { opacity: 1, transform: "translate3d(0, 0, 0) scale(1)" },
  to: { opacity: 0, transform: "translate3d(0, 0, 0) scale(0.95)" },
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
const enter90 = stylex.keyframes({
  from: {
    opacity: 0,
    transform: "translate3d(0, 0, 0) scale(0.9)",
  },
});
const enter90Y = stylex.keyframes({
  from: {
    opacity: 0,
    transform: "translate3d(0, 0.25rem, 0) scale(0.9)",
  },
});
const enter90Ny = stylex.keyframes({
  from: {
    opacity: 0,
    transform: "translate3d(0, -0.25rem, 0) scale(0.9)",
  },
});
const enter90X = stylex.keyframes({
  from: {
    opacity: 0,
    transform: "translate3d(0.25rem, 0, 0) scale(0.9)",
  },
});
const enter90Nx = stylex.keyframes({
  from: {
    opacity: 0,
    transform: "translate3d(-0.25rem, 0, 0) scale(0.9)",
  },
});
const enter95 = stylex.keyframes({
  from: {
    opacity: 0,
    transform: "translate3d(0, 0, 0) scale(0.95)",
  },
});
const enter95Y = stylex.keyframes({
  from: {
    opacity: 0,
    transform: "translate3d(0, 0.25rem, 0) scale(0.95)",
  },
});
const enter95Ny = stylex.keyframes({
  from: {
    opacity: 0,
    transform: "translate3d(0, -0.25rem, 0) scale(0.95)",
  },
});
const enter95X = stylex.keyframes({
  from: {
    opacity: 0,
    transform: "translate3d(0.25rem, 0, 0) scale(0.95)",
  },
});
const enter95Nx = stylex.keyframes({
  from: {
    opacity: 0,
    transform: "translate3d(-0.25rem, 0, 0) scale(0.95)",
  },
});
const enter105 = stylex.keyframes({
  from: {
    opacity: 0,
    transform: "translate3d(0, 0, 0) scale(1.05)",
  },
});
const enter105Y = stylex.keyframes({
  from: {
    opacity: 0,
    transform: "translate3d(0, 0.25rem, 0) scale(1.05)",
  },
});
const enter105Ny = stylex.keyframes({
  from: {
    opacity: 0,
    transform: "translate3d(0, -0.25rem, 0) scale(1.05)",
  },
});
const enter100Y = stylex.keyframes({
  from: {
    opacity: 0,
    transform: "translate3d(0, 0.25rem, 0) scale(1)",
  },
});
const enter100Ny = stylex.keyframes({
  from: {
    opacity: 0,
    transform: "translate3d(0, -0.25rem, 0) scale(1)",
  },
});
const enter100 = stylex.keyframes({
  from: {
    opacity: 0,
    transform: "translate3d(0, 0, 0) scale(1)",
  },
});

const styles = stylex.create({
  exit: {
    "@layer components": {
      animationName: {
        default: exit,
        ':is([data-motion="off"], [data-motion="off"] *, [data-reduce-motion="true"], [data-reduce-motion="true"] *)':
          "none",
        "@media (prefers-reduced-motion: reduce)": "none",
      },
      animationDuration: "100ms",
      animationTimingFunction: "var(--ease-smooth)",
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
      animationDuration: "150ms",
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
      animationDuration: "100ms",
      animationTimingFunction: "var(--ease-out)",
    },
  },
  enter90: {
    "@layer components": {
      animationName: {
        default: enter90,
        ':is([data-motion="off"], [data-motion="off"] *, [data-reduce-motion="true"], [data-reduce-motion="true"] *)':
          "none",
        "@media (prefers-reduced-motion: reduce)": "none",
      },
      animationDuration: "150ms",
      animationTimingFunction: "ease",
    },
  },
  enter90Y: {
    "@layer components": {
      animationName: {
        default: enter90Y,
        ':is([data-motion="off"], [data-motion="off"] *, [data-reduce-motion="true"], [data-reduce-motion="true"] *)':
          "none",
        "@media (prefers-reduced-motion: reduce)": "none",
      },
      animationDuration: "150ms",
      animationTimingFunction: "ease",
    },
  },
  enter90Ny: {
    "@layer components": {
      animationName: {
        default: enter90Ny,
        ':is([data-motion="off"], [data-motion="off"] *, [data-reduce-motion="true"], [data-reduce-motion="true"] *)':
          "none",
        "@media (prefers-reduced-motion: reduce)": "none",
      },
      animationDuration: "150ms",
      animationTimingFunction: "ease",
    },
  },
  enter90X: {
    "@layer components": {
      animationName: {
        default: enter90X,
        ':is([data-motion="off"], [data-motion="off"] *, [data-reduce-motion="true"], [data-reduce-motion="true"] *)':
          "none",
        "@media (prefers-reduced-motion: reduce)": "none",
      },
      animationDuration: "150ms",
      animationTimingFunction: "ease",
    },
  },
  enter90Nx: {
    "@layer components": {
      animationName: {
        default: enter90Nx,
        ':is([data-motion="off"], [data-motion="off"] *, [data-reduce-motion="true"], [data-reduce-motion="true"] *)':
          "none",
        "@media (prefers-reduced-motion: reduce)": "none",
      },
      animationDuration: "150ms",
      animationTimingFunction: "ease",
    },
  },
  enter95: {
    "@layer components": {
      animationName: {
        default: enter95,
        ':is([data-motion="off"], [data-motion="off"] *, [data-reduce-motion="true"], [data-reduce-motion="true"] *)':
          "none",
        "@media (prefers-reduced-motion: reduce)": "none",
      },
      animationDuration: "150ms",
      animationTimingFunction: "ease",
    },
  },
  enter95Y: {
    "@layer components": {
      animationName: {
        default: enter95Y,
        ':is([data-motion="off"], [data-motion="off"] *, [data-reduce-motion="true"], [data-reduce-motion="true"] *)':
          "none",
        "@media (prefers-reduced-motion: reduce)": "none",
      },
      animationDuration: "150ms",
      animationTimingFunction: "ease",
    },
  },
  enter95Ny: {
    "@layer components": {
      animationName: {
        default: enter95Ny,
        ':is([data-motion="off"], [data-motion="off"] *, [data-reduce-motion="true"], [data-reduce-motion="true"] *)':
          "none",
        "@media (prefers-reduced-motion: reduce)": "none",
      },
      animationDuration: "150ms",
      animationTimingFunction: "ease",
    },
  },
  enter95X: {
    "@layer components": {
      animationName: {
        default: enter95X,
        ':is([data-motion="off"], [data-motion="off"] *, [data-reduce-motion="true"], [data-reduce-motion="true"] *)':
          "none",
        "@media (prefers-reduced-motion: reduce)": "none",
      },
      animationDuration: "150ms",
      animationTimingFunction: "ease",
    },
  },
  enter95Nx: {
    "@layer components": {
      animationName: {
        default: enter95Nx,
        ':is([data-motion="off"], [data-motion="off"] *, [data-reduce-motion="true"], [data-reduce-motion="true"] *)':
          "none",
        "@media (prefers-reduced-motion: reduce)": "none",
      },
      animationDuration: "150ms",
      animationTimingFunction: "ease",
    },
  },
  enter105: {
    "@layer components": {
      animationName: {
        default: enter105,
        ':is([data-motion="off"], [data-motion="off"] *, [data-reduce-motion="true"], [data-reduce-motion="true"] *)':
          "none",
        "@media (prefers-reduced-motion: reduce)": "none",
      },
      animationDuration: "250ms",
      animationTimingFunction: "var(--ease-out-quad)",
    },
  },
  enter105Y: {
    "@layer components": {
      animationName: {
        default: enter105Y,
        ':is([data-motion="off"], [data-motion="off"] *, [data-reduce-motion="true"], [data-reduce-motion="true"] *)':
          "none",
        "@media (prefers-reduced-motion: reduce)": "none",
      },
      animationDuration: "250ms",
      animationTimingFunction: "var(--ease-out-quad)",
    },
  },
  enter105Ny: {
    "@layer components": {
      animationName: {
        default: enter105Ny,
        ':is([data-motion="off"], [data-motion="off"] *, [data-reduce-motion="true"], [data-reduce-motion="true"] *)':
          "none",
        "@media (prefers-reduced-motion: reduce)": "none",
      },
      animationDuration: "250ms",
      animationTimingFunction: "var(--ease-out-quad)",
    },
  },
  enter100Y: {
    "@layer components": {
      animationName: {
        default: enter100Y,
        ':is([data-motion="off"], [data-motion="off"] *, [data-reduce-motion="true"], [data-reduce-motion="true"] *)':
          "none",
        "@media (prefers-reduced-motion: reduce)": "none",
      },
      animationDuration: "250ms",
      animationTimingFunction: "var(--ease-out-quad)",
    },
  },
  enter100Ny: {
    "@layer components": {
      animationName: {
        default: enter100Ny,
        ':is([data-motion="off"], [data-motion="off"] *, [data-reduce-motion="true"], [data-reduce-motion="true"] *)':
          "none",
        "@media (prefers-reduced-motion: reduce)": "none",
      },
      animationDuration: "250ms",
      animationTimingFunction: "var(--ease-out-quad)",
    },
  },
  enter100: {
    "@layer components": {
      animationName: {
        default: enter100,
        ':is([data-motion="off"], [data-motion="off"] *, [data-reduce-motion="true"], [data-reduce-motion="true"] *)':
          "none",
        "@media (prefers-reduced-motion: reduce)": "none",
      },
      animationDuration: "250ms",
      animationTimingFunction: "var(--ease-out-quad)",
    },
  },
  dialogAuto: {
    "@layer components": {
      animationName: {
        default: enter105Y,
        "@media (min-width: 40rem)": enter105,
        ':is([data-motion="off"], [data-motion="off"] *, [data-reduce-motion="true"], [data-reduce-motion="true"] *)':
          "none",
        "@media (prefers-reduced-motion: reduce)": "none",
      },
      animationDuration: "250ms",
      animationTimingFunction: "var(--ease-out-quad)",
    },
  },
  fullDialogAuto: {
    "@layer components": {
      animationName: {
        default: enter100Y,
        "@media (min-width: 40rem)": enter100,
        ':is([data-motion="off"], [data-motion="off"] *, [data-reduce-motion="true"], [data-reduce-motion="true"] *)':
          "none",
        "@media (prefers-reduced-motion: reduce)": "none",
      },
      animationDuration: "250ms",
      animationTimingFunction: "var(--ease-out-quad)",
    },
  },
});

const floating = {
  90: {
    center: styles.enter90,
    top: styles.enter90Y,
    bottom: styles.enter90Ny,
    left: styles.enter90X,
    right: styles.enter90Nx,
  },
  95: {
    center: styles.enter95,
    top: styles.enter95Y,
    bottom: styles.enter95Ny,
    left: styles.enter95X,
    right: styles.enter95Nx,
  },
};

function overlayEntry(scale: 90 | 95, side: string) {
  const positions = floating[scale];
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
      return positions.center;
  }
}

export interface OverlayState {
  open: boolean;
  side: string;
  instant?: string;
  transitionStatus?: "starting" | "ending" | "idle";
}

export function overlayMotion(
  state: OverlayState | undefined,
  scale: 90 | 95,
  animateExit: boolean,
) {
  if (state?.transitionStatus === "ending") {
    return [controlStyles.inert, animateExit && styles.exit];
  }
  return state?.open && overlayEntry(scale, state.side);
}

const dialogEntry = {
  auto: styles.dialogAuto,
  top: styles.enter105Ny,
  center: styles.enter105,
  bottom: styles.enter105Y,
};
const fullDialogEntry = {
  auto: styles.fullDialogAuto,
  top: styles.enter100Ny,
  center: styles.enter100,
  bottom: styles.enter100Y,
};

export type DialogPlacement = keyof typeof dialogEntry;
export const backdropMotion = { enter: styles.fadeIn, exit: styles.fadeOut };

export function dialogMotion(placement: DialogPlacement, full: boolean) {
  return (full ? fullDialogEntry : dialogEntry)[placement];
}

const arrowPositions = stylex.create({
  top: { "@layer components": { "--overlay-arrow-top": "100%" } },
  bottom: {
    "@layer components": {
      "--overlay-arrow-bottom": "100%",
      "--overlay-arrow-rotation": "180deg",
    },
  },
  left: {
    "@layer components": {
      "--overlay-arrow-left": "100%",
      "--overlay-arrow-rotation": "-90deg",
    },
  },
  right: {
    "@layer components": {
      "--overlay-arrow-right": "100%",
      "--overlay-arrow-rotation": "90deg",
    },
  },
});

export function overlayArrowPlacement(side?: string) {
  switch (side) {
    case "top":
      return arrowPositions.top;
    case "bottom":
      return arrowPositions.bottom;
    case "left":
    case "inline-start":
      return arrowPositions.left;
    case "right":
    case "inline-end":
      return arrowPositions.right;
    default:
      return undefined;
  }
}
