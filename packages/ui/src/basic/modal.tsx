import { Dialog as BaseDialog } from "@base-ui/react/dialog";
import { AlertDialog as BaseAlertDialog } from "@base-ui/react/alert-dialog";
import { mergeProps } from "@base-ui/react/merge-props";
import {
  createContext,
  use,
  useLayoutEffect,
  useRef,
  useState,
  type ComponentPropsWithRef,
  type CSSProperties,
  type ReactNode,
  type SyntheticEvent,
} from "react";
import { clsx } from "clsx";
import { composeClassName } from "../class-name";
import { CloseButton, type CloseButtonProps } from "./close-button";
import {
  useContentVisible,
  useFallbackFocus,
  VisibleContext,
} from "../content-visibility";
import { availableFocusTarget, ownsFocus } from "../focus";
import { useSharedRef } from "../shared-ref";
import { reveal } from "./record-focus";
import { isImeKey } from "../keyboard";
import { overlayMark } from "../overlays";
import { DialogPresenceContext } from "../dialog-presence";
import {
  overlayFocus,
  type OverlayFocus,
  type OverlayPress,
  type OverlayProps,
  type OverlayTriggerProps,
} from "./overlay";
import { useHiddenRootRetirement } from "./popup-visibility";
import { OverlayContent } from "../surface-context";
import { modalClasses, type ModalLayout, type ModalSize } from "./modal.styles";

interface Dismissal {
  isDismissable: boolean;
  isKeyboardDismissDisabled: boolean;
}

const LayoutContext = createContext<ModalLayout>({
  size: "md",
  placement: "auto",
  isHeld: false,
});

export interface ModalProps extends OverlayProps {
  /** Waits while its place is hidden, and then goes on where it was. */
  resumeOnShow?: boolean;
  children: ReactNode;
}

export interface ModalBackdropProps extends ComponentPropsWithRef<"div"> {
  /** Closes the dialog on a press outside it. */
  isDismissable?: boolean;
  /** Keeps Escape from closing the dialog. */
  isKeyboardDismissDisabled?: boolean;
}

export interface ModalContainerProps extends ComponentPropsWithRef<"div"> {
  placement?: ModalLayout["placement"];
  size?: ModalSize;
  initialFocus?: OverlayFocus;
  finalFocus?: OverlayFocus;
}

interface Frame {
  /** The backdrop decides how a dialog is left, but Base UI asks the root. */
  setDismissal(dismissal: Dismissal): void;
  keepMounted: boolean;
  isWaiting: boolean;
}

// Modal and AlertDialog differ only in their Base UI root and in leaving them.
function dialogComponent(
  BaseRoot: (props: Omit<BaseDialog.Root.Props, "handle">) => ReactNode,
  {
    block,
    dismissal: defaultDismissal,
  }: { block: string; dismissal: Dismissal },
) {
  const FrameContext = createContext<Frame>({
    setDismissal() {},
    keepMounted: false,
    isWaiting: false,
  });

  function Root({
    open,
    resumeOnShow = false,
    onOpenChange,
    onOpenChangeComplete,
    children,
  }: ModalProps) {
    const [dismissal, setDismissal] = useState(defaultDismissal);
    const presence = use(DialogPresenceContext);
    const isVisible = useContentVisible();
    const isWaiting = resumeOnShow && !isVisible;
    const shown = presence?.leaving || isWaiting ? false : open;
    const retirement = useHiddenRootRetirement<
      BaseDialog.Root.Actions,
      BaseDialog.Root.ChangeEventDetails
    >({
      open: shown,
      onOpenChange(next, details) {
        // It closed because its place got hidden, and nobody has left it.
        if (resumeOnShow && details.reason === "imperative-action") return;
        // Base UI checks only isComposing; WebKit reports some IME keys solely as keyCode 229.
        if (
          !next &&
          details.reason === "escape-key" &&
          (dismissal.isKeyboardDismissDisabled || isImeKey(details.event))
        ) {
          details.cancel();
          return;
        }
        onOpenChange?.(next);
      },
    });
    return (
      <FrameContext
        value={{
          setDismissal,
          keepMounted: resumeOnShow && !!open,
          isWaiting,
        }}
      >
        <BaseRoot
          open={shown}
          {...retirement}
          onOpenChangeComplete={(next) => {
            onOpenChangeComplete?.(next);
            if (!next) presence?.left();
          }}
          disablePointerDismissal={!dismissal.isDismissable}
        >
          {children}
        </BaseRoot>
      </FrameContext>
    );
  }

  function Backdrop({
    children,
    className,
    isDismissable = defaultDismissal.isDismissable,
    isKeyboardDismissDisabled = defaultDismissal.isKeyboardDismissDisabled,
    ...props
  }: ModalBackdropProps) {
    const isOwnerVisible = useContentVisible();
    const { setDismissal, keepMounted } = use(FrameContext);
    useLayoutEffect(
      () => setDismissal({ isDismissable, isKeyboardDismissDisabled }),
      [setDismissal, isDismissable, isKeyboardDismissDisabled],
    );
    return (
      <BaseDialog.Portal keepMounted={keepMounted}>
        <VisibleContext value={!keepMounted || isOwnerVisible}>
          <BaseDialog.Viewport
            data-slot={`${block}-backdrop`}
            {...props}
            className={composeClassName(modalClasses.backdrop, className)}
          >
            {children}
          </BaseDialog.Viewport>
        </VisibleContext>
      </BaseDialog.Portal>
    );
  }

  function Container({
    ref,
    children,
    className,
    placement = "auto",
    size = "md",
    finalFocus,
    ...props
  }: ModalContainerProps) {
    const isOwnerVisible = useContentVisible();
    const { isWaiting } = use(FrameContext);
    const fallbackFocus = useFallbackFocus();
    const popupRef = useRef<HTMLDivElement>(null);
    const sharedRef = useSharedRef(popupRef, ref);
    // A dialog opens in the middle. From the first press or key on its top edge stays
    // where it is, so that content which comes and goes moves nothing above it.
    const [room, setRoom] = useState<number>();
    const isHeld = room !== undefined;
    const layout = { size, placement, isHeld };
    function hold({ currentTarget }: SyntheticEvent) {
      const dialog = currentTarget.querySelector(
        `[data-slot="${block}-dialog"]`,
      );
      if (isHeld || !dialog) return;
      const { marginTop, marginBottom } = getComputedStyle(dialog);
      const above = parseFloat(marginTop);
      // One that rests on the bottom edge grows upwards.
      if (above - parseFloat(marginBottom) < 1) setRoom(above);
    }
    function returnFocus(by: OverlayPress) {
      // What opened from the dialog stands in the same portal.
      const portal = popupRef.current?.closest<HTMLElement>(
        "[data-base-ui-portal]",
      );
      // What took the focus while the dialog left keeps it.
      if (portal && !ownsFocus(portal)) return false;
      const target = isWaiting || overlayFocus(finalFocus, by);
      if (target === false || target === undefined) return false;
      const place = target instanceof HTMLElement ? target : undefined;
      if (isOwnerVisible) {
        // It can have moved out of sight, and Base UI does not scroll to it.
        if (place) reveal(place);
        return target;
      }
      return availableFocusTarget(place) ? place : (fallbackFocus() ?? false);
    }
    return (
      <BaseDialog.Popup
        ref={sharedRef}
        data-slot={`${block}-container`}
        {...overlayMark("dialog")}
        {...props}
        finalFocus={returnFocus}
        className={composeClassName(
          (state) => modalClasses.container(state, layout),
          className,
        )}
        render={(popup, state) => (
          <div
            {...mergeProps<"div">(popup, {
              onPointerDownCapture: hold,
              onKeyDownCapture: hold,
              style: {
                "--modal-room": isHeld && `${room}px`,
              } as CSSProperties,
            })}
            // A second press while the dialog leaves must not send its command again.
            inert={!state.open}
          />
        )}
      >
        <LayoutContext value={layout}>{children}</LayoutContext>
      </BaseDialog.Popup>
    );
  }

  function Dialog({ className, ...props }: ComponentPropsWithRef<"div">) {
    const layout = use(LayoutContext);
    return (
      <OverlayContent>
        <div
          data-slot={`${block}-dialog`}
          {...props}
          className={clsx(modalClasses.dialog(layout), className)}
        />
      </OverlayContent>
    );
  }

  function part(
    slot: "header" | "body" | "footer",
    classes: string | undefined,
  ) {
    function Part({ className, ...props }: ComponentPropsWithRef<"div">) {
      return (
        <div
          data-slot={`${block}-${slot}`}
          {...props}
          className={clsx(classes, className)}
        />
      );
    }
    return Part;
  }

  function Heading({ className, ...props }: ComponentPropsWithRef<"h2">) {
    return (
      <BaseDialog.Title
        data-slot={`${block}-heading`}
        {...props}
        className={clsx(modalClasses.heading, className)}
      />
    );
  }

  function Description({ className, ...props }: ComponentPropsWithRef<"p">) {
    return (
      <BaseDialog.Description
        {...props}
        className={clsx(modalClasses.description, className)}
      />
    );
  }

  return Object.assign(Root, {
    Backdrop,
    Container,
    Dialog,
    Header: part("header", modalClasses.header),
    Heading,
    Description,
    Body: part("body", modalClasses.body),
    Footer: part("footer", modalClasses.footer),
  });
}

function ModalTrigger({ children, ...props }: OverlayTriggerProps) {
  return <BaseDialog.Trigger {...props} render={children} />;
}

function CloseTrigger({ className, ...props }: CloseButtonProps) {
  return (
    <BaseDialog.Close
      render={
        <CloseButton
          data-modal-close=""
          {...props}
          className={clsx(modalClasses.closeTrigger, className)}
        />
      }
    />
  );
}

export const Modal = Object.assign(
  dialogComponent(BaseDialog.Root, {
    block: "modal",
    dismissal: { isDismissable: true, isKeyboardDismissDisabled: false },
  }),
  { Trigger: ModalTrigger, CloseTrigger },
);

export const AlertDialog = dialogComponent(BaseAlertDialog.Root, {
  block: "alert-dialog",
  dismissal: { isDismissable: false, isKeyboardDismissDisabled: true },
});
