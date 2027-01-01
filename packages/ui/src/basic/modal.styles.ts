import * as stylex from "@stylexjs/stylex";
import { OVERLAY_SURFACE } from "../control-surface";
import {
  backdropMotion,
  dialogMotion,
  type OverlayState,
} from "./overlay.styles";
import {
  color,
  fontSize,
  layout,
  radius,
  space,
  weight,
} from "../tokens.stylex";

const WIDE = "@media (width >= 40rem)";

const styles = stylex.create({
  backdrop: {
    "@layer components": {
      position: "fixed",
      inset: 0,
      zIndex: "var(--layer-overlay)",
      display: "flex",
      alignItems: "center",
      justifyContent: "center",
      height: "var(--visual-viewport-height)",
      width: "100%",
      backgroundColor: "var(--backdrop)",
    },
  },
  container: {
    "@layer components": {
      display: "flex",
      flexDirection: "column",
      alignItems: "center",
      height: "var(--visual-viewport-height)",
      width: { default: "100%", [WIDE]: "fit-content" },
      minWidth: 0,
      flex: "1 1 0%",
      padding: { default: space.s4, [WIDE]: space.s10 },
      pointerEvents: "none",
    },
  },
  containerFull: { "@layer components": { padding: 0 } },
  // The room above gives way once the dialog needs all of the height.
  containerHeld: {
    "@layer components": {
      "::before": { content: "", flex: "0 1 var(--modal-room)" },
    },
  },
  dialog: {
    "@layer components": {
      position: "relative",
      display: "flex",
      flexDirection: "column",
      width: "100%",
      maxHeight: "100%",
      minHeight: 0,
      overflow: "clip",
      padding: space.s6,
      borderRadius: radius.floatingPanel,
      outline: "none",
      pointerEvents: "auto",
    },
  },
  auto: {
    "@layer components": {
      marginBlockStart: "auto",
      marginBlockEnd: { default: 0, [WIDE]: "auto" },
    },
  },
  dialogHeld: {
    "@layer components": {
      marginBlockStart: 0,
      marginBlockEnd: "auto",
      flexShrink: 0,
    },
  },
  sm: { "@layer components": { maxWidth: "24rem" } },
  md: { "@layer components": { maxWidth: "28rem" } },
  lg: { "@layer components": { maxWidth: "32rem" } },
  xl: { "@layer components": { maxWidth: "48rem" } },
  full: {
    "@layer components": {
      height: "100%",
      borderRadius: 0,
      boxShadow: "none",
    },
  },
  header: {
    "@layer components": {
      display: "flex",
      flexDirection: "column",
      gap: space.s1,
      paddingInlineEnd: {
        default: 0,
        ":is([data-modal-close] + *)": space.s6,
      },
    },
  },
  heading: {
    "@layer components": {
      fontSize: fontSize.prose,
      lineHeight: 1.5,
      fontWeight: weight.medium,
      textWrap: "balance",
      overflowWrap: "anywhere",
      color: color.foreground,
    },
  },
  description: {
    "@layer components": {
      margin: 0,
      fontSize: fontSize.uiMd,
      color: color.muted,
    },
  },
  body: {
    "@layer components": {
      display: "grid",
      gridTemplateColumns: "minmax(0, 1fr)",
      alignContent: "start",
      gap: layout.fieldGap,
      minHeight: 0,
      flex: "1 1 0%",
      // Leave room for ChoiceList's hanging rows and their keyboard focus ring.
      marginInline: `calc(-1 * ${space.s2} - 3px)`,
      marginBlockStart: space.s2,
      paddingBlock: 3,
      paddingInline: `calc(${space.s2} + 3px)`,
      overflowY: "auto",
      overscrollBehavior: "contain",
      fontSize: fontSize.uiMd,
      lineHeight: "var(--control-line-height-sm)",
      color: color.foreground,
    },
  },
  footer: {
    "@layer components": {
      display: "flex",
      flexWrap: "wrap",
      alignItems: "center",
      justifyContent: "flex-end",
      gap: space.s2,
      marginBlockStart: space.s5,
    },
  },
  closeTrigger: {
    position: "absolute",
    insetInlineEnd: space.s4,
    insetBlockStart: space.s4,
  },
});

export type ModalSize = "sm" | "md" | "lg" | "xl" | "full";

export interface ModalLayout {
  size: ModalSize;
  placement: "auto" | "top";
  /** The top edge stays where it is. */
  isHeld: boolean;
}

type MotionState = Pick<OverlayState, "open" | "transitionStatus">;

export const modalClasses = {
  backdrop: (state: MotionState) =>
    stylex.props(styles.backdrop, backdropMotion(state)).className,
  container: (state: MotionState, { size, placement, isHeld }: ModalLayout) =>
    stylex.props(
      styles.container,
      size === "full" && styles.containerFull,
      isHeld && styles.containerHeld,
      (state.open || state.transitionStatus === "ending") &&
        dialogMotion(placement, size === "full"),
    ).className,
  dialog: ({ size, placement, isHeld }: ModalLayout) =>
    stylex.props(
      OVERLAY_SURFACE.face,
      styles.dialog,
      placement === "auto" && styles.auto,
      styles[size],
      isHeld && styles.dialogHeld,
    ).className,
  header: stylex.props(styles.header).className,
  heading: stylex.props(styles.heading).className,
  description: stylex.props(styles.description).className,
  body: stylex.props(styles.body).className,
  footer: stylex.props(styles.footer).className,
  closeTrigger: stylex.props(styles.closeTrigger).className,
};
