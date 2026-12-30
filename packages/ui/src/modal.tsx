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
import { composeClassName } from "./class-name";
import { CloseButton, type CloseButtonProps } from "./close-button";
import { STATUS_ICON } from "./status-icon";
import { ContentVisibilityContext } from "./content-visibility";
import { reveal } from "./focus";
import { isImeKey } from "./keyboard";
import { DialogPresenceContext } from "./dialog-presence";
import { usePressFeedback } from "./press-feedback";
import { useHiddenRootRetirement } from "./popup-visibility";
import { SurfaceContext } from "./surface-context";
import {
  alertDialogVariants,
  type AlertDialogVariants,
  modalVariants,
  type ModalVariants,
} from "./dialog.styles";

type Slots = ReturnType<typeof modalVariants>;
type Placement = "auto" | "top" | "center" | "bottom";

interface Dismissal {
  isDismissable: boolean;
  isKeyboardDismissDisabled: boolean;
}

interface DialogContext {
  slots: Slots;
  placement?: Placement;
  isHeld?: boolean;
  setDismissal(dismissal: Dismissal): void;
}

type FinalFocus = ComponentProps<typeof BaseDialog.Popup>["finalFocus"];
type CloseType = Parameters<
  Extract<FinalFocus, (...args: never[]) => unknown>
>[0];

type DialogVariants = { size?: unknown; variant?: unknown; scroll?: unknown };

export interface ModalBackdropProps<
  Variants extends DialogVariants = ModalVariants,
> extends ComponentPropsWithRef<typeof BaseDialog.Viewport> {
  variant?: Variants["variant"];
  /** Closes the dialog on a press outside it. */
  isDismissable?: boolean;
  keepMounted?: boolean;
  /** Keeps Escape from closing the dialog. */
  isKeyboardDismissDisabled?: boolean;
}

export interface ModalContainerProps<
  Variants extends DialogVariants = ModalVariants,
> extends Omit<ComponentPropsWithRef<typeof BaseDialog.Popup>, "render"> {
  placement?: Placement;
  scroll?: Variants["scroll"];
  size?: Variants["size"];
}

/** What Base UI's two dialogs have in common: each takes only handles of its own kind. */
interface DialogBase {
  Root: (props: Omit<BaseDialog.Root.Props, "handle">) => ReactNode;
  Trigger: (props: Omit<BaseDialog.Trigger.Props, "handle">) => ReactNode;
}

// Modal and AlertDialog differ only in their Base UI root and trigger and in HeroUI's slot classes.
function dialogComponent<Variants extends DialogVariants>(
  variants: (props?: Variants) => Slots,
  base: DialogBase,
  {
    block,
    dismissal: defaultDismissal,
  }: { block: string; dismissal: Dismissal },
) {
  const Context = createContext<DialogContext>({
    slots: variants(),
    setDismissal() {},
  });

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
    const context = useMemo(() => ({ slots: variants(), setDismissal }), []);
    return (
      <Context value={context}>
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
                child.type !== Trigger &&
                child.type !== base.Trigger ? (
                  <base.Trigger
                    render={child as ReactElement<Record<string, unknown>>}
                  />
                ) : (
                  child
                ),
              )}
        </base.Root>
      </Context>
    );
  }

  function Trigger({ className, ...props }: ComponentPropsWithRef<"div">) {
    const { slots } = use(Context);
    const press = usePressFeedback(props);
    return (
      <base.Trigger
        nativeButton={false}
        className={composeClassName(
          (state) => slots.trigger(state.disabled, state.open || press.pressed),
          className,
        )}
        render={
          <div
            role="button"
            tabIndex={0}
            data-slot={`${block}-trigger`}
            {...props}
            {...press.events}
          />
        }
      />
    );
  }

  function Backdrop({
    children,
    className,
    variant,
    keepMounted = false,
    isDismissable = defaultDismissal.isDismissable,
    isKeyboardDismissDisabled = defaultDismissal.isKeyboardDismissDisabled,
    ...props
  }: ModalBackdropProps<Variants>) {
    const parent = use(Context);
    const owner = use(ContentVisibilityContext);
    const { setDismissal } = parent;
    useLayoutEffect(
      () => setDismissal({ isDismissable, isKeyboardDismissDisabled }),
      [setDismissal, isDismissable, isKeyboardDismissDisabled],
    );
    const slots = variants({ variant } as Variants);
    const context = useMemo(() => ({ ...parent, slots }), [parent, slots]);

    const visibility = useMemo(
      () => ({ visible: true, fallbackFocus: owner.fallbackFocus }),
      [owner.fallbackFocus],
    );
    return (
      <BaseDialog.Portal keepMounted={keepMounted}>
        <ContentVisibilityContext value={keepMounted ? owner : visibility}>
          <Context value={context}>
            <BaseDialog.Viewport
              data-slot={`${block}-backdrop`}
              {...props}
              className={composeClassName(slots.backdrop, className)}
            >
              {children}
            </BaseDialog.Viewport>
          </Context>
        </ContentVisibilityContext>
      </BaseDialog.Portal>
    );
  }

  function Container({
    children,
    className,
    placement = "auto",
    scroll,
    size,
    finalFocus,
    ...props
  }: ModalContainerProps<Variants>) {
    const parent = use(Context);
    const owner = use(ContentVisibilityContext);
    const slots = variants({ scroll, size } as Variants);
    // A dialog opens in the middle. From the first press or key on its top edge stays
    // where it is, so that content which comes and goes moves nothing above it.
    const [room, setRoom] = useState<number>();
    const isHeld = room !== undefined;
    const context = useMemo(
      () => ({
        ...parent,
        placement,
        isHeld,
        slots: { ...parent.slots, ...pick(slots) },
      }),
      [parent, placement, isHeld, slots],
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
        data-placement={placement}
        data-slot={`${block}-container`}
        data-scroll={scroll}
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
          (state) => slots.container(state, placement, isHeld),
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
        <Context value={context}>{children}</Context>
      </BaseDialog.Popup>
    );
  }

  // The parent's backdrop class survives the container's size and scroll slots.
  function pick(slots: Slots): Partial<Slots> {
    const { backdrop: _backdrop, ...rest } = slots;
    return rest;
  }

  function Dialog({ className, ...props }: ComponentPropsWithRef<"div">) {
    const { slots, placement, isHeld } = use(Context);
    return (
      <SurfaceContext value>
        <div
          data-placement={placement}
          data-slot={`${block}-dialog`}
          {...props}
          className={clsx(slots.dialog(placement, isHeld), className)}
        />
      </SurfaceContext>
    );
  }

  function part(slot: "header" | "icon" | "body" | "footer") {
    function Part({ className, ...props }: ComponentPropsWithRef<"div">) {
      const { slots } = use(Context);
      return (
        <div
          data-slot={`${block}-${slot}`}
          {...props}
          className={clsx(slots[slot](), className)}
        />
      );
    }
    return Part;
  }

  function Heading({
    className,
    ...props
  }: ComponentPropsWithRef<typeof BaseDialog.Title>) {
    const { slots } = use(Context);
    return (
      <BaseDialog.Title
        data-slot={`${block}-heading`}
        {...props}
        className={composeClassName(slots.heading(), className)}
      />
    );
  }

  function CloseTrigger({ className, ...props }: CloseButtonProps) {
    const { slots } = use(Context);
    return (
      <BaseDialog.Close
        render={
          <CloseButton
            data-slot={`${block}-close-trigger`}
            {...props}
            className={clsx(slots.closeTrigger(), className as string)}
          />
        }
      />
    );
  }

  return Object.assign(Root, {
    Trigger,
    Backdrop,
    Container,
    Dialog,
    Header: part("header"),
    Icon: part("icon"),
    Heading,
    Description: BaseDialog.Description,
    Body: part("body"),
    Footer: part("footer"),
    CloseTrigger,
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

export const Modal = dialogComponent<ModalVariants>(modalVariants, BaseDialog, {
  block: "modal",
  dismissal: { isDismissable: true, isKeyboardDismissDisabled: false },
});

type AlertDialogStatus = NonNullable<AlertDialogVariants["status"]>;

function AlertDialogIcon({
  children,
  className,
  status = "danger",
  ...props
}: ComponentPropsWithRef<"div"> & { status?: AlertDialogStatus }) {
  const Glyph = STATUS_ICON[status];
  return (
    <div
      data-slot="alert-dialog-icon"
      {...props}
      className={clsx(alertDialogVariants({ status }).icon(), className)}
    >
      {children ?? <Glyph data-slot="alert-dialog-default-icon" size={20} />}
    </div>
  );
}

export const AlertDialog = Object.assign(
  dialogComponent<AlertDialogVariants>(alertDialogVariants, BaseAlertDialog, {
    block: "alert-dialog",
    dismissal: { isDismissable: false, isKeyboardDismissDisabled: true },
  }),
  { Icon: AlertDialogIcon },
);
