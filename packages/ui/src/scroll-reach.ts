import { useCallback, useState, type RefCallback } from "react";
import { onResize } from "./resize";

// Integer scroll and layout sizes can disagree by one pixel at an exact fit.
export function hasScrollRange(content: number, viewport: number): boolean {
  return content > viewport + 1;
}

/** How much of its content a scroller shows on each axis, where 1 is all of it. */
export interface ScrollShare {
  across: number;
  down: number;
}

export const SHOWS_ALL: ScrollShare = { across: 1, down: 1 };

const shareOf = (content: number, viewport: number) =>
  viewport > 0 && hasScrollRange(content, viewport) ? viewport / content : 1;

export const scrollShare = (scroller: HTMLElement): ScrollShare => ({
  across: shareOf(scroller.scrollWidth, scroller.clientWidth),
  down: shareOf(scroller.scrollHeight, scroller.clientHeight),
});

export const isSameShare = (one: ScrollShare, other: ScrollShare) =>
  one.across === other.across && one.down === other.down;

const allowsScrolling = (overflow: string) =>
  overflow === "auto" || overflow === "scroll";

function canScroll(node: HTMLElement): boolean {
  const { overflowX, overflowY } = getComputedStyle(node);
  const share = scrollShare(node);
  return (
    (allowsScrolling(overflowX) && share.across < 1) ||
    (allowsScrolling(overflowY) && share.down < 1)
  );
}

/** Makes a scroller a stop for the Tab key for as long as it has something to scroll. */
export function useScrollReach(): {
  ref: RefCallback<HTMLElement>;
  tabIndex: 0 | undefined;
} {
  const [reachable, setReachable] = useState(false);
  const ref = useCallback((node: HTMLElement | null) => {
    if (!node) return;
    const measure = () => {
      const next = canScroll(node);
      return () => setReachable(next);
    };
    let stop = onResize([node, ...node.children], measure);
    let frame: number | undefined;
    // Text that stands in the scroller itself has no box of its own that could be observed.
    const content = new MutationObserver(() => {
      if (frame !== undefined) return;
      frame = requestAnimationFrame(() => {
        frame = undefined;
        stop();
        stop = onResize([node, ...node.children], measure);
      });
    });
    content.observe(node, {
      childList: true,
      characterData: true,
      subtree: true,
      attributeFilter: ["class", "style"],
    });
    return () => {
      if (frame !== undefined) cancelAnimationFrame(frame);
      content.disconnect();
      stop();
    };
  }, []);
  return { ref, tabIndex: reachable ? 0 : undefined };
}
