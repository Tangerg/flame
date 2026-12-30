import { useLayoutEffect, useRef, type ComponentPropsWithoutRef } from "react";
import { selectionDurationMs, useMotionDisabled } from "../selection-motion";

export function unfold(element: HTMLElement) {
  const style = getComputedStyle(element);
  element.animate(
    {
      height: ["0px", style.height],
      paddingBlock: ["0px", style.paddingBlock],
      overflowY: ["clip", "clip"],
    },
    {
      duration: selectionDurationMs("med"),
      easing: style.getPropertyValue("--ease-state").trim(),
    },
  );
}

/**
 * Takes its room by and by when something comes in, so that what makes way for it
 * glides along. What is there from the start just stands there.
 */
export function Unfold({
  children,
  ...props
}: ComponentPropsWithoutRef<"div">) {
  const box = useRef<HTMLDivElement>(null);
  const still = useMotionDisabled();
  const filled = Boolean(children);
  const drawn = useRef(filled);
  useLayoutEffect(() => {
    if (filled && !drawn.current && !still) unfold(box.current!);
    drawn.current = filled;
  }, [filled, still]);
  if (!filled) return null;
  return (
    <div {...props} ref={box}>
      {children}
    </div>
  );
}
