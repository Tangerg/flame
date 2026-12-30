import * as stylex from "@stylexjs/stylex";

const startFadeProperty: string = "--scroll-shadow-start-fade";
const endFadeProperty: string = "--scroll-shadow-end-fade";
/** Room at a scrolled edge that shows nothing, for a control over it. */
const clear = "var(--scroll-shadow-clear, 0px)";
const startFade = stylex.keyframes({
  from: { [startFadeProperty]: "0px" },
  to: { [startFadeProperty]: "var(--scroll-shadow-size)" },
});
const endFade = stylex.keyframes({
  from: { [endFadeProperty]: "var(--scroll-shadow-size)" },
  to: { [endFadeProperty]: "0px" },
});

const styles = stylex.create({
  base: {
    "@layer components": {
      position: "relative",
      "--scroll-shadow-scrollbar-size": "10px",
      "--scroll-shadow-offset": "0px",
      "--scroll-shadow-auto-gradient": "initial",
      scrollbarWidth: "var(--scrollbar-width)",
      scrollbarColor: "var(--scrollbar-color)",
      scrollbarGutter: "var(--scrollbar-gutter)",
      // Painting the scrollbar lane over the full fade avoids a seam at fractional pixel ratios.
      maskImage:
        "linear-gradient(var(--scroll-shadow-auto-gradient, var(--scroll-shadow-edge-gradient))), linear-gradient(#000, #000)",
      maskRepeat: "no-repeat",
    },
  },
  vertical: {
    "@layer components": {
      overflowY: "auto",
      maskPosition: "left top, right top",
      maskSize: "100% 100%, var(--scroll-shadow-scrollbar-size) 100%",
      "--scroll-shadow-axis": "scroll(self block)",
      "--scroll-shadow-direction": "180deg",
      "--scroll-shadow-edge-gradient": {
        default: "initial",
        ':is([data-top-scroll="true"])':
          "0deg, #000 calc(100% - var(--scroll-shadow-size)), transparent",
        ':is([data-bottom-scroll="true"])':
          "180deg, #000 calc(100% - var(--scroll-shadow-size)), transparent",
        ':is([data-top-bottom-scroll="true"])':
          "180deg, transparent 0, #000 var(--scroll-shadow-size), #000 calc(100% - var(--scroll-shadow-size)), transparent",
      },
    },
  },
  horizontal: {
    "@layer components": {
      overflowX: "auto",
      maskPosition: "left top, left bottom",
      maskSize: "100% 100%, 100% var(--scroll-shadow-scrollbar-size)",
      "--scroll-shadow-axis": "scroll(self inline)",
      "--scroll-shadow-direction": { default: "90deg", ":dir(rtl)": "270deg" },
      "--scroll-shadow-edge-gradient": {
        default: "initial",
        ':is([data-left-scroll="true"])': `270deg, #000 calc(100% - var(--scroll-shadow-size)), transparent calc(100% - ${clear})`,
        ':is([data-left-scroll="true"]):dir(rtl)': `90deg, #000 calc(100% - var(--scroll-shadow-size)), transparent calc(100% - ${clear})`,
        ':is([data-right-scroll="true"])': `90deg, #000 calc(100% - var(--scroll-shadow-size)), transparent calc(100% - ${clear})`,
        ':is([data-right-scroll="true"]):dir(rtl)': `270deg, #000 calc(100% - var(--scroll-shadow-size)), transparent calc(100% - ${clear})`,
        ':is([data-left-right-scroll="true"])': `90deg, transparent ${clear}, #000 var(--scroll-shadow-size), #000 calc(100% - var(--scroll-shadow-size)), transparent calc(100% - ${clear})`,
      },
    },
  },
  auto: {
    "@layer components": {
      "@supports (animation-timeline: scroll(self))": {
        animationName: {
          default: `${startFade}, ${endFade}`,
          ':is([data-top-scroll="false"][data-bottom-scroll="false"], [data-left-scroll="false"][data-right-scroll="false"])':
            "none",
        },
        animationTimeline:
          "var(--scroll-shadow-axis), var(--scroll-shadow-axis)",
        animationTimingFunction: "linear",
        animationFillMode: "both",
        // It follows the reader's own scrolling, so it stays when motion is off. A
        // duration of zero would hold it at its end.
        animationDuration: "auto !important",
        animationRange:
          "var(--scroll-shadow-offset) calc(var(--scroll-shadow-offset) + var(--scroll-shadow-size)), calc(100% - var(--scroll-shadow-size) - var(--scroll-shadow-offset)) calc(100% - var(--scroll-shadow-offset))",
        "--scroll-shadow-auto-gradient":
          "var(--scroll-shadow-direction), transparent 0, #000 var(--scroll-shadow-start-fade), #000 calc(100% - var(--scroll-shadow-end-fade)), transparent 100%",
      },
    },
  },
  hideScrollbar: {
    "@layer components": {
      scrollbarWidth: "none",
      scrollbarColor: "auto",
      scrollbarGutter: "auto",
      "--scroll-shadow-scrollbar-size": "0px",
    },
  },
});

export interface ScrollShadowVariants {
  hideScrollBar?: boolean;
  orientation?: "horizontal" | "vertical";
  variant?: "fade";
}

export function scrollShadowClassName(
  { hideScrollBar, orientation = "vertical" }: ScrollShadowVariants,
  auto: boolean,
) {
  return stylex.props(
    styles.base,
    styles[orientation],
    auto && styles.auto,
    hideScrollBar && styles.hideScrollbar,
  ).className;
}
