import { useCallback, useState, type RefCallback } from "react";

function allowsScrolling(overflow: string): boolean {
  return overflow === "auto" || overflow === "scroll";
}

export function useScrollReach(
  trackViewport?: (node: HTMLElement) => {
    measure(): void;
    disconnect(): void;
  },
): {
  props: { ref: RefCallback<HTMLElement>; tabIndex: 0 | undefined };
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

        const style = getComputedStyle(node);
        const horizontal =
          allowsScrolling(style.overflowX) &&
          node.scrollWidth > node.clientWidth + 1;
        const vertical =
          allowsScrolling(style.overflowY) &&
          node.scrollHeight > node.clientHeight + 1;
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
    [trackViewport],
  );

  return {
    props: {
      ref,
      tabIndex: reach.horizontal || reach.vertical ? 0 : undefined,
    },
    vertical: reach.vertical,
  };
}
