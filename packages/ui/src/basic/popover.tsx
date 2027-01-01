import { Popover as BasePopover } from "@base-ui/react/popover";
import * as stylex from "@stylexjs/stylex";
import {
  createContext,
  use,
  useImperativeHandle,
  useRef,
  type ComponentPropsWithRef,
  type ReactNode,
  type Ref,
  type RefObject,
} from "react";
import { clsx } from "clsx";
import { composeClassName } from "../class-name";
import { handoffFocus } from "../focus";
import { overlayMark } from "../overlays";
import type {
  OverlayFocus,
  OverlayProps,
  OverlayTriggerProps,
} from "./overlay";
import { besideTrigger, type OverlayPlacement } from "./overlay-placement";
import {
  useHiddenPopupRelease,
  useHiddenRootRetirement,
} from "./popup-visibility";
import { controlStyles } from "../control.styles";
import { overlayMotion } from "./overlay.styles";
import { popup } from "./popup.stylex";
import { OVERLAY_SURFACE } from "../control-surface";
import { useSharedRef } from "../shared-ref";
import { OverlayContent } from "../surface-context";
import { fontSize, radius, space } from "../tokens.stylex";

const styles = stylex.create({
  // Its parts stand one above the other, and the one that scrolls gives way.
  popup: {
    "@layer components": {
      display: "flex",
      flexDirection: "column",
      maxWidth: popup.width,
      maxHeight: popup.height,
      overflow: "hidden",
      transformOrigin: popup.origin,
      borderRadius: radius.floatingPanel,
      fontSize: fontSize.uiMd,
      lineHeight: "var(--control-line-height-sm)",
    },
  },
  dialog: {
    "@layer components": {
      maxWidth: "28rem",
      overflowY: "auto",
      overscrollBehavior: "contain",
      padding: space.s4,
    },
  },
});

// Long enough to cross the gap between the trigger and its popover.
const HOVER_CLOSE_DELAY = 100;

interface PopoverParts {
  trigger: RefObject<HTMLButtonElement | null>;
  popup: RefObject<HTMLDivElement | null>;
  close(): void;
}

const PartsContext = createContext<PopoverParts>({
  trigger: { current: null },
  popup: { current: null },
  close() {},
});

export interface PopoverHandle {
  /** Closes it for what its content leads to, with the focus on the trigger. */
  leave(): void;
}

export interface PopoverProps extends OverlayProps {
  handle?: Ref<PopoverHandle>;
  /** Tells whether Escape did something inside, so that the popover stays. */
  onEscape?(): boolean;
  children: ReactNode;
}

/** `Popover.Trigger` holds the control that opens the `Popover.Content`. */
function PopoverRoot({
  open,
  onOpenChange,
  onOpenChangeComplete,
  handle,
  onEscape,
  children,
}: PopoverProps) {
  const trigger = useRef<HTMLButtonElement>(null);
  const popupRef = useRef<HTMLDivElement>(null);
  const { actionsRef, ...retirement } = useHiddenRootRetirement<
    BasePopover.Root.Actions,
    BasePopover.Root.ChangeEventDetails
  >({
    open,
    onOpenChange(next, details) {
      if (!next && details.reason === "escape-key" && onEscape?.()) {
        details.cancel();
        return;
      }
      onOpenChange?.(next);
    },
  });
  const close = () => actionsRef.current?.close();
  useImperativeHandle(handle, () => ({
    leave() {
      if (popupRef.current) handoffFocus(popupRef.current, trigger.current);
      actionsRef.current?.close();
    },
  }));
  return (
    <PartsContext value={{ trigger, popup: popupRef, close }}>
      <BasePopover.Root
        open={open}
        actionsRef={actionsRef}
        {...retirement}
        onOpenChangeComplete={onOpenChangeComplete}
      >
        {children}
      </BasePopover.Root>
    </PartsContext>
  );
}

export interface PopoverTriggerProps extends OverlayTriggerProps {
  /** Also opens while the pointer rests on the control, without the focus. */
  openOnHover?: boolean;
  /** What a press of the control does in place of opening. */
  onPress?(trigger: HTMLElement): void;
}

function PopoverTrigger({
  ref,
  children,
  openOnHover,
  onPress,
  ...props
}: PopoverTriggerProps) {
  const { trigger, close } = use(PartsContext);
  const sharedRef = useSharedRef(trigger, ref);
  const pressed: Partial<BasePopover.Trigger.Props> | undefined = onPress && {
    "aria-haspopup": undefined,
    "aria-expanded": undefined,
    "aria-controls": undefined,
    onClick(event) {
      event.preventBaseUIHandler();
      close();
      onPress(event.currentTarget);
    },
  };
  return (
    <BasePopover.Trigger
      {...props}
      ref={sharedRef}
      openOnHover={openOnHover}
      closeDelay={openOnHover ? HOVER_CLOSE_DELAY : undefined}
      {...pressed}
      render={children}
    />
  );
}

export interface PopoverContentProps extends Omit<
  ComponentPropsWithRef<"div">,
  "children"
> {
  children: ReactNode;
  placement?: OverlayPlacement;
  /** The control it stands beside, for a popover without a trigger. */
  anchor?: RefObject<HTMLElement | null>;
  initialFocus?: OverlayFocus;
  finalFocus?: OverlayFocus;
}

function PopoverContent({
  ref,
  children,
  className,
  placement = "bottom",
  anchor,
  finalFocus,
  ...props
}: PopoverContentProps) {
  const { visible, portalRef } = useHiddenPopupRelease();
  const sharedRef = useSharedRef(use(PartsContext).popup, ref);
  return (
    <BasePopover.Portal ref={portalRef}>
      <BasePopover.Positioner {...besideTrigger(placement)} anchor={anchor}>
        <BasePopover.Popup
          ref={sharedRef}
          data-slot="popover"
          {...overlayMark("dialog")}
          {...props}
          // A hidden owner cannot take focus back from its retired popup.
          finalFocus={visible ? finalFocus : false}
          className={composeClassName(
            (state) =>
              stylex.props(
                OVERLAY_SURFACE.face,
                styles.popup,
                controlStyles.ringless,
                overlayMotion(state),
              ).className,
            className,
          )}
        >
          <OverlayContent>{children}</OverlayContent>
        </BasePopover.Popup>
      </BasePopover.Positioner>
    </BasePopover.Portal>
  );
}

/** The body of a popover with something to read or fill in. It scrolls when there is no room. */
function PopoverDialog({ className, ...props }: ComponentPropsWithRef<"div">) {
  return (
    <div
      data-slot="popover-dialog"
      {...props}
      className={clsx(stylex.props(styles.dialog).className, className)}
    />
  );
}

export const Popover = Object.assign(PopoverRoot, {
  Trigger: PopoverTrigger,
  Content: PopoverContent,
  Dialog: PopoverDialog,
});
