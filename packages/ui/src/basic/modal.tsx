import { Dialog as BaseDialog } from "@base-ui/react/dialog";
import { AlertDialog as BaseAlertDialog } from "@base-ui/react/alert-dialog";
import { mergeProps } from "@base-ui/react/merge-props";
import {
  Children,
  createContext,
  isValidElement,
  use,
  useLayoutEffect,
  useMemo,
  useState,
  type ComponentProps,
  type ComponentPropsWithRef,
  type CSSProperties,
  type ReactElement,
  type ReactNode,
  type RefObject,
  type SyntheticEvent,
} from "react";
import { clsx } from "clsx";
import { composeClassName } from "../class-name";
import { CloseButton, type CloseButtonProps } from "./close-button";
import { ContentVisibilityContext } from "../content-visibility";
import { reveal } from "./record-focus";
import { isImeKey } from "../keyboard";
import { DialogPresenceContext } from "../dialog-presence";
import { useHiddenRootRetirement } from "./popup-visibility";
import { OverlayContent } from "../surface-context";
import {
  dialogClasses,
  type DialogLayout,
  type DialogSize,
} from "./dialog.styles";

interface Dismissal {
  isDismissable: boolean;
  isKeyboardDismissDisabled: boolean;
}

const LayoutContext = createContext<DialogLayout>({
  size: "md",
  placement: "auto",
  isHeld: false,
});

type FinalFocus = ComponentProps<typeof BaseDialog.Popup>["finalFocus"];
type CloseType = Parameters<
  Extract<FinalFocus, (...args: never[]) => unknown>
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
  placement?: DialogLayout["placement"];
  size?: DialogSize;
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
    const owner = use(ContentVisibilityContext);
    const setDismissal = use(DismissalContext);
    useLayoutEffect(
      () => setDismissal({ isDismissable, isKeyboardDismissDisabled }),
      [setDismissal, isDismissable, isKeyboardDismissDisabled],
    );
    const visibility = useMemo(
      () => ({ visible: true, fallbackFocus: owner.fallbackFocus }),
      [owner.fallbackFocus],
    );
    return (
      <BaseDialog.Portal keepMounted={keepMounted}>
        <ContentVisibilityContext value={keepMounted ? owner : visibility}>
          <BaseDialog.Viewport
            data-slot={`${block}-backdrop`}
            {...props}
            className={composeClassName(dialogClasses.backdrop, className)}
          >
            {children}
          </BaseDialog.Viewport>
        </ContentVisibilityContext>
      </BaseDialog.Portal>
    );
  }

  function Container({
    children,
    className,
    placement = "auto",
    size = "md",
    finalFocus,
    ...props
  }: ModalContainerProps) {
    const owner = use(ContentVisibilityContext);
    // A dialog opens in the middle. From the first press or key on its top edge stays
    // where it is, so that content which comes and goes moves nothing above it.
    const [room, setRoom] = useState<number>();
    const isHeld = room !== undefined;
    const layout = useMemo(
      () => ({ size, placement, isHeld }),
      [size, placement, isHeld],
    );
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
    return (
      <BaseDialog.Popup
        data-slot={`${block}-container`}
        {...props}
        finalFocus={
          owner.visible
            ? shownFinalFocus(finalFocus)
            : (closeType) =>
                hiddenOwnerFinalFocus(
                  finalFocus,
                  closeType,
                  owner.fallbackFocus,
                )
        }
        className={composeClassName(
          (state) => dialogClasses.container(state, layout),
          className,
        )}
        render={(popup, state) => (
          <div
            {...mergeProps<"div">(popup, {
              onPointerDownCapture: hold,
              onKeyDownCapture: hold,
              style: {
                "--dialog-room": isHeld && `${room}px`,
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
          className={clsx(dialogClasses.dialog(layout), className)}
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
        className={composeClassName(dialogClasses.heading, className)}
      />
    );
  }

  return Object.assign(Root, {
    /** For a trigger that is not a direct child or that needs an id. */
    Trigger: base.Trigger,
    Backdrop,
    Container,
    Dialog,
    Header: part("header", dialogClasses.header),
    Heading,
    Description: BaseDialog.Description,
    Body: part("body", dialogClasses.body),
    Footer: part("footer", dialogClasses.footer),
  });
}

// What a dialog was opened for can move out of sight before it closes, and
// Base UI returns the focus without scrolling.
function shownFinalFocus(finalFocus: FinalFocus): FinalFocus {
  if (!finalFocus || finalFocus === true) return finalFocus;
  return (closeType) => {
    const target =
      typeof finalFocus === "function"
        ? finalFocus(closeType)
        : finalFocus.current;
    if (target instanceof HTMLElement) reveal(target);
    return target;
  };
}

// Base UI returns focus to the opener, which lives in a hidden owner; focusing it would land in
// content the user cannot see.
function hiddenOwnerFinalFocus(
  finalFocus: FinalFocus,
  closeType: CloseType,
  fallbackFocus: RefObject<HTMLElement | null> | undefined,
): HTMLElement | false | undefined {
  if (finalFocus === false) return false;
  let target: HTMLElement | null = null;
  if (typeof finalFocus === "function") {
    const resolved = finalFocus(closeType);
    if (resolved === undefined) return undefined;
    if (resolved === false) return false;
    if (resolved instanceof HTMLElement) target = resolved;
  } else if (finalFocus && finalFocus !== true) {
    target = finalFocus.current;
  }
  if (target && isShown(target)) return target;
  return fallbackFocus?.current ?? false;
}

function isShown(element: HTMLElement): boolean {
  if (!element.isConnected || element.getClientRects().length === 0) {
    return false;
  }
  // CSS-hidden boxes keep their layout rectangles but cannot hold focus.
  const { visibility } = getComputedStyle(element);
  return visibility !== "hidden" && visibility !== "collapse";
}

export type ModalProps = Omit<BaseDialog.Root.Props, "handle">;

function CloseTrigger({ className, ...props }: CloseButtonProps) {
  return (
    <BaseDialog.Close
      render={
        <CloseButton
          data-slot="modal-close-trigger"
          {...props}
          className={composeClassName(dialogClasses.closeTrigger, className)}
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
