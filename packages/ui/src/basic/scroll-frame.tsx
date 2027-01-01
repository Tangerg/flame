import { useRender } from "@base-ui/react/use-render";
import * as stylex from "@stylexjs/stylex";
import { clsx } from "clsx";
import {
  useLayoutEffect,
  useRef,
  useState,
  type ComponentPropsWithRef,
  type PointerEvent,
  type ReactElement,
  type RefObject,
} from "react";
import {
  isReaderKey,
  scrollReaderWithForeignSelection,
  scrollReaderWithLocalArrow,
} from "../reader-selection";
import { onResize, type Measure } from "../resize";
import {
  isSameShare,
  scrollShare,
  SHOWS_ALL,
  type ScrollShare,
} from "../scroll-reach";
import { useSharedRef } from "../shared-ref";
import { color, motion, radius, room, space, surface } from "../tokens.stylex";
import { frame as told } from "./scroll-frame.stylex";
import { scrollWithHorizontalArrow } from "./scroll-region";

const inlineEdge = "20px";
const blockEdge = "16px";
const railWidth = "12px";
const acrossLine = "--scroll-frame-across";
const downLine = "--scroll-frame-down";
const scrollsAcross = ":is([data-scrolls-across])";
const scrollsDown = ":is([data-scrolls-down])";
const scrollsAny = ":is([data-scrolls-across], [data-scrolls-down])";
const scrolledAcross = ":is([data-scrolled-across])";
const scrolledDown = ":is([data-scrolled-down])";
const pointed =
  ':where([data-slot="scroll-frame"]:hover > [data-slot="scroll-rail"])';
const inlineFade =
  "linear-gradient(var(--frame-direction), transparent, #000 calc(var(--frame-before) * var(--frame-start)), #000 calc(100% - var(--frame-after) * var(--frame-end)), transparent)";
const blockFade = `linear-gradient(to bottom, transparent, #000 calc(var(--frame-above) * var(--frame-top)), #000 calc(100% - var(--frame-below) * ${blockEdge}), transparent)`;

// Typed as text, since a registered property is no property of a style.
const before: string = "--frame-before";
const after: string = "--frame-after";
const above: string = "--frame-above";
const below: string = "--frame-below";
// WebKit does not read a length in a keyframe again when it changes, so these are shares of it.
const leaveStart = stylex.keyframes({
  from: { [before]: "0" },
  to: { [before]: "1" },
});
const reachEnd = stylex.keyframes({
  from: { [after]: "1" },
  to: { [after]: "0" },
});
const leaveTop = stylex.keyframes({
  from: { [above]: "0" },
  to: { [above]: "1" },
});
const reachBottom = stylex.keyframes({
  from: { [below]: "1" },
  to: { [below]: "0" },
});

// The track is as long as the way of the thumb, so that a share of it can move the thumb.
const moveAcross = stylex.keyframes({
  from: { translate: "0 0" },
  to: {
    translate: "calc(var(--frame-way) * (100% - var(--frame-thumb))) 0",
  },
});
const moveDown = stylex.keyframes({
  from: { translate: "0 0" },
  to: { translate: "0 calc(100% - var(--frame-thumb))" },
});

const styles = stylex.create({
  frame: {
    position: "relative",
    display: "flex",
    flexDirection: "column",
    flex: "1 1 auto",
    alignSelf: "stretch",
    minWidth: 0,
    minHeight: 0,
    maxWidth: "100%",
    timelineScope: `${acrossLine}, ${downLine}`,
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
    // A rounded pixel is nothing to scroll.
    overflowX: { default: "hidden", [scrollsAcross]: "auto" },
    overflowY: { default: "hidden", [scrollsDown]: "auto" },
    scrollbarWidth: "none",
    outline: { ":focus-visible": "none" },
    "--frame-direction": { default: "to right", ":dir(rtl)": "to left" },
    "--frame-start": inlineEdge,
    "--frame-end": inlineEdge,
    "--frame-top": blockEdge,
    [told.cover]: {
      default: "transparent",
      [scrolledAcross]: room.ground,
      [scrolledDown]: room.ground,
    },
    [told.headerEdge]: {
      default: "transparent",
      [scrolledDown]: surface.separator,
    },
    [told.columnEdge]: {
      default: "transparent",
      [scrolledAcross]: surface.separator,
    },
    // Leave a revealed word clear of the fade and of a pinned header.
    scrollPaddingInlineStart: { [scrollsAcross]: "var(--frame-start)" },
    scrollPaddingInlineEnd: { [scrollsAcross]: "var(--frame-end)" },
    scrollPaddingBlockStart: {
      [scrollsDown]: "var(--frame-header, var(--frame-top))",
    },
    scrollPaddingBlockEnd: { [scrollsDown]: blockEdge },
    maskComposite: "intersect",
    maskImage: {
      "@media (forced-colors: none)": {
        [`${scrollsAny}:not(:focus-within)`]: `${inlineFade}, ${blockFade}`,
      },
    },
    scrollTimelineName: { [scrollsAny]: `${acrossLine}, ${downLine}` },
    scrollTimelineAxis: "inline, block",
    animationName: {
      [scrollsAny]: `${leaveStart}, ${reachEnd}, ${leaveTop}, ${reachBottom}`,
    },
    animationTimeline:
      "scroll(self inline), scroll(self inline), scroll(self block), scroll(self block)",
    animationRange: `0px var(--frame-start), calc(100% - var(--frame-end)) 100%, 0px var(--frame-top), calc(100% - ${blockEdge}) 100%`,
    animationTimingFunction: "linear",
    animationFillMode: "both",
    // It follows the reader's own scrolling, so it stays when motion is off. A duration of zero
    // would hold it at its end.
    animationDuration: "auto !important",
  },
  pinnedHeader: { "--frame-top": "0px" },
  pinnedStart: { "--frame-start": "0px" },
  wholeColumns: { "--frame-end": "0px" },
  // A variable would have everything in the frame styled again when it begins to scroll.
  railBelow: { paddingBlockEnd: { default: null, [scrollsAcross]: railWidth } },
  // Without it the last row in view would lie under the lower rail.
  strip: {
    borderBlockEndWidth: railWidth,
    borderBlockEndStyle: "solid",
    borderBlockEndColor: "transparent",
  },
  content: { minWidth: "fit-content" },
  rail: {
    position: "absolute",
    zIndex: 1,
    // The track moves out of it at its end.
    overflow: "clip",
    padding: 2,
    userSelect: "none",
    touchAction: "none",
    "--frame-scale": {
      default: "0.375",
      [pointed]: "0.625",
      ":hover": "1",
      ":active": "1",
    },
    opacity: {
      default: 0.22,
      [pointed]: 0.36,
      ":hover": 0.52,
      ":active": 0.7,
      "@media (forced-colors: active)": 1,
    },
    transitionProperty: "opacity",
    transitionDuration: motion.fast,
    transitionTimingFunction: motion.easeOut,
  },
  acrossRail: {
    insetInline: 0,
    insetBlockEnd: 0,
    height: railWidth,
  },
  downRail: {
    insetBlock: 0,
    insetInlineEnd: 0,
    width: railWidth,
  },
  // Two of them leave the corner between them free.
  acrossShort: { insetInlineEnd: railWidth },
  downShort: { insetBlockEnd: railWidth },
  // A pixel stays between the content and where a drag starts.
  beside: (room: string) => ({
    marginInlineEnd: `calc(${room} - 1px - ${railWidth})`,
  }),
  track: {
    position: "relative",
    width: "100%",
    height: "100%",
    pointerEvents: "none",
    animationTimingFunction: "linear",
    animationFillMode: "both",
    animationDuration: "auto !important",
  },
  acrossTrack: {
    "--frame-way": { default: 1, ":dir(rtl)": -1 },
    animationName: moveAcross,
    animationTimeline: acrossLine,
  },
  downTrack: {
    animationName: moveDown,
    animationTimeline: downLine,
  },
  shows: (share: number) => ({
    "--frame-thumb": `max(16px, ${share * 100}%)`,
  }),
  thumb: {
    position: "absolute",
    insetBlockStart: 0,
    insetInlineStart: 0,
    borderRadius: "var(--shape-pill)",
    backgroundColor: {
      default: color.foreground,
      "@media (forced-colors: active)": "CanvasText",
    },
    transitionProperty: "transform",
    transitionDuration: motion.fast,
    transitionTimingFunction: motion.easeOut,
  },
  acrossThumb: {
    width: "var(--frame-thumb)",
    height: "100%",
    transform: {
      default: "scaleY(var(--frame-scale))",
      "@media (forced-colors: active)": "none",
    },
  },
  downThumb: {
    width: "100%",
    height: "var(--frame-thumb)",
    transform: {
      default: "scaleX(var(--frame-scale))",
      "@media (forced-colors: active)": "none",
    },
  },
});

const AXES = {
  across: {
    point: "clientX",
    start: "left",
    size: "width",
    at: "scrollLeft",
    content: "scrollWidth",
    port: "clientWidth",
    turn: "deltaX",
    rail: styles.acrossRail,
    short: styles.acrossShort,
    track: styles.acrossTrack,
    thumb: styles.acrossThumb,
  },
  down: {
    point: "clientY",
    start: "top",
    size: "height",
    at: "scrollTop",
    content: "scrollHeight",
    port: "clientHeight",
    turn: "deltaY",
    rail: styles.downRail,
    short: styles.downShort,
    track: styles.downTrack,
    thumb: styles.downThumb,
  },
} as const;

/** Shows where a scroller stands and moves it. Only its painted thumb changes its thickness. */
function Rail({
  axis,
  share,
  isShort,
  besideRoom,
  viewportRef,
}: {
  axis: keyof typeof AXES;
  share: number;
  isShort: boolean;
  besideRoom?: string;
  viewportRef: RefObject<HTMLElement | null>;
}) {
  const railRef = useRef<HTMLDivElement>(null);
  const grip = useRef<{ from: number; at: number; ratio: number } | null>(null);
  const { point, start, size, at, content, port, turn, ...look } = AXES[axis];

  // React listens for the wheel in a way that cannot keep it from the page.
  useLayoutEffect(() => {
    const rail = railRef.current!;
    const turned = (event: WheelEvent) => {
      const viewport = viewportRef.current;
      if (!viewport || event.ctrlKey) return;
      const stood = viewport[at];
      viewport[at] += event[turn];
      if (viewport[at] !== stood) event.preventDefault();
    };
    rail.addEventListener("wheel", turned, { passive: false });
    return () => rail.removeEventListener("wheel", turned);
  }, [at, turn, viewportRef]);

  function press(event: PointerEvent<HTMLDivElement>) {
    const viewport = viewportRef.current;
    const track = event.currentTarget.firstElementChild!;
    const thumb = track.firstElementChild!.getBoundingClientRect();
    const way = track.getBoundingClientRect()[size] - thumb[size];
    if (event.button !== 0 || !viewport || way <= 0) return;
    const ratio = (viewport[content] - viewport[port]) / way;
    const from = event[point];
    const middle = thumb[start] + thumb[size] / 2;
    // While it is dragged, it must be free to stand between two columns.
    viewport.style.scrollSnapType = "none";
    if (Math.abs(from - middle) > thumb[size] / 2) {
      viewport[at] += (from - middle) * ratio;
    }
    grip.current = { from, at: viewport[at], ratio };
    event.currentTarget.setPointerCapture(event.pointerId);
  }

  function drag(event: PointerEvent<HTMLDivElement>) {
    const viewport = viewportRef.current;
    if (!viewport || !grip.current) return;
    const { from, at: stood, ratio } = grip.current;
    viewport[at] = stood + (event[point] - from) * ratio;
  }

  function release() {
    grip.current = null;
    viewportRef.current?.style.removeProperty("scroll-snap-type");
  }

  return (
    <div
      ref={railRef}
      aria-hidden="true"
      data-slot="scroll-rail"
      onPointerDown={press}
      onPointerMove={drag}
      onLostPointerCapture={release}
      // The content keeps the focus and what is selected in it.
      onMouseDown={(event) => event.preventDefault()}
      {...stylex.props(
        styles.rail,
        look.rail,
        isShort && look.short,
        besideRoom !== undefined && styles.beside(besideRoom),
      )}
    >
      <div {...stylex.props(styles.track, look.track, styles.shows(share))}>
        <div {...stylex.props(styles.thumb, look.thumb)} />
      </div>
    </div>
  );
}

const RESTS_AFTER_MS = 100;

// Every cell inherits what is measured here, so a table that changes its size is measured
// once it rests.
function measurePinned(viewport: HTMLElement) {
  const table = viewport.querySelector("table");
  if (!table) return;
  const tell = (name: string, value: string) => {
    if (viewport.style.getPropertyValue(name) !== value) {
      viewport.style.setProperty(name, value);
    }
  };
  let rest = 0;
  let isAtRest = false;
  const measure: Measure = () => {
    if (!isAtRest) {
      window.clearTimeout(rest);
      rest = window.setTimeout(() => {
        isAtRest = true;
        stop();
        stop = observe();
      }, RESTS_AFTER_MS);
      return;
    }
    isAtRest = false;
    // A first column may be pinned only where the frame is wide enough.
    const label = table.tBodies[0]?.rows[0]?.cells[0];
    const isPinned = label && getComputedStyle(label).position === "sticky";
    const header = `${table.tHead?.offsetHeight ?? 0}px`;
    const start = isPinned ? `${label.offsetWidth}px` : "";
    return () => {
      tell("--frame-header", header);
      tell("--frame-label", start);
    };
  };
  const observe = () => onResize([viewport, table], measure);
  let stop = observe();
  return () => {
    stop();
    window.clearTimeout(rest);
  };
}

// What stays in view covers what passes beneath it, from the first pixel on.
function trackPassing(viewport: HTMLElement) {
  const mark = () => {
    viewport.toggleAttribute("data-scrolled-across", viewport.scrollLeft !== 0);
    viewport.toggleAttribute("data-scrolled-down", viewport.scrollTop > 0);
  };
  viewport.addEventListener("scroll", mark, { passive: true });
  return () => {
    viewport.removeEventListener("scroll", mark);
    viewport.removeAttribute("data-scrolled-across");
    viewport.removeAttribute("data-scrolled-down");
  };
}

const PORT = "[data-scroll-port]";

/** What scrolls in the frames within an element. */
export function scrollPortsIn(element: Element): HTMLElement[] {
  return [...element.querySelectorAll<HTMLElement>(PORT)];
}

/** What scrolls in the frame that an element stands in. */
export function closestScrollPort(element: Element): HTMLElement | null {
  return element.closest<HTMLElement>(PORT);
}

export function isScrollPort(element: Element): boolean {
  return element.matches(PORT);
}

/**
 * Whether the headings of a table stay in view there, so that its upper edge
 * never fades.
 */
export function pinsHeader(port: Element): boolean {
  return port.hasAttribute("data-pinned-header");
}

export interface ScrollFrameProps extends ComponentPropsWithRef<"div"> {
  /** Names it as a region for as long as the Tab key reaches it. */
  label?: string;
  /** Whether the Tab key reaches it only while there is something to scroll. */
  focusMode?: "overflow" | "always";
  /** Stands for the content where that has a meaning of its own, such as a table. */
  contentElement?: ReactElement;
  /** Set for text without a surface of its own. */
  bare?: boolean;
  /** Set for each part of its table that stays in view. */
  pinnedHeader?: boolean;
  pinnedStart?: boolean;
  /** Set while it scrolls by whole columns, so that none is cut off at its end. */
  wholeColumns?: boolean;
  /** Set for content that reaches its lower edge. The lower rail then stands below it. */
  railBelow?: boolean;
  /** How much of its content it shows, where its owner has measured that. */
  share?: ScrollShare;
  /**
   * The room that the content leaves at its end. The rails then stand beside the content and
   * not over it.
   */
  endRoom?: string;
}

/** Scrolls source, a drawing or a table by itself, and fades the edges past which there is more. */
export function ScrollFrame({
  children,
  className,
  contentElement,
  onKeyDown,
  bare,
  label,
  focusMode = "overflow",
  pinnedHeader,
  pinnedStart,
  wholeColumns,
  railBelow,
  share,
  endRoom,
  ref,
  ...viewport
}: ScrollFrameProps) {
  const viewportRef = useRef<HTMLDivElement>(null);
  const contentRef = useRef<HTMLDivElement>(null);
  const [measured, setMeasured] = useState(SHOWS_ALL);
  const isOwned = share !== undefined;
  useLayoutEffect(() => {
    if (isOwned) return;
    const element = viewportRef.current!;
    return onResize([element, contentRef.current!], () => {
      const next = scrollShare(element);
      return () =>
        setMeasured((last) => (isSameShare(last, next) ? last : next));
    });
  }, [isOwned]);
  const { across, down } = share ?? measured;
  const both = across < 1 && down < 1;
  const scrolls = across < 1 || down < 1;
  const isStop = focusMode === "always" || scrolls;
  const covers = scrolls && !!(pinnedHeader || pinnedStart);
  useLayoutEffect(
    () => (covers ? trackPassing(viewportRef.current!) : undefined),
    [covers],
  );
  useLayoutEffect(
    () => (covers ? measurePinned(viewportRef.current!) : undefined),
    [covers, pinnedStart],
  );

  const port = stylex.props(
    styles.viewport,
    pinnedHeader && styles.pinnedHeader,
    pinnedStart && styles.pinnedStart,
    wholeColumns && styles.wholeColumns,
    railBelow && styles.railBelow,
    endRoom !== undefined && both && styles.strip,
  );
  const content = useRender({
    render: contentElement ?? (
      <div role="presentation" {...stylex.props(styles.content)} />
    ),
    ref: contentRef,
    props: { children },
  });
  return (
    <div
      data-slot="scroll-frame"
      role="presentation"
      dir={viewport.dir}
      {...stylex.props(styles.frame, bare && styles.bare)}
    >
      <div
        role={label !== undefined && isStop ? "region" : undefined}
        aria-label={isStop ? label : undefined}
        tabIndex={isStop ? 0 : -1}
        {...viewport}
        ref={useSharedRef(viewportRef, ref)}
        data-scroll-port=""
        data-pinned-header={pinnedHeader ? "" : undefined}
        data-scrolls-across={across < 1 ? "" : undefined}
        data-scrolls-down={down < 1 ? "" : undefined}
        className={clsx(port.className, className)}
        onKeyDown={(event) => {
          onKeyDown?.(event);
          if (!isReaderKey(event, event.currentTarget)) return;
          scrollWithHorizontalArrow(event);
          scrollReaderWithForeignSelection(event, "both", "nearest");
          scrollReaderWithLocalArrow(event);
        }}
      >
        {content}
      </div>
      {down < 1 && (
        <Rail
          axis="down"
          share={down}
          isShort={both}
          besideRoom={endRoom}
          viewportRef={viewportRef}
        />
      )}
      {across < 1 && (
        <Rail
          axis="across"
          share={across}
          isShort={both}
          viewportRef={viewportRef}
        />
      )}
    </div>
  );
}
