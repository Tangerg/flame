import type { Popover } from "@base-ui/react/popover";

type Side = NonNullable<Popover.Positioner.Props["side"]>;
type Align = NonNullable<Popover.Positioner.Props["align"]>;
type Edge = "top" | "bottom" | "left" | "right" | "start" | "end";

/** React Aria's placement vocabulary, which HeroUI overlays expose. */
export type Placement = Edge | `${Edge} ${Edge}`;

const SIDE: Record<Edge, Side> = {
  top: "top",
  bottom: "bottom",
  left: "left",
  right: "right",
  start: "inline-start",
  end: "inline-end",
};

// Base UI aligns along the cross axis with start/end; a physical cross edge names the same end.
const ALIGN: Record<Edge, Align> = {
  top: "start",
  left: "start",
  start: "start",
  bottom: "end",
  right: "end",
  end: "end",
};

export function positionerPlacement(placement: Placement): {
  side: Side;
  align: Align;
} {
  const [side, cross] = placement.split(" ") as [Edge, Edge | undefined];
  return { side: SIDE[side], align: cross ? ALIGN[cross] : "center" };
}
