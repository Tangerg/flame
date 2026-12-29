import { useCallback, useState, type RefCallback } from "react";

function allowsScrolling(overflow: string): boolean {
  return overflow === "auto" || overflow === "scroll";
}

// Integer scroll and layout sizes can disagree by one pixel at an exact fit.
export function hasScrollRange(content: number, viewport: number): boolean {
  return content > viewport + 1;
}

export function useScrollReach(
  trackViewport?: (node: HTMLElement) => {
    measure(): void;
    disconnect(): void;
  },
  overflow: "css" | "content" = "css",
): {
  props: { ref: RefCallback<HTMLElement>; tabIndex: 0 | undefined };
  horizontal: boolean;
  vertical: boolean;
} {
  const [reach, setReach] = useState({ horizontal: false, vertical: false });

  const ref = useCallback(
    (node: HTMLElement | null) => {
      if (!node) return;
      // Tracking starts by reading layout, so it waits for the first post-layout notification
      // instead of forcing one while a streamed table mounts.
      let tracking: ReturnType<NonNullable<typeof trackViewport>> | undefined;
      const update = () => {
        if (tracking) tracking.measure();
        else tracking = trackViewport?.(node);

        // When the reader sets overflow from these measurements, the
        // previous overflow style must not hide newly arriving content.
        const style = overflow === "css" ? getComputedStyle(node) : null;
        const horizontal =
          (!style || allowsScrolling(style.overflowX)) &&
          hasScrollRange(node.scrollWidth, node.clientWidth);
        const vertical =
          (!style || allowsScrolling(style.overflowY)) &&
          hasScrollRange(node.scrollHeight, node.clientHeight);
        setReach((prev) =>
          prev.horizontal === horizontal && prev.vertical === vertical
            ? prev
            : { horizontal, vertical },
        );
      };
      const observer = new ResizeObserver(update);
      const observe = () => {
        observer.observe(node);
        for (const child of node.children) observer.observe(child);
      };
      let frame: number | undefined;
      const content = new MutationObserver((changes) => {
        // A detached child reports zero size in the current resize cycle.
        // Retire it immediately, but start new observations in the next frame.
        for (const { target, removedNodes } of changes) {
          if (target !== node) continue;
          for (const child of removedNodes)
            if (child instanceof Element) observer.unobserve(child);
        }
        if (frame !== undefined) return;
        frame = requestAnimationFrame(() => {
          frame = undefined;
          observer.disconnect();
          observe();
        });
      });
      content.observe(node, {
        childList: true,
        characterData: true,
        subtree: true,
        attributeFilter: ["class", "style"],
      });
      observe();
      return () => {
        if (frame !== undefined) cancelAnimationFrame(frame);
        observer.disconnect();
        content.disconnect();
        tracking?.disconnect();
      };
    },
    [trackViewport, overflow],
  );

  return {
    props: {
      ref,
      tabIndex: reach.horizontal || reach.vertical ? 0 : undefined,
    },
    horizontal: reach.horizontal,
    vertical: reach.vertical,
  };
}
