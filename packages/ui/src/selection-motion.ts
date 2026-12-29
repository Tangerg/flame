import { MotionConfigContext, type Transition } from "motion/react";
import { use, useSyncExternalStore } from "react";

const reduced = "(prefers-reduced-motion: reduce)";
function subscribe(listener: () => void) {
  const query = window.matchMedia(reduced);
  query.addEventListener("change", listener);
  return () => query.removeEventListener("change", listener);
}
function prefersReduced() {
  return window.matchMedia(reduced).matches;
}

// A running interaction must notice a preference change without a remount.
export function useMotionDisabled() {
  const { reducedMotion, skipAnimations } = use(MotionConfigContext);
  const system = useSyncExternalStore(subscribe, prefersReduced, () => true);
  return (
    !!skipAnimations ||
    reducedMotion === "always" ||
    (reducedMotion !== "never" && system)
  );
}

export function selectionDurationMs(
  speed: "fast" | "med" | "slow" = "slow",
): number {
  if (typeof document === "undefined") return 0;
  const tokens = getComputedStyle(document.documentElement);
  const milliseconds = Number.parseFloat(
    tokens.getPropertyValue("--dur-" + speed + "-base"),
  );
  const scale = Number.parseFloat(tokens.getPropertyValue("--motion-scale"));
  return Number.isFinite(milliseconds) && Number.isFinite(scale)
    ? Math.max(0, milliseconds * scale)
    : 0;
}

export const selectionTransition: Transition = {
  type: "spring",
  bounce: 0,
  get duration() {
    return selectionDurationMs() / 1000;
  },
};

export const reducedSelectionTransition: Transition = { duration: 0 };
