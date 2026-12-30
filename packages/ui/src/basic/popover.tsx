import { Popover as BasePopover } from "@base-ui/react/popover";
import * as stylex from "@stylexjs/stylex";
import {
  Children,
  isValidElement,
  type ComponentPropsWithRef,
  type ReactElement,
  type ReactNode,
} from "react";
import { clsx } from "clsx";
import { composeClassName } from "../class-name";
import { positionerPlacement, type Placement } from "./overlay-placement";
import {
  useHiddenPopupRelease,
  useHiddenRootRetirement,
} from "./popup-visibility";
import { controlStyles } from "../control.styles";
import { overlayMotion } from "../overlay.styles";
import { OverlayContent } from "../surface-context";
import { fontSize, radius, space, surface } from "../tokens.stylex";

const styles = stylex.create({
  popup: {
    "@layer components": {
      transformOrigin: "var(--transform-origin)",
      borderRadius: radius.floatingPanel,
      backgroundColor: surface.overlay,
      boxShadow: "var(--overlay-shadow)",
      fontSize: fontSize.uiMd,
      lineHeight: "var(--control-line-height-sm)",
    },
  },
  dialog: {
    "@layer components": {
      maxWidth: "min(28rem, var(--available-width))",
      maxHeight: "var(--available-height)",
      overflowY: "auto",
      overscrollBehavior: "contain",
      padding: space.s4,
    },
  },
});

// Long enough to cross the gap between the trigger and its popover.
const HOVER_CLOSE_DELAY = 100;

export type PopoverProps<Payload = unknown> =
  BasePopover.Root.Props<Payload> & {
    /** Also opens while the pointer rests on the trigger, leaving the focus alone. */
    openOnHover?: boolean;
    /** What a press of the trigger does in place of opening. */
    onPress?: (trigger: HTMLElement) => void;
  };

function PopoverRoot<Payload = unknown>({
  children,
  openOnHover,
  onPress,
  ...props
}: PopoverProps<Payload>) {
  const retirement = useHiddenRootRetirement(props);
  const pressed: Partial<BasePopover.Trigger.Props> | undefined = onPress && {
    "aria-haspopup": undefined,
    "aria-expanded": undefined,
    "aria-controls": undefined,
    onClick(event) {
      event.preventBaseUIHandler();
      retirement.actionsRef.current?.close();
      onPress(event.currentTarget);
    },
  };
  return (
    <BasePopover.Root {...props} {...retirement}>
      {typeof children === "function"
        ? children
        : Children.map(children, (child) =>
            isValidElement(child) &&
            child.type !== PopoverContent &&
            child.type !== BasePopover.Trigger ? (
              <BasePopover.Trigger
                openOnHover={openOnHover}
                closeDelay={openOnHover ? HOVER_CLOSE_DELAY : undefined}
                {...pressed}
                render={child as ReactElement<Record<string, unknown>>}
              />
            ) : (
              child
            ),
          )}
    </BasePopover.Root>
  );
}

type PositionerProps = BasePopover.Positioner.Props;

export interface PopoverContentProps extends Omit<
  ComponentPropsWithRef<typeof BasePopover.Popup>,
  "children"
> {
  children: ReactNode;
  placement?: Placement;
  offset?: number;
  anchor?: PositionerProps["anchor"];
}

function PopoverContent({
  children,
  className,
  placement = "bottom",
  offset = 8,
  anchor,
  finalFocus,
  ...props
}: PopoverContentProps) {
  const { visible, portalRef } = useHiddenPopupRelease();
  const { side, align } = positionerPlacement(placement);
  return (
    <BasePopover.Portal ref={portalRef}>
      <BasePopover.Positioner
        side={side}
        align={align}
        sideOffset={offset}
        anchor={anchor}
        style={{ zIndex: "var(--layer-overlay)" }}
      >
        <BasePopover.Popup
          data-slot="popover"
          {...props}
          // A hidden owner cannot take focus back from its retired popup.
          finalFocus={visible ? finalFocus : false}
          className={composeClassName(
            (state) =>
              stylex.props(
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
  /** For a trigger that is not a direct child or that needs a ref. */
  Trigger: BasePopover.Trigger,
  Content: PopoverContent,
  Dialog: PopoverDialog,
});
