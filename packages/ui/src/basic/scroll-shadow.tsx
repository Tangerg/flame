import { clsx } from "clsx";
import {
  useEffect,
  type ComponentPropsWithoutRef,
  type CSSProperties,
  type RefObject,
} from "react";
import {
  scrollShadowClassName,
  type ScrollShadowVariants,
} from "./scroll-shadow.styles";

export interface ScrollShadowProps
  extends Omit<ComponentPropsWithoutRef<"div">, "size">, ScrollShadowVariants {
  ref: RefObject<HTMLDivElement | null>;
  size?: number;
  "data-scroll-shadow-mode"?: "auto" | "controlled";
}

export function ScrollShadow({
  className,
  hideScrollBar = false,
  orientation = "vertical",
  ref,
  size = 40,
  style,
  variant = "fade",
  "data-scroll-shadow-mode": mode = "auto",
  ...props
}: ScrollShadowProps) {
  useScrollEdges(ref, orientation === "vertical");
  return (
    <div
      ref={ref}
      data-orientation={orientation}
      data-scroll-shadow-mode={mode}
      data-scroll-shadow-size={size}
      data-slot="scroll-shadow"
      style={{ "--scroll-shadow-size": `${size}px`, ...style } as CSSProperties}
      {...props}
      className={clsx(
        scrollShadowClassName(
          { hideScrollBar, orientation, variant },
          mode === "auto",
        ),
        className,
      )}
    />
  );
}

// Content can grow inside a fixed box without firing resize or scroll, so the subtree is
// observed too; measuring on render instead would force a layout read per render.
function useScrollEdges(
  ref: RefObject<HTMLDivElement | null>,
  vertical: boolean,
) {
  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    let frame: number | null = null;
    let previous = "";
    const check = () => {
      const start = vertical ? el.scrollTop : Math.abs(el.scrollLeft);
      const scrollSize = vertical ? el.scrollHeight : el.scrollWidth;
      const clientSize = vertical ? el.clientHeight : el.clientWidth;
      const before = start > 0;
      const after = start + clientSize < scrollSize - 1;
      const next = `${before}:${after}`;
      if (next === previous) return;
      previous = next;
      if (frame !== null) cancelAnimationFrame(frame);
      frame = requestAnimationFrame(() => {
        frame = null;
        const [from, to, both] = vertical
          ? (["topScroll", "bottomScroll", "topBottomScroll"] as const)
          : (["leftScroll", "rightScroll", "leftRightScroll"] as const);
        if (before && after) {
          el.dataset[both] = "true";
          delete el.dataset[from];
          delete el.dataset[to];
        } else {
          el.dataset[from] = String(before);
          el.dataset[to] = String(after);
          delete el.dataset[both];
        }
      });
    };
    check();
    el.addEventListener("scroll", check, { passive: true });
    const resize = new ResizeObserver(check);
    resize.observe(el);
    const mutation = new MutationObserver(check);
    mutation.observe(el, {
      attributeFilter: ["class", "style"],
      attributes: true,
      characterData: true,
      childList: true,
      subtree: true,
    });
    return () => {
      el.removeEventListener("scroll", check);
      resize.disconnect();
      mutation.disconnect();
      if (frame !== null) cancelAnimationFrame(frame);
    };
  }, [ref, vertical]);
}
