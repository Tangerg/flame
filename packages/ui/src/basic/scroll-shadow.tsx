import * as stylex from "@stylexjs/stylex";
import { clsx } from "clsx";
import type { ComponentPropsWithRef, CSSProperties } from "react";

const start: string = "--scroll-shadow-start";
const end: string = "--scroll-shadow-end";
const size = "var(--scroll-shadow-size)";

const leave = stylex.keyframes({
  from: { [start]: "0px" },
  to: { [start]: size },
});
const arrive = stylex.keyframes({
  from: { [end]: size },
  to: { [end]: "0px" },
});

const styles = stylex.create({
  base: {
    "@layer components": {
      "--scroll-shadow-bar": "10px",
      "--scroll-shadow-clear": 0,
      position: "relative",
      // Painting the scrollbar's lane over the full fade avoids a seam at fractional pixel
      // ratios.
      maskImage: `linear-gradient(var(--scroll-shadow-direction), transparent calc(var(${start}) * var(--scroll-shadow-clear)), #000 var(${start}), #000 calc(100% - var(${end})), transparent calc(100% - var(${end}) * var(--scroll-shadow-clear))), linear-gradient(#000, #000)`,
      maskRepeat: "no-repeat",
      animationName: `${leave}, ${arrive}`,
      animationTimingFunction: "linear",
      animationFillMode: "both",
      // It follows the reader's own scrolling, so it stays when motion is off. A duration of
      // zero would hold it at its end.
      animationDuration: "auto !important",
      animationRange: `0px ${size}, calc(100% - ${size}) 100%`,
    },
  },
  vertical: {
    "@layer components": {
      "--scroll-shadow-direction": "to bottom",
      overflowY: "auto",
      scrollPaddingBlock: size,
      maskPosition: "left top, right top",
      maskSize: "100% 100%, var(--scroll-shadow-bar) 100%",
      animationTimeline: "scroll(self block)",
    },
  },
  horizontal: {
    "@layer components": {
      "--scroll-shadow-direction": {
        default: "to right",
        ":dir(rtl)": "to left",
      },
      overflowX: "auto",
      scrollPaddingInline: size,
      maskPosition: "left top, left bottom",
      maskSize: "100% 100%, 100% var(--scroll-shadow-bar)",
      animationTimeline: "scroll(self inline)",
    },
  },
  hiddenBar: {
    "@layer components": {
      "--scroll-shadow-bar": "0px",
      scrollbarWidth: "none",
    },
  },
  clear: { "@layer components": { "--scroll-shadow-clear": 0.5 } },
});

export interface ScrollShadowProps extends ComponentPropsWithRef<"div"> {
  orientation?: "horizontal" | "vertical";
  hideScrollBar?: boolean;
  /** Length of the fade, which a revealed item also stays clear of. */
  size?: number;
  /** Shows nothing in the outer half of a fade, where a control lies over it. */
  clear?: boolean;
}

/** Fades its content at each edge past which there is more. */
export function ScrollShadow({
  className,
  clear = false,
  hideScrollBar = false,
  orientation = "vertical",
  size = 40,
  style,
  ...props
}: ScrollShadowProps) {
  return (
    <div
      data-slot="scroll-shadow"
      {...props}
      style={{ "--scroll-shadow-size": `${size}px`, ...style } as CSSProperties}
      className={clsx(
        stylex.props(
          styles.base,
          styles[orientation],
          hideScrollBar && styles.hiddenBar,
          clear && styles.clear,
        ).className,
        className,
      )}
    />
  );
}
