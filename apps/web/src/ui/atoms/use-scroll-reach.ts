import { useCallback, useLayoutEffect, useRef, useState } from "react";
import { type RefCallback } from "react";
function allowsScrolling(overflow: string): boolean {
  return overflow === "auto" || overflow === "scroll";
}

export function useScrollReach(
  trackViewport?: (node: HTMLElement) => { measure(): void; disconnect(): void },
): {
  props: { ref: RefCallback<HTMLElement>; tabIndex: 0 | undefined };
  vertical: boolean;
} {
  const nodeRef = useRef<HTMLElement | null>(null);
  const [reach, setReach] = useState({ horizontal: false, vertical: false });

  const measure = useCallback(() => {
    const node = nodeRef.current;
    if (!node) return;
    const style = getComputedStyle(node);
    const horizontal = allowsScrolling(style.overflowX) && node.scrollWidth > node.clientWidth + 1;
    const vertical = allowsScrolling(style.overflowY) && node.scrollHeight > node.clientHeight + 1;
    setReach((prev) =>
      prev.horizontal === horizontal && prev.vertical === vertical
        ? prev
        : { horizontal, vertical },
    );
  }, []);

  useLayoutEffect(measure);

  const ref = useCallback(
    (node: HTMLElement | null) => {
      nodeRef.current = node;
      if (!node) return;
      const tracking = trackViewport?.(node);
      const update = () => {
        tracking?.measure();
        measure();
      };
      const observer = new ResizeObserver(update);
      observer.observe(node);
      let observed = new Set<Element>();
      const observe = () => {
        const next = new Set(node.children);
        for (const child of observed) {
          if (!next.has(child)) observer.unobserve(child);
        }
        for (const child of next) {
          if (!observed.has(child)) observer.observe(child);
        }
        observed = next;
        update();
      };
      const content = new MutationObserver(observe);
      content.observe(node, { childList: true, characterData: true, subtree: true });
      observe();
      return () => {
        observer.disconnect();
        content.disconnect();
        tracking?.disconnect();
        if (nodeRef.current === node) nodeRef.current = null;
      };
    },
    [measure, trackViewport],
  );

  return {
    props: { ref, tabIndex: reach.horizontal || reach.vertical ? 0 : undefined },
    vertical: reach.vertical,
  };
}
