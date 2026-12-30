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
import { color, motion, radius, space } from "../tokens.stylex";

const inlineEdge = "20px";
const blockEdge = "16px";
const railWidth = "12px";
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
  // Without it the last row in view would lie under the lower rail.
  strip: {
    borderBlockEndWidth: railWidth,
    borderBlockEndStyle: "solid",
    borderBlockEndColor: "transparent",
  },
  rail: {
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
    transitionDuration: motion.fast,
    transitionTimingFunction: motion.easeOut,
  },
  vertical: { width: railWidth },
  horizontal: { height: railWidth },
  // A pixel stays between the content and where a drag starts.
  beside: (room: string) => ({
    marginInlineEnd: `calc(${room} - 1px - ${railWidth})`,
  }),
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
      borderRadius: "var(--shape-pill)",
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
  style,
  bare,
  pinnedHeader,
  pinnedStart,
  reach,
  endRoom,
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
  /** Which ways it scrolls, where its owner has measured that. */
  reach?: { horizontal: boolean; vertical: boolean };
  /**
   * The room that the content leaves at its end. The rails then stand beside the content and
   * not over it.
   */
  endRoom?: string;
}) {
  const port = stylex.props(
    styles.viewport,
    pinnedHeader && styles.pinnedHeader,
    pinnedStart && styles.pinnedStart,
    !!endRoom && reach?.horizontal && reach.vertical && styles.strip,
  );
  const overflow = {
    overflowX: reach?.horizontal ? "auto" : "hidden",
    overflowY: reach?.vertical ? "auto" : "hidden",
  } as const;
  // A rounded pixel is no edge. A new threshold also has Base UI measure the rails again, which
  // come and go with the reach.
  const threshold = reach && {
    xEnd: reach.horizontal ? 0 : 1,
    yEnd: reach.vertical ? 0 : 1,
  };
  const frame = (
    <ScrollArea.Root
      data-slot="scroll-frame"
      dir={viewport.dir}
      overflowEdgeThreshold={threshold}
      {...stylex.props(styles.frame, bare && styles.bare)}
    >
      <ScrollArea.Viewport
        {...viewport}
        data-reading-scroll=""
        className={clsx(port.className, className)}
        style={reach ? { ...style, ...overflow } : style}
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
      {(["vertical", "horizontal"] as const).map(
        (axis) =>
          (!reach || reach[axis]) && (
            <ScrollArea.Scrollbar
              key={axis}
              orientation={axis}
              {...stylex.props(
                styles.rail,
                styles[axis],
                axis === "vertical" && !!endRoom && styles.beside(endRoom),
              )}
            >
              <ScrollArea.Thumb {...stylex.props(styles.thumb)} />
            </ScrollArea.Scrollbar>
          ),
      )}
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
