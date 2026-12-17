import { Tooltip as BaseTooltip } from "@base-ui/react/tooltip";
import {
  Children,
  createContext,
  isValidElement,
  use,
  useLayoutEffect,
  useRef,
  useState,
  type ComponentPropsWithoutRef,
  type ComponentPropsWithRef,
  type ReactElement,
  type ReactNode,
  type RefObject,
} from "react";
import { clsx } from "clsx";
import { Button, type ButtonProps } from "./button";
import { composeClassName } from "./class-name";
import { cssTime } from "./css-variable";
import { Kbd } from "./kbd";
import { positionerPlacement, type Placement } from "./overlay-placement";
import {
  useHiddenPopupRelease,
  useHiddenRootRetirement,
} from "./popup-visibility";
import { tooltipVariants } from "./tooltip.styles";

export type TooltipActions = BaseTooltip.Root.Actions;

interface TooltipTiming {
  delay?: number;
  closeDelay?: number;
}

const TooltipContext = createContext<TooltipTiming>({});

export interface TooltipProps extends TooltipTiming {
  /** The trigger element(s) followed by `Tooltip.Content`. */
  children: ReactNode;
  disabled?: boolean;
  disableHoverablePopup?: boolean;
  open?: boolean;
  defaultOpen?: boolean;
  onOpenChange?: (open: boolean) => void;
  /** Vetoes an opening for its trigger, such as a label that is not truncated. */
  canOpen?: (trigger: Element) => boolean;
  actionsRef?: RefObject<TooltipActions | null>;
}

function TooltipRoot({
  children,
  delay,
  closeDelay,
  disabled,
  disableHoverablePopup,
  open,
  defaultOpen,
  onOpenChange,
  canOpen,
  actionsRef,
}: TooltipProps) {
  const retirement = useHiddenRootRetirement<
    TooltipActions,
    BaseTooltip.Root.ChangeEventDetails
  >({
    open,
    defaultOpen,
    actionsRef,
    onOpenChange: (next, details) => {
      if (next && canOpen && (!details.trigger || !canOpen(details.trigger))) {
        details.cancel();
        return;
      }
      onOpenChange?.(next);
    },
  });
  const timing = {
    delay: delay ?? cssTime("--tooltip-delay"),
    closeDelay: closeDelay ?? cssTime("--tooltip-close-delay"),
  };
  return (
    <TooltipContext value={timing}>
      <BaseTooltip.Root
        disabled={disabled}
        disableHoverablePopup={disableHoverablePopup}
        open={open}
        defaultOpen={defaultOpen}
        {...retirement}
      >
        {Children.map(children, (child) =>
          isValidElement(child) &&
          child.type !== TooltipContent &&
          child.type !== TooltipTrigger ? (
            <BaseTooltip.Trigger
              render={child as ReactElement<Record<string, unknown>>}
              delay={timing.delay}
              closeDelay={timing.closeDelay}
            />
          ) : (
            child
          ),
        )}
      </BaseTooltip.Root>
    </TooltipContext>
  );
}

export interface TooltipTriggerProps extends ComponentPropsWithRef<"div"> {}

// Wraps content that cannot take focus itself, as HeroUI's trigger does.
function TooltipTrigger({ className, ...props }: TooltipTriggerProps) {
  const timing = use(TooltipContext);
  return (
    <BaseTooltip.Trigger
      delay={timing.delay}
      closeDelay={timing.closeDelay}
      render={
        <div
          role="button"
          tabIndex={0}
          data-slot="tooltip-trigger"
          {...props}
          className={clsx(tooltipVariants().trigger(), className)}
        />
      }
    />
  );
}

export interface TooltipContentProps extends Omit<
  ComponentPropsWithRef<typeof BaseTooltip.Popup>,
  "children"
> {
  children: ReactNode;
  anchor?: BaseTooltip.Positioner.Props["anchor"];
  placement?: Placement;
  offset?: number;
  showArrow?: boolean;
}

function TooltipContent({
  children,
  anchor,
  className,
  placement = "top",
  offset,
  showArrow = false,
  ...props
}: TooltipContentProps) {
  const { portalRef } = useHiddenPopupRelease();
  const { side, align } = positionerPlacement(placement);
  return (
    <BaseTooltip.Portal ref={portalRef}>
      <BaseTooltip.Positioner
        anchor={anchor}
        side={side}
        align={align}
        sideOffset={offset ?? (showArrow ? 8 : 6)}
        collisionPadding={10}
        style={{ zIndex: "var(--z-index-overlay)" }}
      >
        <BaseTooltip.Popup
          role="tooltip"
          data-slot="tooltip"
          {...props}
          className={composeClassName(tooltipVariants().base, className)}
        >
          {children}
        </BaseTooltip.Popup>
      </BaseTooltip.Positioner>
    </BaseTooltip.Portal>
  );
}

function TooltipArrow({
  children,
  ...props
}: ComponentPropsWithRef<typeof BaseTooltip.Arrow>) {
  return (
    <BaseTooltip.Arrow data-slot="tooltip-arrow" {...props}>
      {children ?? <OverlayArrow />}
    </BaseTooltip.Arrow>
  );
}

export function OverlayArrow() {
  return (
    <svg
      data-slot="overlay-arrow"
      fill="none"
      height="12"
      viewBox="0 0 12 12"
      width="12"
      xmlns="http://www.w3.org/2000/svg"
    >
      <path d="M0 0C5.48483 8 6.5 8 12 0Z" />
    </svg>
  );
}

const ButtonGroupContext = createContext<{
  anchor: RefObject<HTMLDivElement | null>;
  placement: Placement;
} | null>(null);

// Anchor hints to the cluster so flipping stays local and clears adjacent buttons.
function TooltipButtonGroup({
  placement,
  children,
  ...props
}: ComponentPropsWithoutRef<"div"> & { placement: Placement }) {
  const anchor = useRef<HTMLDivElement>(null);
  return (
    <BaseTooltip.Provider>
      <ButtonGroupContext value={{ anchor, placement }}>
        <div ref={anchor} {...props}>
          {children}
        </div>
      </ButtonGroupContext>
    </BaseTooltip.Provider>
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
  placement?: Placement;
}) {
  const group = use(ButtonGroupContext);
  const expanded = props["aria-expanded"];
  const popupOpen =
    !!props["aria-haspopup"] && (expanded === true || expanded === "true");
  const label = hint ?? props["aria-label"];
  const styles = tooltipVariants();
  return (
    <TooltipRoot disabled={popupOpen} disableHoverablePopup>
      <Button {...props} />
      <TooltipContent
        placement={placement ?? group?.placement}
        anchor={placement ? undefined : group?.anchor}
      >
        {shortcut ? (
          <span className={styles.command()}>
            {label}
            <Kbd variant="light" className={styles.shortcut()}>
              {shortcut}
            </Kbd>
          </span>
        ) : (
          label
        )}
      </TooltipContent>
    </TooltipRoot>
  );
}

export const Tooltip = Object.assign(TooltipRoot, {
  Provider: BaseTooltip.Provider,
  ButtonGroup: TooltipButtonGroup,
  Button: TooltipButton,
  Trigger: TooltipTrigger,
  Content: TooltipContent,
  Arrow: TooltipArrow,
});

function textBoxClipsContent(node: HTMLElement): boolean {
  const { clientHeight, clientWidth, scrollHeight, scrollWidth } = node;
  return (
    (clientHeight > 0 && scrollHeight > clientHeight) ||
    (clientWidth > 0 && scrollWidth > clientWidth)
  );
}

type TextAppearanceObservation = {
  listeners: Set<() => void>;
  dispose(): void;
};
const textAppearanceObservations = new WeakMap<
  Document,
  TextAppearanceObservation
>();

function observeTextAppearance(
  document: Document,
  measure: () => void,
): () => void {
  let observation = textAppearanceObservations.get(document);
  if (!observation) {
    const listeners = new Set<() => void>();
    const notify = () => listeners.forEach((listener) => listener());
    const appearance = new MutationObserver(notify);
    appearance.observe(document.documentElement, {
      attributeFilter: ["style"],
    });
    document.fonts?.addEventListener("loadingdone", notify);
    observation = {
      listeners,
      dispose() {
        appearance.disconnect();
        document.fonts?.removeEventListener("loadingdone", notify);
        textAppearanceObservations.delete(document);
      },
    };
    textAppearanceObservations.set(document, observation);
  }
  const owner = observation;
  owner.listeners.add(measure);
  return () => {
    owner.listeners.delete(measure);
    if (owner.listeners.size === 0) owner.dispose();
  };
}

/** Whether `text` is clipped by its box; a truncated label reveals itself through a Tooltip. */
export function useClampedText(
  ref: RefObject<HTMLElement | null>,
  text: string | undefined,
  tag?: string,
  measureClipping = textBoxClipsContent,
): boolean {
  const [clamped, setClamped] = useState(false);
  useLayoutEffect(() => {
    const node = ref.current;
    if (!node || text === undefined) return;
    const measure = () => setClamped(measureClipping(node));
    const resize = new ResizeObserver(measure);
    resize.observe(node);
    // A font switch can change text overflow without resizing the box.
    const stopAppearance = observeTextAppearance(node.ownerDocument, measure);
    measure();
    return () => {
      resize.disconnect();
      stopAppearance();
    };
  }, [ref, text, tag, measureClipping]);
  return text !== undefined && clamped;
}
