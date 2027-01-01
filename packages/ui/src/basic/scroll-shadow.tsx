import * as stylex from "@stylexjs/stylex";
import { clsx } from "clsx";
import type { ComponentPropsWithRef, CSSProperties } from "react";

const start: string = "--scroll-shadow-start";
const end: string = "--scroll-shadow-end";
const size = "var(--scroll-shadow-size)";
const endSize = "var(--scroll-shadow-end-size)";

// WebKit does not read a length in a keyframe again when it changes, so these are shares of it.
const leave = stylex.keyframes({
  from: { [start]: "0" },
  to: { [start]: "1" },
});
const arrive = stylex.keyframes({
  from: { [end]: "1" },
  to: { [end]: "0" },
});
const startFade = `var(${start}) * ${size}`;
const endFade = `var(${end}) * ${endSize}`;

const styles = stylex.create({
  base: {
    "@layer components": {
      "--scroll-shadow-bar": "10px",
      "--scroll-shadow-clear": 0,
      position: "relative",
      // Painting the scrollbar's lane over the full fade avoids a seam at fractional pixel
      // ratios.
      maskImage: `linear-gradient(var(--scroll-shadow-direction), transparent calc(${startFade} * var(--scroll-shadow-clear)), #000 calc(${startFade}), #000 calc(100% - ${endFade}), transparent calc(100% - ${endFade} * var(--scroll-shadow-clear))), linear-gradient(#000, #000)`,
      maskRepeat: "no-repeat",
      animationName: `${leave}, ${arrive}`,
      animationTimingFunction: "linear",
      animationFillMode: "both",
      // It follows the reader's own scrolling, so it stays when motion is off. A duration of
      // zero would hold it at its end.
      animationDuration: "auto !important",
      animationRange: `0px ${size}, calc(100% - ${endSize}) 100%`,
    },
  },
  vertical: {
    "@layer components": {
      "--scroll-shadow-direction": "to bottom",
      overflowY: "auto",
      scrollPaddingBlock: `${size} ${endSize}`,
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
      scrollPaddingInline: `${size} ${endSize}`,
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

interface ScrollShadowLook<Length> {
  orientation?: "horizontal" | "vertical";
  hideScrollBar?: boolean;
  /** Length of the fade, which a revealed item also stays clear of. */
  size: Length;
  /** Shows nothing in the outer half of a fade, where a control lies over it. */
  clear?: boolean;
}

/** The fades of `ScrollShadow` for a scroller that is not a part of this library. */
export function scrollShadow({
  clear = false,
  hideScrollBar = false,
  orientation = "vertical",
  size,
  endSize = size,
}: ScrollShadowLook<string> & { endSize?: string }) {
  const { className } = stylex.props(
    styles.base,
    styles[orientation],
    hideScrollBar && styles.hiddenBar,
    clear && styles.clear,
  );
  const style = {
    "--scroll-shadow-size": size,
    "--scroll-shadow-end-size": endSize,
  } as CSSProperties;
  return { className, style };
}

export type ScrollShadowProps = ComponentPropsWithRef<"div"> &
  Partial<ScrollShadowLook<number>>;

/** Fades its content at each edge past which there is more. */
export function ScrollShadow({
  className,
  clear,
  hideScrollBar,
  orientation,
  size = 40,
  style,
  ...props
}: ScrollShadowProps) {
  const shadow = scrollShadow({
    clear,
    hideScrollBar,
    orientation,
    size: `${size}px`,
  });
  return (
    <div
      data-slot="scroll-shadow"
      {...props}
      style={{ ...shadow.style, ...style }}
      className={clsx(shadow.className, className)}
    />
  );
}
