import * as stylex from "@stylexjs/stylex";
import type { StyleXStyles } from "@stylexjs/stylex";
import {
  useLayoutEffect,
  useState,
  type ReactElement,
  type ReactNode,
  type RefObject,
} from "react";
import { font, leading, space, type } from "./tokens.stylex";
import { Tooltip as TooltipPrimitive } from "@base-ui/react/tooltip";
import { FLOATING_LAYER, FLOATING_TIP } from "./floating-surface";
import {
  useHiddenPopupRelease,
  useHiddenRootRetirement,
} from "./popup-visibility";

const tip = stylex.create({
  layer: { pointerEvents: "none" },
  measure: {
    paddingInline: space.s3,
    paddingBlock: space.s1_5,
    fontFamily: font.sans,
    lineHeight: leading.snug,
    pointerEvents: {
      default: "auto",
      ':is([data-instant="focus"])': "none",
    },
  },
  label: { maxWidth: "280px", overflowWrap: "anywhere" },
});

export interface TooltipProviderProps {
  children: ReactNode;
}

export type TooltipActions = TooltipPrimitive.Root.Actions;

interface TooltipPlacement {
  side?: TooltipPrimitive.Positioner.Props["side"];
  align?: TooltipPrimitive.Positioner.Props["align"];
  sideOffset?: number;
}

interface TooltipOpenBehavior {
  canOpen?: (trigger: Element) => boolean;
  actionsRef?: RefObject<TooltipActions | null>;
}

interface Props extends TooltipOpenBehavior, TooltipPlacement {
  label?: ReactNode;
  disabled?: boolean;
  delayDuration?: number;
  children: ReactElement;
}

interface RichTooltipProps extends TooltipOpenBehavior, TooltipPlacement {
  trigger: ReactElement;
  children: ReactNode;
  disabled?: boolean;
  delay?: number;
  styles?: StyleXStyles;
}

type TextAppearanceObservation = {
  listeners: Set<() => void>;
  dispose(): void;
};
const textAppearanceObservations = new WeakMap<Document, TextAppearanceObservation>();

function observeTextAppearance(document: Document, measure: () => void): () => void {
  let observation = textAppearanceObservations.get(document);
  if (!observation) {
    const listeners = new Set<() => void>();
    const notify = () => listeners.forEach((listener) => listener());
    const appearance = new MutationObserver(notify);
    appearance.observe(document.documentElement, { attributeFilter: ["style"] });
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

function textBoxClipsContent(node: HTMLElement): boolean {
  const { clientHeight, clientWidth, scrollHeight, scrollWidth } = node;
  return (
    (clientHeight > 0 && scrollHeight > clientHeight) ||
    (clientWidth > 0 && scrollWidth > clientWidth)
  );
}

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

export function TooltipProvider({ children }: TooltipProviderProps) {
  return (
    <TooltipPrimitive.Provider delay={250} closeDelay={0} timeout={150}>
      {children}
    </TooltipPrimitive.Provider>
  );
}

export function Tooltip({
  label,
  side,
  align,
  sideOffset,
  delayDuration,
  disabled,
  canOpen,
  actionsRef,
  children,
}: Props) {
  if (label == null || label === "") return <>{children}</>;
  return (
    <RichTooltip
      trigger={children}
      side={side}
      align={align}
      sideOffset={sideOffset}
      delay={delayDuration}
      disabled={disabled}
      canOpen={canOpen}
      actionsRef={actionsRef}
      styles={tip.label}
    >
      {label}
    </RichTooltip>
  );
}

export function RichTooltip({
  trigger,
  children,
  side = "top",
  align,
  sideOffset = 6,
  delay,
  disabled,
  canOpen,
  actionsRef,
  styles,
}: RichTooltipProps) {
  const retirement = useHiddenRootRetirement<
    TooltipActions,
    TooltipPrimitive.Root.ChangeEventDetails
  >({
    actionsRef,
    onOpenChange: (open, details) => {
      if (open && canOpen && (!details.trigger || !canOpen(details.trigger)))
        details.cancel();
    },
  });
  const { portalRef } = useHiddenPopupRelease();
  const popup = stylex.props(FLOATING_TIP, type.uiSm, tip.measure, styles);
  return (
    <TooltipPrimitive.Root disabled={disabled} {...retirement}>
      <TooltipPrimitive.Trigger render={trigger} delay={delay} />
      <TooltipPrimitive.Portal ref={portalRef}>
        <TooltipPrimitive.Positioner
          {...stylex.props(FLOATING_LAYER, tip.layer)}
          side={side}
          align={align}
          sideOffset={sideOffset}
        >
          <TooltipPrimitive.Popup role="tooltip" {...popup}>
            {children}
          </TooltipPrimitive.Popup>
        </TooltipPrimitive.Positioner>
      </TooltipPrimitive.Portal>
    </TooltipPrimitive.Root>
  );
}
