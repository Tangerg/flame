import { motion } from "motion/react";
import { useState } from "react";
import { useMotion } from "@/lib/motion";

/** A name that can arrive while its place is on screen is written out from the start edge. */
export function ArrivingText({ children }: { children: string }) {
  const { placementTransition } = useMotion();
  const [first] = useState(children);
  return (
    <motion.span
      key={children}
      initial={children !== first && { clipPath: "inset(0 100% 0 0)", opacity: 0.4 }}
      animate={{ clipPath: "inset(0 0% 0 0)", opacity: 1 }}
      transition={placementTransition}
    >
      {children}
    </motion.span>
  );
}
