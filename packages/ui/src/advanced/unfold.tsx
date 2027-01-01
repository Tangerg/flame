import { useLayoutEffect, useRef, type ComponentPropsWithoutRef } from "react";
import { themeTiming } from "../theme-motion";

export function unfold(element: HTMLElement) {
  const style = getComputedStyle(element);
  // The gap that its column adds for it opens along.
  const { rowGap } = getComputedStyle(element.parentElement!);
  element.animate(
    {
      height: ["0px", style.height],
      minHeight: ["0px", style.minHeight],
      paddingBlock: ["0px", style.paddingBlock],
      marginBlockStart: [
        `${-(parseFloat(rowGap) || 0)}px`,
        style.marginBlockStart,
      ],
      overflowY: ["clip", "clip"],
    },
    themeTiming("med"),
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
  const filled = Boolean(children);
  const drawn = useRef(filled);
  useLayoutEffect(() => {
    if (filled && !drawn.current) unfold(box.current!);
    drawn.current = filled;
  }, [filled]);
  if (!filled) return null;
  return (
    <div {...props} ref={box}>
      {children}
    </div>
  );
}
