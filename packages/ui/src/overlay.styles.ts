import * as stylex from "@stylexjs/stylex";
import { controlStyles } from "./control.styles";
import { fontSize, layout, motion, radius, surface } from "./tokens.stylex";

export const optionPopupStyles = stylex.create({
  surface: {
    "@layer components": {
      backgroundColor: surface.overlay,
      borderRadius: radius.floatingPanel,
      display: "flex",
      flexDirection: "column",
      overflowY: "auto",
      overscrollBehavior: "contain",
      transformOrigin: "var(--transform-origin)",
      boxShadow: "var(--overlay-shadow)",
      outline: "none",
      fontSize: fontSize.uiMd,
      lineHeight: "var(--control-line-height-sm)",
    },
  },
  // A descendant scrollbar is clipped by the rounded popup, including classic scrollbars.
  list: {
    "@layer components": {
      minHeight: 0,
      scrollPaddingBlock: layout.menuInset,
      overflowY: "auto",
      overscrollBehavior: "contain",
    },
  },
});

const enter = stylex.keyframes({
  from: { opacity: 0, transform: "var(--overlay-offset) scale(0.96)" },
});
const exit = stylex.keyframes({
  to: { opacity: 0, transform: "var(--overlay-offset) scale(0.96)" },
});
const fadeIn = stylex.keyframes({ from: { opacity: 0 } });
const fadeOut = stylex.keyframes({ to: { opacity: 0 } });
const dialogEnter = stylex.keyframes({
  from: {
    opacity: 0,
    transform: "translateY(4px) scale(var(--dialog-scale))",
  },
});
const dialogExit = stylex.keyframes({
  to: { opacity: 0, transform: "translateY(4px) scale(var(--dialog-scale))" },
});

const ENDING = ":is([data-ending-style])";

const styles = stylex.create({
  enter: {
    "@layer components": {
      animationName: enter,
      animationDuration: motion.fast,
      animationTimingFunction: motion.easeOut,
    },
  },
  exit: {
    "@layer components": {
      animationName: exit,
      animationDuration: motion.color,
      animationTimingFunction: motion.easeState,
      animationFillMode: "forwards",
    },
  },
  fadeIn: { "@layer components": { animationName: fadeIn } },
  fadeOut: { "@layer components": { animationName: fadeOut } },
  dialog: {
    "@layer components": {
      "--dialog-scale": 0.98,
      animationName: { default: dialogEnter, [ENDING]: dialogExit },
      animationDuration: { default: motion.med, [ENDING]: motion.color },
      animationTimingFunction: {
        default: motion.easeOut,
        [ENDING]: motion.easeState,
      },
      animationFillMode: { [ENDING]: "forwards" },
      transformOrigin: { "@media (width < 40rem)": "center bottom" },
    },
  },
  dialogFull: { "@layer components": { "--dialog-scale": 1 } },
  // WebKit can displace a scrolling list when its dialog moves during entry.
  dialogTop: {
    "@layer components": {
      animationName: { default: fadeIn, [ENDING]: fadeOut },
    },
  },
});

// A popup comes from its anchor.
const approach = stylex.create({
  top: { "@layer components": { "--overlay-offset": "translateY(3px)" } },
  bottom: { "@layer components": { "--overlay-offset": "translateY(-3px)" } },
  left: { "@layer components": { "--overlay-offset": "translateX(3px)" } },
  right: { "@layer components": { "--overlay-offset": "translateX(-3px)" } },
});
const SIDES = {
  top: approach.top,
  bottom: approach.bottom,
  left: approach.left,
  right: approach.right,
  "inline-start": approach.left,
  "inline-end": approach.right,
  // It lies over its anchor.
  none: null,
};

export interface OverlayState {
  open: boolean;
  side: keyof typeof SIDES;
  instant?: string;
  transitionStatus?: "starting" | "ending" | "idle";
}

export function overlayMotion({ open, side, transitionStatus }: OverlayState) {
  if (transitionStatus === "ending") {
    return [controlStyles.inert, SIDES[side], styles.exit];
  }
  return open && [SIDES[side], styles.enter];
}

export function backdropMotion(state: {
  open: boolean;
  transitionStatus?: string;
}) {
  if (state.transitionStatus === "ending") return [styles.exit, styles.fadeOut];
  return state.open && [styles.enter, styles.fadeIn];
}

export function dialogMotion(placement: "auto" | "top", full: boolean) {
  return [
    styles.dialog,
    full && styles.dialogFull,
    placement === "top" && styles.dialogTop,
  ];
}
