import * as stylex from "@stylexjs/stylex";
import { color, layout, motion, radius, space, surface } from "./tokens.stylex";

const MODAL_TOP_INSET = space.s24;
const MOTION_PROPERTIES = "opacity, scale, translate";
const MOTION_EASING = "var(--ease-out)";

const styles = stylex.create({
  face: {
    position: "relative",
    isolation: "isolate",
    overflow: "hidden",
    color: color.foreground,
    backgroundColor: surface.floating,
    boxShadow: "var(--overlay-shadow)",
    backdropFilter: "var(--floating-backdrop)",
  },
  motion: {
    transitionProperty: {
      default: MOTION_PROPERTIES,
      ':is([data-instant="dismiss"])': "none",
    },
    transitionTimingFunction: MOTION_EASING,
    transitionDuration: {
      default: motion.fast,
      ":is([data-ending-style])": motion.instant,
    },
    scale: {
      default: null,
      ":is([data-starting-style])": 0.97,
      ":is([data-ending-style])": 0.97,
    },
    translate: {
      default: null,
      ":is([data-starting-style])": "0 calc(var(--spacing) * 1)",
      ":is([data-ending-style])": "0 calc(var(--spacing) * 1)",
    },
    opacity: {
      default: null,
      ":is([data-starting-style])": 0,
      ":is([data-ending-style])": 0,
    },
  },
  panel: { borderRadius: radius.floatingPanel },

  tip: { borderRadius: radius.floatingTip },
  layer: { zIndex: "var(--layer-floating)" },
  scrim: {
    position: "fixed",
    inset: 0,
    zIndex: "var(--layer-modal)",
    backgroundColor: surface.backdrop,
  },
  fadeMotion: {
    transitionProperty: {
      default: "opacity",
      ":is([data-closed])": "none",
    },
    transitionTimingFunction: MOTION_EASING,
    transitionDuration: {
      default: motion.fast,
      ":is([data-ending-style])": motion.instant,
    },
    opacity: {
      default: null,
      ":is([data-starting-style])": 0,
      ":is([data-ending-style])": 0,
    },
  },
  // Base UI defers focus return until the closing popup unmounts.
  // An exit transition can let the next Tab restart at the document.
  focusManagedMotion: {
    transitionProperty: {
      default: MOTION_PROPERTIES,
      ":is([data-closed])": "none",
    },
    transitionTimingFunction: MOTION_EASING,
  },
  rise: { animation: motion.riseIn },
  modal: {
    position: "fixed",
    zIndex: "var(--layer-modal)",
    borderRadius: radius.floatingPanel,
    backgroundColor: surface.card,
    color: color.foreground,
    boxShadow: "var(--overlay-shadow)",
    maxHeight: "calc(100dvh - var(--layout-compact-gutter) * 2)",
    overflowY: "auto",
    overscrollBehavior: "contain",
    scrollPaddingBlock: layout.compactGutter,
  },
  modalCentred: { inset: 0, margin: "auto", height: "fit-content" },
  modalTop: {
    insetInline: 0,
    top: MODAL_TOP_INSET,
    maxHeight: `calc(100dvh - ${MODAL_TOP_INSET} - ${layout.compactGutter})`,
    marginInline: "auto",
  },
});

export const FLOATING_LAYER = [styles.layer];

export const FLOATING_PANEL = [
  styles.face,
  styles.motion,
  styles.focusManagedMotion,
  styles.panel,
];
export const FLOATING_TIP = [styles.face, styles.motion, styles.tip];

export const MODAL_SCRIM = [styles.scrim, styles.fadeMotion];

// WebKit can displace a scrolling search list when its panel moves during entry.
export const modalPanel = (place: "centred" | "top" = "centred") => [
  styles.modal,
  ...(place === "top"
    ? [styles.modalTop, styles.fadeMotion]
    : [styles.modalCentred, styles.motion, styles.focusManagedMotion]),
];
