import { Tooltip as BaseTooltip } from "@base-ui/react/tooltip";
import * as stylex from "@stylexjs/stylex";
import {
  Children,
  createContext,
  isValidElement,
  use,
  useImperativeHandle,
  type ComponentPropsWithoutRef,
  type ComponentPropsWithRef,
  type ReactElement,
  type ReactNode,
  type Ref,
} from "react";
import { composeClassName } from "../class-name";
import { controlStyles } from "../control.styles";
import { useFocusFollowsKeys } from "../keyboard";
import {
  color,
  fontSize,
  motion,
  radius,
  space,
  surface,
} from "../tokens.stylex";
import { Button, type ButtonProps } from "./button";
import { Kbd } from "./kbd";
import { besideTrigger, type OverlayPlacement } from "./overlay-placement";
import { popup } from "./popup.stylex";
import {
  useHiddenPopupRelease,
  useHiddenRootRetirement,
} from "./popup-visibility";

// A pointer on its way elsewhere opens nothing.
const OPEN_DELAY_MS = 420;

const styles = stylex.create({
  popup: {
    "@layer components": {
      maxWidth: `min(20rem, ${popup.width})`,
      paddingBlock: space.s1_5,
      paddingInline: space.s2_5,
      transformOrigin: popup.origin,
      borderRadius: radius.sm,
      backgroundColor: surface.overlay,
      boxShadow: "var(--overlay-shadow)",
      color: color.foreground,
      fontSize: fontSize.uiXs,
      lineHeight: "var(--control-line-height-xs)",
      overflowWrap: "anywhere",
      outline: { "@media (forced-colors: active)": "1px solid CanvasText" },
      transitionProperty: "opacity, scale",
      transitionDuration: motion.fast,
      transitionTimingFunction: motion.easeOut,
    },
  },
  hidden: { "@layer components": { opacity: 0, scale: 0.97 } },
  closing: { "@layer components": { transitionDuration: motion.color } },
  instant: { "@layer components": { transitionProperty: "none" } },
  command: {
    display: "inline-flex",
    alignItems: "center",
    gap: space.s3,
  },
});

export interface TooltipHandle {
  close(): void;
}

export interface TooltipProps {
  handle?: Ref<TooltipHandle>;
  /** The trigger element(s) followed by `Tooltip.Content`. */
  children: ReactNode;
  delay?: number;
  disabled?: boolean;
  disableHoverablePopup?: boolean;
  open?: boolean;
  onOpenChange?(open: boolean, trigger?: Element): void;
  /** The active child button when several triggers share a controlled hint. */
  triggerId?: string | null;
  /** Vetoes an opening for its trigger, such as a label that is not truncated. */
  canOpen?(trigger: Element): boolean;
}

function TooltipRoot({
  handle,
  children,
  delay = OPEN_DELAY_MS,
  disabled,
  disableHoverablePopup,
  open,
  onOpenChange,
  triggerId,
  canOpen,
}: TooltipProps) {
  const focusFollowsKeys = useFocusFollowsKeys();
  const { actionsRef, ...retirement } = useHiddenRootRetirement<
    BaseTooltip.Root.Actions,
    BaseTooltip.Root.ChangeEventDetails
  >({
    open,
    onOpenChange(next, details) {
      const { reason, trigger } = details;
      // The key is meant for the surface the button stands on.
      if (reason === "escape-key") details.allowPropagation();
      if (
        next &&
        ((reason === "trigger-focus" && !focusFollowsKeys()) ||
          (canOpen && (!trigger || !canOpen(trigger))))
      ) {
        details.cancel();
        return;
      }
      onOpenChange?.(next, trigger);
    },
  });
  useImperativeHandle(handle, () => ({
    close: () => actionsRef.current?.close(),
  }));
  return (
    <BaseTooltip.Root
      disabled={disabled}
      disableHoverablePopup={disableHoverablePopup}
      open={open}
      triggerId={triggerId}
      actionsRef={actionsRef}
      {...retirement}
    >
      {Children.map(children, (child) =>
        isValidElement<{ id?: string }>(child) &&
        child.type !== TooltipContent ? (
          <BaseTooltip.Trigger
            id={child.props.id}
            render={child as ReactElement<Record<string, unknown>>}
            delay={delay}
          />
        ) : (
          child
        ),
      )}
    </BaseTooltip.Root>
  );
}

export interface TooltipContentProps extends Omit<
  ComponentPropsWithRef<"div">,
  "children"
> {
  children: ReactNode;
  placement?: OverlayPlacement;
}

function TooltipContent({
  children,
  className,
  placement = "top",
  ...props
}: TooltipContentProps) {
  const { portalRef } = useHiddenPopupRelease();
  return (
    <BaseTooltip.Portal ref={portalRef}>
      <BaseTooltip.Positioner
        {...besideTrigger(placement)}
        collisionPadding={10}
      >
        <BaseTooltip.Popup
          role="tooltip"
          data-slot="tooltip"
          {...props}
          className={composeClassName(popupClassName, className)}
        >
          {children}
        </BaseTooltip.Popup>
      </BaseTooltip.Positioner>
    </BaseTooltip.Portal>
  );
}

function popupClassName({
  instant,
  transitionStatus,
}: BaseTooltip.Popup.State) {
  const closing = transitionStatus === "ending";
  return stylex.props(
    styles.popup,
    !!instant && styles.instant,
    !instant && transitionStatus === "starting" && styles.hidden,
    closing && [styles.hidden, styles.closing],
    (closing || instant === "focus") && controlStyles.inert,
  ).className;
}

/** Once one of the hints inside has opened, the next ones come at once. */
function TooltipProvider({ children }: { children: ReactNode }) {
  return <BaseTooltip.Provider>{children}</BaseTooltip.Provider>;
}

const ButtonGroupPlacement = createContext<OverlayPlacement | undefined>(
  undefined,
);

function TooltipButtonGroup({
  placement,
  children,
  ...props
}: ComponentPropsWithoutRef<"div"> & { placement: OverlayPlacement }) {
  return (
    <TooltipProvider>
      <ButtonGroupPlacement value={placement}>
        <div {...props}>{children}</div>
      </ButtonGroupPlacement>
    </TooltipProvider>
  );
}

// Menu and popover triggers must forward their props and ref to the same button.
function TooltipButton({
  hint,
  shortcut,
  placement,
  ...props
}: ButtonProps & {
  "aria-label": string;
  hint?: ReactNode;
  shortcut?: string;
  placement?: OverlayPlacement;
}) {
  const groupPlacement = use(ButtonGroupPlacement);
  const expanded = props["aria-expanded"];
  const popupOpen =
    !!props["aria-haspopup"] && (expanded === true || expanded === "true");
  const label = hint ?? props["aria-label"];
  return (
    <TooltipRoot disabled={popupOpen} disableHoverablePopup>
      <Button {...props} />
      <TooltipContent placement={placement ?? groupPlacement}>
        {shortcut ? (
          <span {...stylex.props(styles.command)}>
            {label}
            <Kbd variant="light">{shortcut}</Kbd>
          </span>
        ) : (
          label
        )}
      </TooltipContent>
    </TooltipRoot>
  );
}

export const Tooltip = Object.assign(TooltipRoot, {
  Provider: TooltipProvider,
  ButtonGroup: TooltipButtonGroup,
  Button: TooltipButton,
  Content: TooltipContent,
});
