import * as stylex from "@stylexjs/stylex";
import { useState } from "react";
import { motion } from "../tokens.stylex";

const fromLeft = stylex.keyframes({
  from: { clipPath: "inset(0 100% 0 0)", opacity: 0.4 },
  to: { clipPath: "inset(0)" },
});
const fromRight = stylex.keyframes({
  from: { clipPath: "inset(0 0 0 100%)", opacity: 0.4 },
  to: { clipPath: "inset(0)" },
});

const styles = stylex.create({
  arriving: {
    animationName: { default: fromLeft, ":dir(rtl)": fromRight },
    animationTimingFunction: motion.easeOut,
    animationDuration: {
      default: "var(--dur-slow, 0ms)",
      "@media (prefers-reduced-motion: reduce)": "0s",
    },
  },
});

export function ArrivingText({ children }: { children: string }) {
  const [first] = useState(children);
  return (
    <span
      key={children}
      {...stylex.props(children !== first && styles.arriving)}
    >
      {children}
    </span>
  );
}
