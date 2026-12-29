import { selectionTransition } from "@flame/ui";
import type { Transition } from "motion/react";
import { useMemo } from "react";
import { useAppearanceProjection, type AppearanceProjection } from "./appearance";

type Pace = "fastMs" | "mediumMs" | "slowMs";

function createMotion(appearance: AppearanceProjection) {
  function secondsAt(pace: Pace): number {
    const { motion, motionScale } = appearance.read();
    return (motion[pace] / 1000) * motionScale;
  }

  // Components keep these objects, so each animation reads the motion settings when it starts.
  function scaled(pace: Pace): Transition {
    return {
      get duration() {
        return secondsAt(pace);
      },
      get ease() {
        return appearance.read().motion.easeOut;
      },
    };
  }

  function scaledSpring(pace: Pace): Transition {
    return {
      type: "spring",
      bounce: 0,
      get duration() {
        return secondsAt(pace);
      },
    };
  }

  const disclosureTransition: Transition = scaled("mediumMs");

  const disclosureExitTransition: Transition = scaled("fastMs");

  const glyphSwapTransition: Transition = scaledSpring("slowMs");

  const placementTransition: Transition = scaled("slowMs");

  const enterUp = {
    initial: { y: 6 },
    animate: { y: 0 },
    transition: disclosureTransition,
  };

  // The message that opens a conversation has no scrolling list to carry it.
  const openingUp = {
    initial: { opacity: 0, y: 48 },
    animate: { opacity: 1, y: 0 },
    transition: placementTransition,
  };

  return {
    disclosureTransition,
    disclosureExitTransition,
    glyphSwapTransition,
    placementTransition,
    enterUp,
    openingUp,
  };
}

export function useMotion() {
  const appearance = useAppearanceProjection();
  return useMemo(() => createMotion(appearance), [appearance]);
}

/**
 * Transcript rows sit inside a masked scroller. Animate their painted position
 * without fading or transforming the whole surface into a composited layer.
 */
export const stepEnter = {
  initial: { top: 4 },
  animate: { top: 0 },
  transition: selectionTransition,
};
