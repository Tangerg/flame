import {
  autoUpdate,
  flip,
  hide,
  offset,
  shift,
  size,
  useFloating,
} from "@floating-ui/react-dom";
import type { CSSProperties, MouseEvent } from "react";

type Side = "top" | "bottom" | "left" | "right";

export type LayerPlacement = Side | `${Side}-start` | `${Side}-end`;

/** An element, or a place of its own such as a passage. */
export interface LayerAnchor {
  getBoundingClientRect(): DOMRect;
  /** What the place moves with. */
  contextElement?: Element;
}

const EDGE = 6;
const OPPOSITE = {
  top: "bottom",
  bottom: "top",
  left: "right",
  right: "left",
} as const;
const ALIGN = { start: "left", end: "right" } as const;

export function layerSide(placement: LayerPlacement) {
  return placement.split("-")[0] as keyof typeof OPPOSITE;
}

// It grows out of the anchor, as Base UI's popups do.
function transformOrigin(placement: LayerPlacement): string {
  const align = placement.split("-")[1] as keyof typeof ALIGN | undefined;
  return `${OPPOSITE[layerSide(placement)]} ${align ? ALIGN[align] : "center"}`;
}

export interface AnchoredLayer {
  placement: LayerPlacement;
  isPositioned: boolean;
  /** The anchor has left its scroll container. */
  isAnchorHidden: boolean;
  /** For the element that floats. */
  layer: {
    ref(element: HTMLElement | null): void;
    style: CSSProperties;
    onMouseDown(event: MouseEvent): void;
  };
}

/**
 * Floats beside an anchor while the focus and the selection stay where the reader
 * has them. It tells the same lengths as Base UI's positioners.
 */
export function useAnchoredLayer({
  anchor,
  placement: preferred,
  fallbackPlacements,
  gap,
  boundary,
}: {
  anchor: LayerAnchor;
  placement: LayerPlacement;
  fallbackPlacements?: LayerPlacement[];
  gap: number | ((placement: LayerPlacement) => number);
  /** Keeps it within this, as well as within the window. */
  boundary?: Element | null;
}): AnchoredLayer {
  const limits = { boundary: boundary ?? [], padding: EDGE };
  const floating = useFloating({
    elements: { reference: anchor },
    strategy: "fixed",
    placement: preferred,
    whileElementsMounted: autoUpdate,
    middleware: [
      offset(typeof gap === "number" ? gap : (state) => gap(state.placement)),
      flip({ ...limits, fallbackPlacements }),
      shift(limits),
      size({
        ...limits,
        apply({ availableWidth, availableHeight, elements, rects }) {
          const { style } = elements.floating;
          style.setProperty("--anchor-width", `${rects.reference.width}px`);
          style.setProperty("--available-width", `${availableWidth}px`);
          style.setProperty("--available-height", `${availableHeight}px`);
        },
      }),
      hide(),
    ],
  });
  const { placement, isPositioned, middlewareData } = floating;
  const isAnchorHidden = !!middlewareData.hide?.referenceHidden;
  return {
    placement,
    isPositioned,
    isAnchorHidden,
    layer: {
      ref: floating.refs.setFloating,
      style: {
        ...floating.floatingStyles,
        zIndex: "var(--layer-overlay)",
        visibility: isPositioned && !isAnchorHidden ? "visible" : "hidden",
        "--transform-origin": transformOrigin(placement),
      } as CSSProperties,
      onMouseDown: (event: MouseEvent) => event.preventDefault(),
    },
  };
}
