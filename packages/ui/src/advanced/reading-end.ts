import {
  useCallback,
  useEffectEvent,
  useLayoutEffect,
  useRef,
  useState,
} from "react";
import type { LegendListRef } from "@legendapp/list/react";
import { themeMs, themeTiming } from "../theme-motion";

export type ReadingListHandle = LegendListRef;

// A retiring list can lose its scroller before its replacement reports in.
export function readingViewport(
  list: ReadingListHandle | null | undefined,
): HTMLElement | null {
  return list?.getNativeScrollRef() ? list.getScrollableNode() : null;
}

/** The class of the part of a reading list that scrolls. */
export const READING_VIEWPORT = "reading-viewport";

/** The class of the element in it that holds everything that scrolls. */
export const READING_CONTENT = "reading-list-content";

/** The part of a reading list that scrolls, from something in it. */
export function closestReadingViewport(element: Element): HTMLElement | null {
  return element.closest<HTMLElement>(`.${READING_VIEWPORT}`);
}

const FILLS_BELOW = "data-fills-below";

/**
 * Goes around a list whose end stays where it is while its rows get shorter.
 */
export const fillsBelow = { [FILLS_BELOW]: "" };

/**
 * How far a reading list can still go down, unless its end stays where it is.
 */
export function leftBelow(viewport: HTMLElement): number | undefined {
  if (viewport.closest(`[${FILLS_BELOW}]`)) return;
  return viewport.scrollHeight - viewport.clientHeight - viewport.scrollTop;
}

/**
 * Tells how much of the end of a list lies under a control over it. What scrolls there fades
 * out above that, and what takes the focus stays clear of it.
 */
export function coverReadingEnd(viewport: HTMLElement, height: number): void {
  viewport.style.setProperty("--reading-end-overlap", `${height}px`);
}

const takers = new WeakMap<
  ReadingListHandle,
  (isInstant: boolean | undefined) => void
>();

/** Takes the reader to the end, from where they follow what comes in. */
export function takeToEnd(
  list: ReadingListHandle,
  options?: { isInstant?: boolean },
): void {
  takers.get(list)?.(options?.isInstant);
}

const SIZES = ["height", "maxHeight", "gridTemplateRows"];

export function changesSize({ effect }: Animation): boolean {
  return (
    effect instanceof KeyframeEffect &&
    effect.getKeyframes().some((frame) => SIZES.some((size) => size in frame))
  );
}

// The browser moves a reader at the end up when the viewport gets taller or the
// content shorter. When a row then grows in the same frame, Legend takes that for
// the reader leaving the end.
export function useEndHeldThroughLayout(list: ReadingListHandle | null) {
  useLayoutEffect(() => {
    const viewport = list?.getScrollableNode();
    if (!list || !viewport) return;
    const measure = () => ({
      top: viewport.scrollTop,
      height: viewport.clientHeight,
      content: viewport.scrollHeight,
    });
    let previous = measure();
    const read = () => {
      previous = measure();
    };
    viewport.addEventListener("scroll", read, { passive: true });
    const { listen } = list.getState();
    // The space below a held row grows along with the view, but only after the browser
    // has moved the reader up.
    const resized = new ResizeObserver(() => {
      const atEnd = previous.content - previous.top - previous.height <= 1;
      if (atEnd && viewport.scrollTop < previous.top) {
        viewport.scrollTop = viewport.scrollHeight;
      }
      read();
    });
    resized.observe(viewport);
    // The space below a held row moves the end without a scroll. In this frame the view
    // can have a new height already, which is not what the reader has seen.
    let frame = 0;
    const stopSpace = listen("anchoredEndSpaceSize", () => {
      cancelAnimationFrame(frame);
      frame = requestAnimationFrame(() => {
        previous = { ...previous, content: viewport.scrollHeight };
      });
    });
    const stopFollowing = listen("isFollowingEnd", (following) => {
      // Once the reader leaves the end, its old position cannot prove
      // that a later resize interrupted end following.
      if (following || previous.content - previous.top - previous.height > 1) {
        return;
      }
      const now = measure();
      const moved =
        now.height > previous.height || now.content < previous.content;
      if (!moved || now.top >= previous.top) return;
      queueMicrotask(() => {
        // Each scroll to the end interrupts the following that it then resumes.
        if (!list.getState().isFollowingEnd) {
          void list.scrollToEnd({ animated: false });
        }
      });
    });
    return () => {
      viewport.removeEventListener("scroll", read);
      resized.disconnect();
      cancelAnimationFrame(frame);
      stopSpace();
      stopFollowing();
    };
  }, [list]);
}

interface HeldRow {
  key: string;
  offset: number;
  // How much of the row is in view at most.
  maxSize: number;
  // The last row before this one, or before the ones after it were taken back.
  replaces: string | undefined;
  // Whether the reader was at the end before, and whether they are taken to it now.
  followed: boolean;
  follows: boolean;
}

const PART_IN_VIEW = 1 / 3;

function topInset(viewport: HTMLElement): number {
  return parseFloat(getComputedStyle(viewport).scrollPaddingTop) || 0;
}

// Where a row stays once it is the last one: in its place, unless too little of
// it would then be in view.
function keptPlace(list: ReadingListHandle, key: string) {
  const { indexByKey, sizeAtIndex, scrollLength } = list.getState();
  const place = list.anchorVisibleContent({ key, hold: false });
  const viewport = list.getScrollableNode();
  if (!place || !viewport) return undefined;
  const height = sizeAtIndex(indexByKey(key)!) ?? 0;
  const shown = Math.min(height, scrollLength * PART_IN_VIEW);
  const highest = Math.min(0, topInset(viewport) + shown - height);
  return { offset: Math.max(-place.offset, highest), maxSize: Infinity };
}

// A new row that the reader is taken to goes to the top, so that what follows it is
// written into the space below and moves nothing until that is full.
function firstPlace(list: ReadingListHandle) {
  return {
    offset: 0,
    maxSize: list.getState().scrollLength * PART_IN_VIEW,
  };
}

// Follow streamed growth through row measurements, not every text delta.
const FOLLOW_LAYOUT = {
  animated: false,
  on: { itemLayout: true, footerLayout: true, layout: true },
} as const;

// The end moves at once. This paints the way there.
function glide(viewport: HTMLElement, by: number) {
  const timing = { ...themeTiming("med"), composite: "add" } as const;
  for (const part of viewport.querySelector(`.${READING_CONTENT}`)!.children) {
    part.animate({ top: [`${by}px`, "0px"] }, timing);
  }
}

const LONGEST_RIDE_IN_VIEWS = 2;
const LONGEST_STEP_MS = 32;

// Scrolls to the end by a critically damped spring. Unlike a smooth scroll of the browser
// it sets out anew in each frame, at the speed it has, for an end that keeps moving on.
function ride(viewport: HTMLElement, onArrive: () => void): () => void {
  const pull = (2 * Math.PI) / (1.2 * themeMs("slow"));
  let speed = 0;
  let before = performance.now();
  // Browsers round a scroll position. The slow last steps would get lost in that.
  let rounded = 0;
  let frame = requestAnimationFrame(function step(now) {
    const time = Math.min(Math.max(0, now - before), LONGEST_STEP_MS);
    before = now;
    const end = viewport.scrollHeight - viewport.clientHeight;
    const left = end - viewport.scrollTop - rounded;
    const change = speed + pull * left;
    const decay = Math.exp(-pull * time);
    const next = (left + change * time) * decay;
    speed = (speed - change * pull * time) * decay;
    if (next < 0.5) {
      onArrive();
      return;
    }
    viewport.scrollTop = end - next;
    rounded = end - next - viewport.scrollTop;
    frame = requestAnimationFrame(step);
  });
  return () => cancelAnimationFrame(frame);
}

/** How the list answers what comes in and goes at its end. */
export function useReadingEnd<T>({
  list,
  data,
  keyExtractor,
  isOwn,
  keepsStart,
  keepsPlace,
}: {
  list: ReadingListHandle | null;
  data: readonly T[];
  keyExtractor(item: T): string;
  isOwn?(item: T): boolean;
  keepsStart?(item: T): boolean;
  keepsPlace: boolean;
}) {
  const last = data[data.length - 1];
  const key = data.length ? keyExtractor(last!) : undefined;
  const [committed, setCommitted] = useState(key);
  const [held, setHeld] = useState<HeldRow | null>(null);
  const moves = themeMs("slow") > 0;
  const changed = key !== undefined && key !== committed;
  const kept = keepsPlace && changed && list ? keptPlace(list, key) : undefined;
  const added = changed && !kept && isOwn?.(last!);
  const place = kept ?? (added && list ? firstPlace(list) : undefined);
  if (place && (held?.key !== key || held?.replaces !== committed)) {
    const followed = list!.getState().isAtEnd;
    setHeld({
      ...place,
      key: key!,
      replaces: committed,
      followed,
      follows: followed || !kept,
    });
  }
  const returned = changed && held?.replaces === key;

  const anchorIndex = held
    ? data.findLastIndex((item) => keyExtractor(item) === held.key)
    : -1;
  const blank = useRef(0);
  // Rows that fold later give no space back, or what the reader follows at the end
  // would run up the page.
  const fill = (size: number) => {
    blank.current = size;
    if (size === 0) setHeld(null);
  };
  const space =
    held && anchorIndex >= 0
      ? {
          anchorIndex,
          anchorOffset: held.offset,
          anchorMaxSize: held.maxSize,
          onReady: ({ size }: { size: number }) => fill(size),
          onSizeChanged: fill,
        }
      : undefined;

  const stopTrip = useRef<(() => void) | null>(null);
  const [riding, setRiding] = useState(false);
  const finish = useCallback((stop: (() => void) | null) => {
    if (stopTrip.current !== stop) return;
    stopTrip.current = null;
    setRiding(false);
  }, []);
  /** The reader goes on alone. Tells whether they were on their way to the end. */
  const stay = useCallback(() => {
    const stop = stopTrip.current;
    stop?.();
    finish(stop);
    return stop !== null;
  }, [finish]);

  // A text that the reader was left at the start of, or went to the end of themselves.
  const released = useRef<string>(undefined);
  // The reader at the end is taken along by what comes in there, but not away from the
  // start of a text that they have yet to read.
  const follow = useEffectEvent((by: number) => {
    const viewport = readingViewport(list);
    if (!list || !viewport || stopTrip.current) return;
    if (!list.getState().isFollowingEnd) return;
    let moved = by;
    const text =
      moved > 0 && released.current !== key && keepsStart?.(last!)
        ? list.anchorVisibleContent({ key, hold: false })
        : undefined;
    if (text && text.offset <= 0) {
      const room = Math.max(
        0,
        -text.offset - viewport.clientHeight * PART_IN_VIEW,
      );
      if (moved > room) {
        released.current = key;
        list.cancelScroll();
        moved = room;
        viewport.scrollTop += moved;
      }
    }
    const unseen = Math.abs(moved) > viewport.clientHeight;
    if (Math.abs(moved) <= 1 || unseen || !moves) return;
    // What takes its room by and by carries the reader along by itself.
    if (viewport.getAnimations({ subtree: true }).some(changesSize)) return;
    glide(viewport, moved);
  });

  const seen = useRef({ rows: 0, blank: 0, end: 0, width: 0, key, top: 0 });
  const settle = useEffectEvent((opens = false) => {
    const viewport = readingViewport(list);
    if (!list || !viewport) return;
    const { contentLength, scrollLength, positionByKey } = list.getState();
    const topOf = (row = "") => positionByKey(row) ?? 0;
    const left = space ? blank.current : 0;
    const before = seen.current;
    const now = {
      rows: contentLength - left,
      blank: left,
      end: Math.max(0, contentLength - scrollLength),
      width: viewport.clientWidth,
      key,
      top: topOf(key),
    };
    seen.current = now;
    // Lines that wrap anew are no news.
    if (opens || now.width !== before.width) return;
    // Nor is a row above that turns out taller than it was taken for.
    const above =
      positionByKey(before.key ?? "") === undefined
        ? 0
        : topOf(before.key) - before.top;
    // Nor is a view that gets taller or shorter: what lies below it moves by itself.
    const end = Math.max(
      before.blank > 0 ? before.end : 0,
      before.rows - scrollLength,
    );
    const moved = now.end - end;
    // A view that has not moved so far has nowhere further to come from.
    const by = Math.min(
      Math.max(moved - above, Math.min(0, moved)),
      Math.max(0, moved),
    );
    if (by !== 0) follow(by);
  });
  useLayoutEffect(() => {
    if (!list) return;
    const { listen } = list.getState();
    settle(true);
    let changed = false;
    const stops = (
      ["totalSize", "anchoredEndSpaceSize", "footerSize"] as const
    ).map((size) =>
      listen(size, () => {
        if (changed) return;
        changed = true;
        queueMicrotask(() => {
          changed = false;
          settle();
        });
      }),
    );
    return () => {
      for (const stop of stops) {
        stop();
      }
      stay();
    };
  }, [list, stay]);

  const take = useEffectEvent((isInstant?: boolean) => {
    const viewport = readingViewport(list);
    if (!list || !viewport) return;
    stay();
    released.current = key;
    const distance = seen.current.end - viewport.scrollTop;
    const arrive = () => list.scrollToEnd({ animated: false });
    const longest = viewport.clientHeight * LONGEST_RIDE_IN_VIEWS;
    if (isInstant || !moves || distance > longest) {
      const stop = () => {};
      stopTrip.current = stop;
      void arrive().then(() => finish(stop));
      return;
    }
    list.cancelScroll();
    const stop = ride(viewport, () => {
      finish(stop);
      void arrive();
    });
    stopTrip.current = stop;
    setRiding(true);
  });
  useLayoutEffect(() => {
    if (!list) return;
    takers.set(list, (isInstant) => take(isInstant));
    return () => {
      takers.delete(list);
    };
  }, [list]);

  const answer = useEffectEvent(() => {
    if (!list) return;
    if (returned) {
      if (!held?.followed) {
        stay();
        list.cancelScroll();
      }
      setHeld(null);
    } else if (kept) {
      if (held?.follows) void list.scrollToEnd({ animated: false });
    } else if (added) {
      take();
    }
  });
  useLayoutEffect(() => {
    setCommitted(key);
    answer();
  }, [key]);

  return {
    space,
    // Let Legend retain its end intent while a new last row is still an estimate. One
    // that fills the space below a held row does not move the end.
    followEnd: returned
      ? held!.followed
      : held?.key === key && !held?.follows
        ? false
        : !changed || held
          ? FOLLOW_LAYOUT
          : true,
    /** How much of the space is left. There is nothing to read in it. */
    blank,
    riding,
    stay,
  };
}
