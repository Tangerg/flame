import * as stylex from "@stylexjs/stylex";
import type { Dialog } from "@base-ui/react/dialog";
import {
  backdropMotion,
  dialogMotion,
  type DialogPlacement,
} from "./overlay.styles";
import { controlStyles } from "./control.styles";
const styles = stylex.create({
  backdrop: {
    "@layer components": {
      position: "fixed",
      inset: 0,
      zIndex: "var(--z-index-overlay)",
      display: "flex",
      flexDirection: "row",
      alignItems: {
        default: "center",
        ':has([data-slot="modal-container"][data-scroll="outside"])':
          "flex-start",
      },
      justifyContent: "center",
      height: "var(--visual-viewport-height)",
      width: "100%",
      scrollbarWidth: {
        ':has([data-slot="modal-container"][data-scroll="outside"])':
          "var(--scrollbar-width)",
      },
      scrollbarColor: {
        ':has([data-slot="modal-container"][data-scroll="outside"])':
          "var(--scrollbar-color)",
      },
      scrollbarGutter: {
        ':has([data-slot="modal-container"][data-scroll="outside"])':
          "var(--scrollbar-gutter)",
      },
      overflowY: {
        ':has([data-slot="modal-container"][data-scroll="outside"])': "auto",
      },
      "-webkit-overflow-scrolling": {
        ':has([data-slot="modal-container"][data-scroll="outside"])': "touch",
      },
    },
  },
  body: {
    "@layer components": {
      minHeight: 0,
      flex: "1 1 0%",
      fontSize: ".875rem",
      lineHeight: "1.43",
      color: "var(--muted)",
      // Leave room for ChoiceList's hanging rows and their keyboard focus ring.
      marginInline: "calc(-0.5rem - 3px)",
      overflow: "visible",
      paddingBlock: "3px",
      paddingInline: "calc(0.5rem + 3px)",
      marginTop: {
        ":where(*) + .modal__footer": "1.25rem",
        ':where(*) + :is([data-slot="modal-footer"], [data-slot="alert-dialog-footer"])':
          "1.25rem",
      },
      display: "grid",
      gridTemplateColumns: "minmax(0, 1fr)",
      alignContent: "start",
      gap: "var(--layout-field-gap)",
    },
  },
  closeTrigger: {
    "@layer components": {
      "--close-button-position": "absolute",
      insetInlineEnd: "1rem",
      top: "1rem",
      paddingInlineEnd: {
        ':where(*) + :is([data-slot="modal-header"], [data-slot="alert-dialog-header"])':
          "1.5rem",
      },
    },
  },
  container: {
    "@layer components": {
      display: "flex",
      flexDirection: "column",
      alignItems: "center",
      height: "var(--visual-viewport-height)",
      width: {
        default: "100%",
        "@media (width >= 40rem)": "fit-content",
      },
      minWidth: 0,
      flex: "1 1 0%",
      padding: {
        default: "1rem",
        "@media (width >= 40rem)": "2.5rem",
      },
      pointerEvents: "none",
    },
  },
  dialog: {
    "@layer components": {
      position: "relative",
      display: "flex",
      width: "100%",
      flexDirection: "column",
      backgroundColor: "var(--overlay)",
      boxShadow: "var(--overlay-shadow)",
      outlineStyle: "none",
      borderRadius: "min(32px, var(--radius-3xl))",
      padding: "1.5rem",
      pointerEvents: "auto",
    },
  },
  footer: {
    "@layer components": {
      display: "flex",
      flexDirection: "row",
      flexWrap: "wrap",
      alignItems: "center",
      justifyContent: "flex-end",
      gap: "0.5rem",
      marginTop: 0,
    },
  },
  header: {
    "@layer components": {
      display: "flex",
      flexDirection: "column",
      gap: "0.75rem",
      marginBottom: {
        default: 0,
        ':where(*) > [data-slot="modal-icon"]': 0,
      },
      marginTop: {
        ":where(*) + .modal__body": "0.5rem",
        ":where(*) + .modal__footer": "1.25rem",
        ':where(*) + :is([data-slot="modal-body"], [data-slot="alert-dialog-body"])':
          "0.5rem",
        ':where(*) + :is([data-slot="modal-footer"], [data-slot="alert-dialog-footer"])':
          "1.25rem",
      },
    },
  },
  heading: {
    "@layer components": {
      verticalAlign: "middle",
      fontSize: "1rem",
      lineHeight: 1.5,
      fontWeight: 500,
      textWrap: "balance",
      overflowWrap: "anywhere",
      color: "var(--foreground)",
    },
  },
  icon: {
    "@layer components": {
      display: "flex",
      alignItems: "center",
      justifyContent: "center",
      width: "2.5rem",
      height: "2.5rem",
      flexShrink: 0,
      borderRadius: "calc(var(--radius) * 3)",
      userSelect: "none",
    },
  },
  trigger: {
    "@layer components": {
      display: "inline-block",
      cursor: "var(--cursor-interactive)",
      transition:
        "transform 250ms var(--ease-out-quart), background-color 150ms var(--ease-smooth), box-shadow 150ms var(--ease-out)",
      boxShadow: {
        ":focus-visible":
          "0 0 0 var(--ring-offset-width) var(--background), 0 0 0 calc(2px + var(--ring-offset-width)) var(--focus)",
      },
      outlineStyle: {
        ":focus-visible": "none",
      },
      transform: {
        default: "var(--dialog-trigger-transform, none)",
        ':where(:not(:disabled, [aria-disabled="true"])):active': "scale(0.97)",
      },
      transitionProperty: {
        ':is([data-motion="off"], [data-motion="off"] *, [data-reduce-motion="true"], [data-reduce-motion="true"] *)':
          "none",
        "@media (prefers-reduced-motion: reduce)": "none",
      },
      outline: "none",
    },
  },
  triggerPressed: {
    "@layer components": { "--dialog-trigger-transform": "scale(0.97)" },
  },
  alertDialog: {
    "@layer components": {
      maxHeight: "100%",
      minHeight: 0,
      overflow: "clip",
    },
  },
  auto: {
    "@layer components": {
      marginTop: "auto",
      marginBlock: {
        "@media (width >= 40rem)": "auto",
      },
    },
  },
  top: {
    "@layer components": {
      marginTop: 0,
    },
  },
  center: {
    "@layer components": {
      marginBlock: "auto",
    },
  },
  bottom: {
    "@layer components": {
      marginTop: "auto",
    },
  },
  // The room above gives way once the dialog needs all of the height.
  containerHeld: {
    "@layer components": {
      "::before": {
        content: "",
        flex: "0 1 var(--dialog-room)",
      },
    },
  },
  dialogHeld: {
    "@layer components": {
      marginTop: 0,
      marginBottom: "auto",
      flexShrink: 0,
    },
  },
  xs: {
    "@layer components": {
      maxWidth: "20rem",
    },
  },
  sm: {
    "@layer components": {
      maxWidth: "24rem",
    },
  },
  md: {
    "@layer components": {
      maxWidth: "28rem",
    },
  },
  lg: {
    "@layer components": {
      maxWidth: "32rem",
    },
  },
  xl: {
    "@layer components": {
      maxWidth: "48rem",
    },
  },
  cover: {
    "@layer components": {
      height: "100%",
      minHeight: "100%",
      width: "100%",
    },
  },
  full: {
    "@layer components": {
      height: "100%",
      minHeight: "100%",
      width: "100%",
      borderRadius: 0,
      boxShadow: "0 0 #0000",
    },
  },
  containerFull: {
    "@layer components": {
      padding: {
        default: 0,
        "@media (width >= 40rem)": 0,
      },
    },
  },
  containerOutside: {
    "@layer components": {
      height: "auto",
      minHeight: "var(--visual-viewport-height)",
      overflowY: "visible",
    },
  },
  dialogInside: {
    "@layer components": {
      maxHeight: "100%",
      minHeight: 0,
      overflow: "clip",
    },
  },
  dialogOutside: {
    "@layer components": {
      height: "auto",
      minHeight: 0,
      flexShrink: 0,
    },
  },
  bodyInside: {
    "@layer components": {
      scrollbarWidth: "var(--scrollbar-width)",
      scrollbarColor: "var(--scrollbar-color)",
      scrollbarGutter: "var(--scrollbar-gutter)",
      overflowY: "auto",
      overscrollBehavior: "contain",
      "-webkit-overflow-scrolling": "touch",
    },
  },
  bodyOutside: {
    "@layer components": {
      overflowY: "visible",
    },
  },
  blur: {
    "@layer components": {
      backgroundColor: "var(--backdrop)",
      backdropFilter: "blur(12px)",
    },
  },
  transparent: {
    "@layer components": {
      backgroundColor: "transparent",
    },
  },
  opaque: {
    "@layer components": {
      backgroundColor: "var(--backdrop)",
    },
  },
  noTouchBlur: {
    "@layer components": {
      backdropFilter: {
        "@media (hover: none) and (pointer: coarse)": "none",
      },
    },
  },
  alertHeader: {
    "@layer components": {
      flexDirection: "row",
      alignItems: "center",
      gap: "0.625rem",
    },
  },
  alertIcon: {
    "@layer components": {
      width: "2rem",
      height: "2rem",
      borderRadius: "var(--radius-2xl)",
    },
  },
  default: {
    "@layer components": {
      backgroundColor: "var(--default)",
      color: "var(--foreground)",
    },
  },
  accent: {
    "@layer components": {
      backgroundColor: "var(--accent-soft)",
      color: "var(--accent-soft-foreground)",
    },
  },
  success: {
    "@layer components": {
      backgroundColor: "var(--success-soft)",
      color: "var(--success-soft-foreground)",
    },
  },
  warning: {
    "@layer components": {
      backgroundColor: "var(--warning-soft)",
      color: "var(--warning-soft-foreground)",
    },
  },
  danger: {
    "@layer components": {
      backgroundColor: "var(--danger-soft)",
      color: "var(--danger-soft-foreground)",
    },
  },
});
export interface ModalVariants {
  size?: "xs" | "sm" | "md" | "lg" | "xl" | "cover" | "full";
  variant?: "transparent" | "opaque" | "blur";
  scroll?: "inside" | "outside";
}
export interface AlertDialogVariants extends Omit<
  ModalVariants,
  "size" | "scroll"
> {
  size?: Exclude<ModalVariants["size"], "full">;
  status?: "default" | "accent" | "success" | "warning" | "danger";
}
type MotionState = Pick<Dialog.Popup.State, "open" | "transitionStatus">;
function dialogSlots({
  size = "md",
  variant = "opaque",
  scroll = "inside",
  status,
}: ModalVariants & Pick<AlertDialogVariants, "status">) {
  const alert = status !== undefined;
  const full = size === "full";
  const outside = scroll === "outside";
  return {
    trigger: (disabled: boolean, pressed: boolean) =>
      stylex.props(
        styles.trigger,
        disabled && controlStyles.disabled,
        !disabled && pressed && styles.triggerPressed,
      ).className,
    backdrop: (state: MotionState) =>
      stylex.props(
        styles.backdrop,
        styles[variant],
        variant === "blur" && styles.noTouchBlur,
        state.open
          ? backdropMotion.enter
          : state.transitionStatus === "ending" && backdropMotion.exit,
      ).className,
    container: (
      state: MotionState,
      placement: DialogPlacement,
      isHeld: boolean,
    ) =>
      stylex.props(
        styles.container,
        full && styles.containerFull,
        outside && styles.containerOutside,
        isHeld && styles.containerHeld,
        (state.open || state.transitionStatus === "ending") &&
          dialogMotion(placement, full),
      ).className,
    dialog: (placement: DialogPlacement = "auto", isHeld = false) =>
      stylex.props(
        styles.dialog,
        styles[placement],
        styles[size],
        alert && styles.alertDialog,
        outside ? styles.dialogOutside : styles.dialogInside,
        isHeld && styles.dialogHeld,
      ).className,
    body: () =>
      stylex.props(
        styles.body,
        outside ? styles.bodyOutside : styles.bodyInside,
      ).className,
    closeTrigger: () => stylex.props(styles.closeTrigger).className,
    footer: () => stylex.props(styles.footer).className,
    header: () =>
      stylex.props(styles.header, alert && styles.alertHeader).className,
    heading: () => stylex.props(styles.heading).className,
    icon: () =>
      stylex.props(styles.icon, status && [styles.alertIcon, styles[status]])
        .className,
  };
}
export function modalVariants(options: ModalVariants = {}) {
  return dialogSlots(options);
}
export function alertDialogVariants({
  status = "danger",
  ...options
}: AlertDialogVariants = {}) {
  return dialogSlots({
    ...options,
    status,
  });
}
