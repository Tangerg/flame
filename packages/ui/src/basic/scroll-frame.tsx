import { DirectionProvider } from "@base-ui/react/direction-provider";
import { ScrollArea } from "@base-ui/react/scroll-area";
import * as stylex from "@stylexjs/stylex";
import { clsx } from "clsx";
import type { ComponentPropsWithRef, ReactElement } from "react";
import {
  isReaderKey,
  scrollReaderWithForeignSelection,
  scrollReaderWithLocalArrow,
} from "../reader-selection";
import { scrollWithHorizontalArrow } from "./scroll-region";
import { color, radius, space } from "../tokens.stylex";

const inlineEdge = "20px";
const blockEdge = "16px";
const inlineFade = `linear-gradient(var(--frame-direction), transparent, #000 min(var(--frame-start), var(--scroll-area-overflow-x-start, 0px)), #000 calc(100% - min(var(--frame-end), var(--scroll-area-overflow-x-end, 0px))), transparent)`;
const blockFade = `linear-gradient(to bottom, transparent, #000 min(var(--frame-top), var(--scroll-area-overflow-y-start, 0px)), #000 calc(100% - min(${blockEdge}, var(--scroll-area-overflow-y-end, 0px))), transparent)`;

const styles = stylex.create({
  frame: {
    display: "flex",
    flexDirection: "column",
    flex: "1 1 auto",
    alignSelf: "stretch",
    minWidth: 0,
    minHeight: 0,
    maxWidth: "100%",
    // Sticky cells paint over the viewport's own inset outline.
    ":has(> :focus-visible)": {
      "::after": {
        content: '""',
        position: "absolute",
        inset: 0,
        zIndex: 2,
        borderRadius: radius.xs,
        outline: "var(--focus-ring)",
        outlineOffset: "var(--focus-inset-offset)",
        pointerEvents: "none",
      },
    },
  },
  // Bare text stands on the column's edge, so the ring stands off it.
  bare: {
    ":has(> :focus-visible)": {
      "::after": { insetInline: `calc(-1 * ${space.s1_5})` },
    },
  },
  viewport: {
    outline: { ":focus-visible": "none" },
    "--frame-direction": { default: "to right", ":dir(rtl)": "to left" },
    "--frame-start": inlineEdge,
    "--frame-end": inlineEdge,
    "--frame-top": blockEdge,
    // Leave a revealed word clear of the fade and any pinned content.
    scrollPaddingInlineStart: {
      ":is([data-has-overflow-x])": "var(--frame-start)",
    },
    scrollPaddingInlineEnd: {
      ":is([data-has-overflow-x])": "var(--frame-end)",
    },
    scrollPaddingBlockStart: {
      ":is([data-has-overflow-y])":
        "var(--frame-header-height, var(--frame-top))",
    },
    scrollPaddingBlockEnd: { ":is([data-has-overflow-y])": blockEdge },
    maskComposite: "intersect",
    maskImage: {
      "@media (forced-colors: none)": {
        ":is([data-has-overflow-x], [data-has-overflow-y]):not(:focus-within)": `${inlineFade}, ${blockFade}`,
      },
    },
  },
  pinnedHeader: { "--frame-top": "0px" },
  pinnedStart: { "--frame-start": "0px" },
  rail: {
    "--frame-rail-size": "12px",
    zIndex: 1,
    padding: 2,
    userSelect: "none",
    "--frame-scale": {
      default: "0.375",
      ":is([data-hovering], [data-scrolling])": "0.625",
      ":is(:hover, :active)": "1",
    },
    opacity: {
      default: 0.22,
      ":is([data-hovering], [data-scrolling])": 0.36,
      ":hover": 0.52,
      ":active": 0.7,
      "@media (forced-colors: active)": 1,
    },
    transitionProperty: "opacity",
    transitionDuration: {
      default: "var(--dur-fast, 140ms)",
      ':is([data-motion="off"] *, [data-reduce-motion="true"] *)': "0s",
      "@media (prefers-reduced-motion: reduce)": "0s",
    },
    transitionTimingFunction: "var(--ease-out)",
  },
  vertical: { width: "var(--frame-rail-size)" },
  horizontal: { height: "var(--frame-rail-size)" },
  thumb: {
    position: "relative",
    width: "100%",
    height: "100%",
    transitionDuration: "inherit",
    transitionTimingFunction: "inherit",
    "::before": {
      content: '""',
      position: "absolute",
      inset: 0,
      borderRadius: 999,
      backgroundColor: {
        default: color.foreground,
        "@media (forced-colors: active)": "CanvasText",
      },
      transform: {
        default: "scaleX(var(--frame-scale))",
        ':is([data-orientation="horizontal"])': "scaleY(var(--frame-scale))",
        "@media (forced-colors: active)": "none",
      },
      transitionProperty: "transform",
      transitionDuration: "inherit",
      transitionTimingFunction: "inherit",
    },
  },
});

// Keep the viewport as the public scroll and focus target. Only the painted
// thumb changes thickness, so dragging never changes the hit area or layout.
export function ScrollFrame({
  children,
  className,
  contentElement,
  onKeyDown,
  bare,
  pinnedHeader,
  pinnedStart,
  ...viewport
}: ComponentPropsWithRef<"div"> & {
  contentElement?: ReactElement;
  /** Set for text without a surface of its own. */
  bare?: boolean;
  /** Replaces the viewport's own element. */
  render?: ScrollArea.Viewport.Props["render"];
  /** Set for each edge whose content stays in view, which must not fade. */
  pinnedHeader?: boolean;
  pinnedStart?: boolean;
}) {
  const port = stylex.props(
    styles.viewport,
    pinnedHeader && styles.pinnedHeader,
    pinnedStart && styles.pinnedStart,
  );
  const frame = (
    <ScrollArea.Root
      data-slot="scroll-frame"
      dir={viewport.dir}
      {...stylex.props(styles.frame, bare && styles.bare)}
    >
      <ScrollArea.Viewport
        {...viewport}
        data-reading-scroll=""
        className={clsx(port.className, className)}
        onKeyDown={(event) => {
          onKeyDown?.(event);
          if (!isReaderKey(event, event.currentTarget)) return;
          scrollWithHorizontalArrow(event);
          scrollReaderWithForeignSelection(event, "both", "nearest");
          scrollReaderWithLocalArrow(event);
        }}
      >
        <ScrollArea.Content
          render={contentElement}
          role={contentElement ? undefined : "presentation"}
        >
          {children}
        </ScrollArea.Content>
      </ScrollArea.Viewport>
      {(["vertical", "horizontal"] as const).map((axis) => (
        <ScrollArea.Scrollbar
          key={axis}
          orientation={axis}
          {...stylex.props(styles.rail, styles[axis])}
        >
          <ScrollArea.Thumb {...stylex.props(styles.thumb)} />
        </ScrollArea.Scrollbar>
      ))}
      <ScrollArea.Corner />
    </ScrollArea.Root>
  );
  // The thumb computes its offset from Base UI's direction context.
  return viewport.dir === "rtl" || viewport.dir === "ltr" ? (
    <DirectionProvider direction={viewport.dir}>{frame}</DirectionProvider>
  ) : (
    frame
  );
}
