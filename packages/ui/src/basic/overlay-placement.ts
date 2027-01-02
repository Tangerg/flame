type Side = "top" | "bottom" | "left" | "right" | "inline-start" | "inline-end";
type Align = "start" | "center" | "end";
type Edge = "top" | "bottom" | "left" | "right" | "start" | "end";

/** The side of the control to open on, and the edge of it to line up with. */
export type OverlayPlacement = Edge | `${Edge} ${Edge}`;

const SIDE: Record<Edge, Side> = {
  top: "top",
  bottom: "bottom",
  left: "left",
  right: "right",
  start: "inline-start",
  end: "inline-end",
};

// Along the cross axis, a physical edge names the same end as a logical one.
const ALIGN: Record<Edge, Align> = {
  top: "start",
  left: "start",
  start: "start",
  bottom: "end",
  right: "end",
  end: "end",
};

const LAYER = { zIndex: "var(--layer-overlay)" };

/** Every popup stands at the same distance from the control that opens it. */
export function besideTrigger(placement: OverlayPlacement) {
  const [side, cross] = placement.split(" ") as [Edge, Edge | undefined];
  return {
    side: SIDE[side],
    align: cross ? ALIGN[cross] : ("center" as const),
    sideOffset: 6,
    style: LAYER,
  };
}

/** A context menu opens with the pointer at its corner, just outside of the first row. */
export const atPointer = {
  side: "bottom",
  align: "start",
  sideOffset: -5,
  alignOffset: 2,
  style: LAYER,
} as const;

/** A submenu clears the inset of its menu, and its first row is level with the item. */
export const besideItem = {
  side: "inline-end",
  align: "start",
  sideOffset: 8,
  alignOffset: -4,
  style: LAYER,
} as const;
