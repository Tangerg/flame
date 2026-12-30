import { useLayoutEffect, useRef, type RefObject } from "react";
import { useAppearanceProjection, useMotionScale } from "@/lib/appearance";

/** Marks text inside a surface that changes its width, so that its lines break only once. */
export const KEEPS_LINES = { "data-keeps-lines": "" };

/**
 * Carries a surface to the size of its next step, with its end edge in place. Typing and
 * resizing by hand within a step take effect at once. Content that adapts to every size in
 * between need not be clipped, and content that is wider than its surface only in its height.
 */
export function useStepResize<Surface extends HTMLElement = HTMLDivElement>(
  step: string,
  { clips = true }: { clips?: boolean | "block" } = {},
): RefObject<Surface | null> {
  const surface = useRef<Surface>(null);
  const painted = useRef({ width: 0, height: 0 });
  const appearance = useAppearanceProjection();
  const scale = useMotionScale();
  useLayoutEffect(() => {
    const node = surface.current;
    if (!node || !scale) return;
    // A change starts at the last painted size, even one that turns another back half way.
    const observer = new ResizeObserver(([entry]) => {
      const { inlineSize: width, blockSize: height } = entry!.borderBoxSize[0]!;
      painted.current = { width, height };
    });
    observer.observe(node);
    const from = painted.current;
    const to = node.getBoundingClientRect();
    const wider = to.width - from.width;
    const animations: Animation[] = [];
    let frame: number | undefined;
    if (from.height && (Math.abs(wider) > 1 || Math.abs(to.height - from.height) > 1)) {
      // Resizing moves the surrounding transcript too. Ease into the motion.
      const timing = {
        duration: appearance.read().motion.mediumMs * scale,
        easing: getComputedStyle(node).getPropertyValue("--ease-state").trim(),
        fill: "backwards" as const,
      };
      if (Math.abs(wider) > 1) {
        for (const text of node.querySelectorAll("[data-keeps-lines]")) {
          const { width } = getComputedStyle(text);
          animations.push(text.animate({ width: [width, width] }, timing));
        }
      }
      animations.push(
        node.animate(
          {
            width: [`${from.width}px`, `${to.width}px`],
            maxWidth: ["none", "none"],
            marginInlineStart: [`${wider}px`, "0px"],
            height: [`${from.height}px`, `${to.height}px`],
            ...(clips && { overflow: Array(2).fill(clips === "block" ? "visible clip" : "clip") }),
          },
          timing,
        ),
      );
      // A long transcript can spend much of the transition in the same
      // commit. Hold the old geometry until the first paint is available.
      frame = requestAnimationFrame(() => {
        const start = performance.now();
        for (const animation of animations) {
          animation.startTime = start;
        }
      });
    }
    return () => {
      observer.disconnect();
      if (frame !== undefined) cancelAnimationFrame(frame);
      for (const animation of animations) {
        animation.cancel();
      }
    };
  }, [step, clips, appearance, scale]);
  return surface;
}
