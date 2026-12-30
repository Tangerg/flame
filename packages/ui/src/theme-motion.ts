import { MotionConfigContext, type Transition } from "motion/react";
import { use, useSyncExternalStore } from "react";

type Pace = "fast" | "med" | "slow";

function read(name: string): string {
  if (typeof document === "undefined") return "";
  return getComputedStyle(document.documentElement)
    .getPropertyValue(name)
    .trim();
}

/** A duration of the theme. It is 0 for a reader who turned motion off. */
export function themeMs(pace: Pace): number {
  return Number.parseFloat(read(`--dur-${pace}`)) * 1000 || 0;
}

/** For `Element.animate`. */
export function themeTiming(pace: Pace) {
  return { duration: themeMs(pace), easing: read("--ease-state") };
}

function eased(pace: Pace): Transition {
  return {
    get duration() {
      return themeMs(pace) / 1000;
    },
    get ease() {
      const [x1, y1, x2, y2] =
        read("--ease-out")
          .match(/-?[\d.]+/g)
          ?.map(Number) ?? [];
      return x1 === undefined ? undefined : ([x1, y1!, x2!, y2!] as const);
    },
  };
}

/** For Motion's components. Each reads the theme when its animation starts. */
export const themeTransition = {
  fast: eased("fast"),
  med: eased("med"),
  slow: eased("slow"),
};

const reduced = "(prefers-reduced-motion: reduce)";
function subscribe(listener: () => void) {
  const query = window.matchMedia(reduced);
  query.addEventListener("change", listener);
  return () => query.removeEventListener("change", listener);
}
function prefersReduced() {
  return window.matchMedia(reduced).matches;
}

/** For what works differently without motion. A mere duration is 0 then by itself. */
export function useMotionDisabled() {
  const { reducedMotion, skipAnimations } = use(MotionConfigContext);
  const system = useSyncExternalStore(subscribe, prefersReduced, () => true);
  return (
    !!skipAnimations ||
    reducedMotion === "always" ||
    (reducedMotion !== "never" && system)
  );
}
