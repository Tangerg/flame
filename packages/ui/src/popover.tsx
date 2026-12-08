import { Popover as BasePopover } from "@base-ui/react/popover";
import {
  Children,
  isValidElement,
  type ComponentPropsWithRef,
  type ReactElement,
  type ReactNode,
} from "react";
import { clsx } from "clsx";
import { composeClassName } from "./class-name";
import { FieldContext } from "./field-text";
import { positionerPlacement, type Placement } from "./overlay-placement";
import {
  useHiddenPopupRelease,
  useHiddenRootRetirement,
} from "./popup-visibility";
import { popoverVariants } from "./styles/components/popover.styles";
import { SurfaceContext } from "./surface-context";

const slots = popoverVariants();

export type PopoverProps<Payload = unknown> = BasePopover.Root.Props<Payload>;

function PopoverRoot<Payload = unknown>({
  children,
  ...props
}: PopoverProps<Payload>) {
  const retirement = useHiddenRootRetirement(props);
  return (
    <BasePopover.Root {...props} {...retirement}>
      {typeof children === "function"
        ? children
        : Children.map(children, (child) =>
            isValidElement(child) &&
            child.type !== PopoverContent &&
            child.type !== PopoverTrigger &&
            child.type !== BasePopover.Trigger ? (
              <BasePopover.Trigger
                render={child as ReactElement<Record<string, unknown>>}
              />
            ) : (
              child
            ),
          )}
    </BasePopover.Root>
  );
}

// Wraps content that is not a button itself, as HeroUI's trigger does.
function PopoverTrigger({ className, ...props }: ComponentPropsWithRef<"div">) {
  return (
    <BasePopover.Trigger
      nativeButton={false}
      render={
        <div
          role="button"
          tabIndex={0}
          data-slot="popover-trigger"
          {...props}
          className={clsx(slots.trigger(), className)}
        />
      }
    />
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
  crossOffset?: number;
  anchor?: PositionerProps["anchor"];
  positionMethod?: PositionerProps["positionMethod"];
  collisionPadding?: PositionerProps["collisionPadding"];
}

function PopoverContent({
  children,
  className,
  placement = "bottom",
  offset = 8,
  crossOffset,
  anchor,
  positionMethod,
  collisionPadding,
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
        alignOffset={crossOffset}
        anchor={anchor}
        positionMethod={positionMethod}
        collisionPadding={collisionPadding}
        style={{ zIndex: "var(--z-index-overlay)" }}
      >
        <BasePopover.Popup
          data-slot="popover"
          {...props}
          // A hidden owner cannot take focus back from its retired popup.
          finalFocus={visible ? finalFocus : false}
          className={composeClassName(slots.base(), className)}
        >
          <FieldContext value={null}>
            <SurfaceContext value>{children}</SurfaceContext>
          </FieldContext>
        </BasePopover.Popup>
      </BasePopover.Positioner>
    </BasePopover.Portal>
  );
}

function PopoverDialog({ className, ...props }: ComponentPropsWithRef<"div">) {
  return (
    <div
      data-slot="popover-dialog"
      {...props}
      className={clsx(slots.dialog(), className)}
    />
  );
}

function PopoverHeading({
  className,
  ...props
}: ComponentPropsWithRef<typeof BasePopover.Title>) {
  return (
    <BasePopover.Title
      {...props}
      className={composeClassName(slots.heading(), className)}
    />
  );
}

function PopoverArrow({
  children,
  ...props
}: ComponentPropsWithRef<typeof BasePopover.Arrow>) {
  return (
    <BasePopover.Arrow data-slot="popover-overlay-arrow-group" {...props}>
      {children ?? (
        <svg
          data-slot="popover-overlay-arrow"
          fill="none"
          height="12"
          viewBox="0 0 12 12"
          width="12"
          xmlns="http://www.w3.org/2000/svg"
        >
          <path d="M0 0C5.48483 8 6.5 8 12 0Z" />
        </svg>
      )}
    </BasePopover.Arrow>
  );
}

export const Popover = Object.assign(PopoverRoot, {
  Trigger: PopoverTrigger,
  Content: PopoverContent,
  Dialog: PopoverDialog,
  Heading: PopoverHeading,
  Arrow: PopoverArrow,
});
