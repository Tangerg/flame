import { Dialog as BaseDialog } from "@base-ui/react/dialog";
import { AlertDialog as BaseAlertDialog } from "@base-ui/react/alert-dialog";
import { mergeProps } from "@base-ui/react/merge-props";
import {
  Children,
  createContext,
  isValidElement,
  use,
  useLayoutEffect,
  useRef,
  useState,
  type ComponentProps,
  type ComponentPropsWithRef,
  type CSSProperties,
  type ReactElement,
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
import { DialogPresenceContext } from "../dialog-presence";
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

type CloseType = Parameters<
  Extract<
    ComponentProps<typeof BaseDialog.Popup>["finalFocus"],
    (...args: never[]) => unknown
  >
>[0];

export interface ModalBackdropProps extends ComponentPropsWithRef<
  typeof BaseDialog.Viewport
> {
  /** Closes the dialog on a press outside it. */
  isDismissable?: boolean;
  keepMounted?: boolean;
  /** Keeps Escape from closing the dialog. */
  isKeyboardDismissDisabled?: boolean;
}

export interface ModalContainerProps extends Omit<
  ComponentPropsWithRef<typeof BaseDialog.Popup>,
  "render"
> {
  placement?: ModalLayout["placement"];
  size?: ModalSize;
}

/** What Base UI's two dialogs have in common: each takes only handles of its own kind. */
interface DialogBase {
  Root: (props: Omit<BaseDialog.Root.Props, "handle">) => ReactNode;
  Trigger: (props: Omit<BaseDialog.Trigger.Props, "handle">) => ReactNode;
}

// Modal and AlertDialog differ only in their Base UI root and trigger and in how they are left.
function dialogComponent(
  base: DialogBase,
  {
    block,
    dismissal: defaultDismissal,
  }: { block: string; dismissal: Dismissal },
) {
  const DismissalContext = createContext<(dismissal: Dismissal) => void>(
    () => {},
  );

  function Root({
    children,
    onOpenChange,
    onOpenChangeComplete,
    ...ownProps
  }: ModalProps) {
    // The backdrop owns HeroUI's dismissal props; Base UI reads them on the root.
    const [dismissal, setDismissal] = useState(defaultDismissal);
    const presence = use(DialogPresenceContext);
    const props = presence?.leaving ? { ...ownProps, open: false } : ownProps;
    const retirement = useHiddenRootRetirement<
      BaseDialog.Root.Actions,
      BaseDialog.Root.ChangeEventDetails
    >({
      ...props,
      onOpenChange: (next, details) => {
        // Base UI checks only isComposing; WebKit reports some IME keys solely as keyCode 229.
        if (
          !next &&
          details.reason === "escape-key" &&
          (dismissal.isKeyboardDismissDisabled || isImeKey(details.event))
        ) {
          details.cancel();
          return;
        }
        onOpenChange?.(next, details);
      },
    });
    return (
      <DismissalContext value={setDismissal}>
        <base.Root
          {...props}
          {...retirement}
          onOpenChangeComplete={(next) => {
            onOpenChangeComplete?.(next);
            if (!next) presence?.left();
          }}
          disablePointerDismissal={!dismissal.isDismissable}
        >
          {typeof children === "function"
            ? children
            : Children.map(children, (child) =>
                isValidElement(child) &&
                child.type !== Backdrop &&
                child.type !== base.Trigger ? (
                  <base.Trigger
                    render={child as ReactElement<Record<string, unknown>>}
                  />
                ) : (
                  child
                ),
              )}
        </base.Root>
      </DismissalContext>
    );
  }

  function Backdrop({
    children,
    className,
    keepMounted = false,
    isDismissable = defaultDismissal.isDismissable,
    isKeyboardDismissDisabled = defaultDismissal.isKeyboardDismissDisabled,
    ...props
  }: ModalBackdropProps) {
    const isOwnerVisible = useContentVisible();
    const setDismissal = use(DismissalContext);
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
    function returnFocus(closeType: CloseType) {
      // What opened from the dialog stands in the same portal.
      const portal = popupRef.current?.closest<HTMLElement>(
        "[data-base-ui-portal]",
      );
      // What took the focus while the dialog left keeps it.
      if (portal && !ownsFocus(portal)) return false;
      const target =
        typeof finalFocus === "function"
          ? finalFocus(closeType)
          : typeof finalFocus === "object"
            ? finalFocus.current
            : (finalFocus ?? true);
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

  function Heading({
    className,
    ...props
  }: ComponentPropsWithRef<typeof BaseDialog.Title>) {
    return (
      <BaseDialog.Title
        data-slot={`${block}-heading`}
        {...props}
        className={composeClassName(modalClasses.heading, className)}
      />
    );
  }

  return Object.assign(Root, {
    /** For a trigger that is not a direct child or that needs an id. */
    Trigger: base.Trigger,
    Backdrop,
    Container,
    Dialog,
    Header: part("header", modalClasses.header),
    Heading,
    Description: BaseDialog.Description,
    Body: part("body", modalClasses.body),
    Footer: part("footer", modalClasses.footer),
  });
}

export type ModalProps = Omit<BaseDialog.Root.Props, "handle">;

function CloseTrigger({ className, ...props }: CloseButtonProps) {
  return (
    <BaseDialog.Close
      render={
        <CloseButton
          data-modal-close=""
          {...props}
          className={composeClassName(modalClasses.closeTrigger, className)}
        />
      }
    />
  );
}

export const Modal = Object.assign(
  dialogComponent(BaseDialog, {
    block: "modal",
    dismissal: { isDismissable: true, isKeyboardDismissDisabled: false },
  }),
  { CloseTrigger },
);

export const AlertDialog = dialogComponent(BaseAlertDialog, {
  block: "alert-dialog",
  dismissal: { isDismissable: false, isKeyboardDismissDisabled: true },
});
