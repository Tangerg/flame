import {
  autoUpdate,
  flip,
  hide,
  offset,
  shift,
  size,
  useFloating,
  type Placement,
  type VirtualElement,
} from "@floating-ui/react-dom";
import type { CSSProperties, MouseEvent } from "react";

export type LayerPlacement = Placement;

const EDGE = 6;
const OPPOSITE = {
  top: "bottom",
  bottom: "top",
  left: "right",
  right: "left",
} as const;
const ALIGN = { start: "left", end: "right" } as const;

export function layerSide(placement: Placement) {
  return placement.split("-")[0] as keyof typeof OPPOSITE;
}

// It grows out of the anchor, as Base UI's popups do.
function transformOrigin(placement: Placement): string {
  const align = placement.split("-")[1] as keyof typeof ALIGN | undefined;
  return `${OPPOSITE[layerSide(placement)]} ${align ? ALIGN[align] : "center"}`;
}

export interface AnchoredLayer {
  placement: Placement;
  isPositioned: boolean;
  /** The anchor has left its scroll container. */
  isAnchorHidden: boolean;
  /** Measures again after the anchor moved within its element. */
  update(): void;
  /** For the element that floats. */
  layer: {
    ref(element: HTMLElement | null): void;
    style: CSSProperties;
    onMouseDown(event: MouseEvent): void;
  };
}

/**
 * Floats beside an anchor while the focus and the selection stay where the reader
 * has them. `--available-width` and `--available-height` tell how much room it has.
 */
export function useAnchoredLayer({
  anchor,
  placement: preferred,
  fallbackPlacements,
  gap,
  boundary,
}: {
  /** A place of its own, such as a passage. Its `contextElement` is followed. */
  anchor: VirtualElement;
  placement: Placement;
  fallbackPlacements?: Placement[];
  gap: number | ((placement: Placement) => number);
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
        apply({ availableWidth, availableHeight, elements }) {
          const { style } = elements.floating;
          style.setProperty("--available-width", `${availableWidth}px`);
          style.setProperty("--available-height", `${availableHeight}px`);
        },
      }),
      hide(),
    ],
  });
  const { placement, isPositioned, middlewareData, update } = floating;
  const isAnchorHidden = !!middlewareData.hide?.referenceHidden;
  return {
    placement,
    isPositioned,
    isAnchorHidden,
    update,
    layer: {
      ref: floating.refs.setFloating,
      style: {
        ...floating.floatingStyles,
        zIndex: "var(--z-index-overlay)",
        visibility: isPositioned && !isAnchorHidden ? "visible" : "hidden",
        "--transform-origin": transformOrigin(placement),
      } as CSSProperties,
      onMouseDown: (event: MouseEvent) => event.preventDefault(),
    },
  };
}
