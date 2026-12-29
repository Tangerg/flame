import {
  useCallback,
  useEffect,
  useEffectEvent,
  useId,
  useLayoutEffect,
  useRef,
  useState,
  useSyncExternalStore,
  type CSSProperties,
  type KeyboardEvent,
  type ReactNode,
  type Ref,
  type RefObject,
} from "react";
import { flushSync } from "react-dom";
import { LegendList, type LegendListRef } from "@legendapp/list/react";
import { useContentVisible } from "./content-visibility";
import { handoffFocus } from "./focus";
import { isImeKey } from "./keyboard";
import {
  isReaderKey,
  scrollReaderWithForeignSelection,
  scrollReaderWithLocalArrow,
} from "./reader-selection";
import { scrollWithHorizontalArrow } from "./scroll-region";

export type ReadingListHandle = LegendListRef;

export interface ReadingState {
  readonly list: ReadingListHandle;
  readonly atEnd: boolean | undefined;
}

export function useReadingState() {
  const [reader, setReader] = useState<ReadingState | null>(null);
  const follow = useCallback(
    (list: ReadingListHandle, atEnd: boolean | undefined) => {
      setReader((current) =>
        current?.list === list && current.atEnd === atEnd
          ? current
          : { list, atEnd },
      );
    },
    [],
  );
  return [reader, follow] as const;
}

// A retiring list can lose its scroller before its replacement reports in.
export function readingViewport(
  list: ReadingListHandle | null | undefined,
): HTMLElement | null {
  return list?.getNativeScrollRef() ? list.getScrollableNode() : null;
}

/**
 * How many rows lie below the one at the reader's eyes, and how far into it they
 * are. Counted from the end, it holds when earlier rows load or keys change.
 */
export interface ReadingPlace {
  below: number;
  offset: number;
}

/** Undefined while the reader is at the end, which is where a list opens anyway. */
export function readingPlace(
  list: ReadingListHandle,
): ReadingPlace | undefined {
  const { isAtEnd, isFollowingEnd, data, indexByKey } = list.getState();
  if (isAtEnd || isFollowingEnd) return undefined;
  const anchor = list.anchorVisibleContent({ hold: false });
  const index = anchor && indexByKey(anchor.key);
  return anchor && index !== undefined
    ? { below: data.length - 1 - index, offset: anchor.offset }
    : undefined;
}

// Nested readers reuse the row attribute, so a row counts only inside the list's own item.
export function readingRow(
  list: ReadingListHandle,
  node: Node,
): { index: number; key: string } | undefined {
  const state = list.getState();
  for (
    let row = elementFor(node)?.closest<HTMLElement>("[data-reading-key]");
    row;
    row = row.parentElement?.closest<HTMLElement>("[data-reading-key]")
  ) {
    const key = row.dataset.readingKey!;
    const index = state.indexByKey(key);
    if (index !== undefined && state.elementAtIndex(index)?.contains(row))
      return { index, key };
  }
  return undefined;
}
function elementFor(node: Node | null): Element | null {
  if (!node) return null;
  const element = node instanceof Element ? node : node.parentElement;
  if (element?.closest("[data-reading-key]")) return element;
  const root = node.getRootNode();
  return root instanceof ShadowRoot ? elementFor(root.host) : element;
}
const GROUP = '[data-reading-focus="group"]';
const PASSAGE = '[data-reading-focus="passage"]';

function readingFocus(element: Element) {
  if (element.getAttribute("data-reading-focus") === "follow") return "follow";
  return element.closest(GROUP) ? "group" : "anchor";
}

function selectedRows(root: HTMLElement, selector: string): HTMLElement[] {
  const selection = root.ownerDocument.getSelection();
  if (!selection || selection.rangeCount === 0) return [];
  const start = elementFor(selection.anchorNode)?.closest<HTMLElement>(
    selector,
  );
  const end = elementFor(selection.focusNode)?.closest<HTMLElement>(selector);
  if (selection.isCollapsed) {
    const active = root.ownerDocument.activeElement;
    if (!root.contains(active)) return [];
    // Moving between form controls leaves a document caret beside the
    // editor. Focus already pins the row until there is a real selection.
    if (active && readingFocus(active) !== "anchor") return [];
    if (start && !start.contains(active) && !active?.contains(start)) return [];
  }
  if (start && end && root.contains(start) && root.contains(end))
    return [start, end];
  if (!start && !end) return [];
  const range = selection.getRangeAt(0);
  return [...root.querySelectorAll<HTMLElement>(selector)].filter((row) =>
    range.intersectsNode(row),
  );
}

// Hosts that commit their layout after the list mounts hold the first
// scroll-to-end until both the list and the host report ready.
function useInitialEndPlacement({
  list,
  currentList,
  waitForHostLayout,
  layoutReady,
  eligible,
}: {
  list: ReadingListHandle | null;
  currentList: RefObject<ReadingListHandle | null>;
  waitForHostLayout: boolean;
  layoutReady: boolean | undefined;
  eligible: boolean;
}) {
  const [pending, setPending] = useState(waitForHostLayout);
  const readiness = useRef(
    waitForHostLayout ? { listReady: false, layoutReady: false } : null,
  );
  const waiting = pending && waitForHostLayout && eligible;
  const release = useCallback(() => {
    if (!readiness.current) return;
    readiness.current = null;
    setPending(false);
  }, []);
  const settle = useCallback(() => {
    const ready = readiness.current;
    if (!ready?.listReady || !ready.layoutReady) return;
    const value = currentList.current;
    const viewport = value?.getScrollableNode();
    if (!value || !viewport?.isConnected) return;
    const height = viewport.clientHeight;
    const { isAtEnd, isFollowingEnd, scrollLength } = value.getState();
    // Legend's accepted viewport can lag the host's committed layout.
    if (height === 0 || Math.abs(height - scrollLength) > 1) return;
    release();
    // A row can grow after initial scrolling while Legend still intends to follow.
    if (!isAtEnd || !isFollowingEnd)
      void value.scrollToEnd({ animated: false });
  }, [currentList, release]);
  const onReady = () => {
    if (!readiness.current) return;
    readiness.current.listReady = true;
    if (layoutReady) settle();
  };
  useLayoutEffect(() => {
    if (!waiting) {
      release();
      return;
    }
    if (!readiness.current) return;
    readiness.current.layoutReady = layoutReady === true;
    settle();
  }, [layoutReady, list, release, settle, waiting]);
  return {
    waiting,
    release,
    onReady: waiting ? onReady : undefined,
    onLayout: waiting && layoutReady ? settle : undefined,
  };
}

function useScrollEdges(list: ReadingListHandle | null, tracked: boolean) {
  useLayoutEffect(() => {
    if (!list || !tracked) return;
    const viewport = list.getScrollableNode();
    if (!viewport) return;
    const publishEdges = () => {
      const remaining = viewport.scrollHeight - viewport.clientHeight;
      const top = viewport.scrollTop;
      // Fractional offsets and rubber-band overscroll aren't hidden content.
      viewport.toggleAttribute("data-scroll-before", remaining > 1 && top > 1);
      viewport.toggleAttribute(
        "data-scroll-after",
        remaining - Math.max(0, top) > 1,
      );
    };
    const observer = new ResizeObserver(publishEdges);
    observer.observe(viewport);
    // Legend resizes the content inside its row observer. Observing that parent
    // again creates a resize loop for each frame of an expanding message.
    let frame = 0;
    const schedule = () => {
      if (frame) return;
      frame = requestAnimationFrame(() => {
        frame = 0;
        publishEdges();
      });
    };
    const { listen } = list.getState();
    const stopSize = listen("totalSize", schedule);
    const stopSpace = listen("anchoredEndSpaceSize", schedule);
    publishEdges();
    viewport.addEventListener("scroll", publishEdges, { passive: true });
    return () => {
      stopSize();
      stopSpace();
      cancelAnimationFrame(frame);
      observer.disconnect();
      viewport.removeEventListener("scroll", publishEdges);
      viewport.removeAttribute("data-scroll-before");
      viewport.removeAttribute("data-scroll-after");
    };
  }, [list, tracked]);
}

// The browser moves a reader at the end up when the viewport gets taller or the
// content shorter. When a row then grows in the same frame, Legend takes that for
// the reader leaving the end.
function useEndHeldThroughLayout(list: ReadingListHandle | null) {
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
    // The space below a held row moves the end without a scroll.
    let frame = 0;
    const stopSpace = listen("anchoredEndSpaceSize", () => {
      cancelAnimationFrame(frame);
      frame = requestAnimationFrame(read);
    });
    const stopFollowing = listen("isFollowingEnd", (following) => {
      // Once the reader leaves the end, its old position cannot prove
      // that a later resize interrupted end following.
      if (following || previous.content - previous.top - previous.height > 1)
        return;
      const now = measure();
      const moved =
        now.height > previous.height || now.content < previous.content;
      if (!moved || now.top >= previous.top) return;
      queueMicrotask(() => {
        // Each scroll to the end interrupts the following that it then resumes.
        if (!list.getState().isFollowingEnd)
          void list.scrollToEnd({ animated: false });
      });
    });
    return () => {
      viewport.removeEventListener("scroll", read);
      cancelAnimationFrame(frame);
      stopSpace();
      stopFollowing();
    };
  }, [list]);
}

function focusedControlBounds(
  control: HTMLElement,
  row: HTMLElement,
  availableHeight: number,
) {
  const group = control.closest<HTMLElement>(GROUP);
  if (group && row.contains(group)) {
    const bounds = group.getBoundingClientRect();
    if (bounds.height <= availableHeight) return bounds;
  }
  const controlBounds = control.getBoundingClientRect();
  const controls = control.getAttribute("aria-controls");
  if (controls && control.getAttribute("aria-expanded") === "true") {
    const panel = row.ownerDocument.getElementById(controls);
    if (panel?.dataset.slot === "disclosure-content" && row.contains(panel)) {
      // Keep the trigger with the first page when the result is taller than the reader.
      const { top } = controlBounds;
      return {
        top,
        bottom: Math.min(
          panel.getBoundingClientRect().bottom,
          top + availableHeight,
        ),
      };
    }
  }
  const describedBy = control.getAttribute("aria-describedby");
  if (!describedBy || control.getAttribute("aria-invalid") !== "true")
    return controlBounds;

  let { top, bottom } = controlBounds;
  for (const id of describedBy.trim().split(/\s+/)) {
    const feedback = row.ownerDocument.getElementById(id);
    if (
      !feedback ||
      !row.contains(feedback) ||
      feedback.getAttribute("role") !== "alert" ||
      !feedback.checkVisibility({ visibilityProperty: true })
    )
      continue;
    const bounds = feedback.getBoundingClientRect();
    top = Math.min(top, bounds.top);
    bottom = Math.max(bottom, bounds.bottom);
  }
  return bottom - top <= availableHeight ? { top, bottom } : controlBounds;
}

type FocusedRow = { key: string; mode: ReturnType<typeof readingFocus> };

// Follow focus and fitting validation feedback until the reader scrolls away.
function useFocusedControlVisible({
  root,
  rowSelector,
  focused,
  list,
  visible,
  retain,
}: {
  root: RefObject<HTMLDivElement | null>;
  rowSelector: string;
  focused: FocusedRow | null;
  list: ReadingListHandle | null;
  visible: boolean;
  retain: RefObject<boolean>;
}) {
  useLayoutEffect(() => {
    if (!focused || !list || !visible) return;
    const row = [
      ...(root.current?.querySelectorAll<HTMLElement>(rowSelector) ?? []),
    ].find((element) => element.dataset.readingKey === focused.key);
    const viewport = list.getScrollableNode();
    if (!row || !viewport) return;
    const reveal = () => {
      const active = row.ownerDocument.activeElement;
      if (
        !retain.current ||
        row.querySelector(":active") ||
        !(active instanceof HTMLElement) ||
        !row.contains(active) ||
        !viewport.contains(row)
      )
        return;
      const { clientHeight, scrollHeight, scrollTop } = viewport;
      if (clientHeight === 0) return;
      // The mounted control can move before Legend measures the new item layout.
      const viewportTop =
        viewport.getBoundingClientRect().top + viewport.clientTop;
      const { scrollPaddingTop, scrollPaddingBottom } =
        getComputedStyle(viewport);
      const start =
        viewportTop + Math.max(8, parseFloat(scrollPaddingTop) || 0);
      const end =
        viewportTop +
        clientHeight -
        Math.max(8, parseFloat(scrollPaddingBottom) || 0);
      const bounds = focusedControlBounds(active, row, end - start);
      // A following list already reveals the lower edge on each layout.
      // A second scroll request here would interrupt that follow.
      if (focused.mode !== "anchor" && list.getState().isFollowingEnd) {
        if (bounds.top >= start) return;
        // A status can take focus from a disappearing form. Keep following
        // the reply when the status leaves the viewport.
        if (focused.mode === "follow") {
          handoffFocus(active, viewport);
          return;
        }
      }
      // A growing passage stays readable where it was opened, even before
      // the expanding message reaches the full height of the viewport.
      const taller = bounds.bottom - bounds.top > end - start;
      if (
        (taller || active.matches(PASSAGE)) &&
        bounds.top < end &&
        bounds.bottom > start
      )
        return;
      const delta =
        bounds.top < start || taller
          ? bounds.top - start
          : Math.max(0, bounds.bottom - end);
      if (Math.abs(delta) <= 0.5) return;
      const offset = Math.max(
        0,
        Math.min(scrollTop + delta, scrollHeight - clientHeight),
      );
      if (Math.abs(offset - scrollTop) > 0.5)
        void list.scrollToOffset({ offset, animated: false });
    };
    let frame: number | undefined;
    const requestReveal = () => {
      if (frame !== undefined) return;
      frame = requestAnimationFrame(() => {
        frame = undefined;
        reveal();
      });
    };
    const index = list.getState().indexByKey(focused.key);
    const item =
      focused.mode !== "anchor" && index !== undefined
        ? list.getState().elementAtIndex(index)
        : undefined;
    const observer = new ResizeObserver((entries) => {
      // Legend normally defers shrinking an item until a later frame.
      // A closing form and the status taking its focus must stay in step.
      if (
        item &&
        item.contains(row) &&
        retain.current &&
        list.getState().isFollowingEnd
      ) {
        const box = entries.find((entry) => entry.target === item)
          ?.borderBoxSize[0];
        if (box?.blockSize)
          list.setItemSize(focused.key, {
            height: box.blockSize,
            width: box.inlineSize,
          });
      }
      reveal();
    });
    observer.observe(viewport);
    observer.observe(item ?? row);
    row.addEventListener("focusin", requestReveal);
    const stop = list.getState().listen("lastPositionUpdate", requestReveal);
    return () => {
      observer.disconnect();
      row.removeEventListener("focusin", requestReveal);
      stop();
      if (frame !== undefined) cancelAnimationFrame(frame);
    };
  }, [focused, list, visible, rowSelector, root, retain]);
}

// Rows the reader is working in stay mounted outside the rendered window.
function pinnedKeys(
  keys: ReadonlySet<string>,
  selected: readonly string[],
  focused: string | null,
  composing: string | null,
  restoring: string | null,
): string[] {
  return [
    ...new Set(
      [...selected, focused, composing, restoring].filter(
        (key): key is string => key !== null && keys.has(key),
      ),
    ),
  ];
}

function readerKeyDown(
  event: KeyboardEvent<HTMLElement>,
  list: ReadingListHandle | null,
): void {
  const viewport = event.currentTarget;
  if (!list || readingViewport(list) !== viewport) return;
  if (event.key === "Home" || event.key === "End") {
    if (
      !isReaderKey(event, viewport) ||
      viewport.scrollHeight <= viewport.clientHeight ||
      viewport.ownerDocument.getSelection()?.isCollapsed === false
    )
      return;
    event.preventDefault();
    if (event.key === "Home")
      void list.scrollToOffset({ offset: 0, animated: false });
    else void list.scrollToEnd({ animated: false });
    return;
  }
  if (event.key === "ArrowLeft" || event.key === "ArrowRight") {
    if (event.cancelable && !isImeKey(event.nativeEvent))
      scrollWithHorizontalArrow(event);
    scrollReaderWithLocalArrow(event);
  } else {
    scrollReaderWithForeignSelection(event, "vertical");
  }
}

interface HeldRow {
  key: string;
  offset: number;
  // The last row before the ones after this one were taken back.
  replaces: string | undefined;
  followed: boolean;
}

// Where a row stays once it is the last one: in its place, unless too little of
// it would then be in view.
function heldOffset(list: ReadingListHandle, key: string): number | undefined {
  const { scroll, scrollLength, ...state } = list.getState();
  const index = state.indexByKey(key);
  const viewport = list.getScrollableNode();
  if (index === undefined || !viewport) return undefined;
  const row = state.elementAtIndex(index);
  const top = row
    ? row.getBoundingClientRect().top - viewport.getBoundingClientRect().top
    : state.positionAtIndex(index) - scroll;
  const inset = parseFloat(getComputedStyle(viewport).scrollPaddingTop) || 0;
  const height = state.sizeAtIndex(index) ?? 0;
  return Math.max(top, inset + Math.min(height, scrollLength / 3) - height);
}

// Follow streamed growth through row measurements, not every text delta.
const FOLLOW_LAYOUT = {
  animated: false,
  on: { itemLayout: true, footerLayout: true, layout: true },
} as const;

// How the list answers a change of its last row.
function useTail<T>({
  list,
  data,
  keyExtractor,
  followsEnd,
  arrival,
  keepsPlace,
}: {
  list: ReadingListHandle | null;
  data: readonly T[];
  keyExtractor(item: T): string;
  followsEnd: boolean;
  arrival?(item: T): "glide" | "jump" | undefined;
  keepsPlace: boolean;
}) {
  const last = data[data.length - 1];
  const key = data.length ? keyExtractor(last!) : undefined;
  const [committed, setCommitted] = useState(key);
  const [held, setHeld] = useState<HeldRow | null>(null);
  const changed = key !== undefined && key !== committed;
  const offset =
    keepsPlace && changed && list ? heldOffset(list, key) : undefined;
  if (
    offset !== undefined &&
    (held?.key !== key || held?.replaces !== committed)
  )
    setHeld({
      key: key!,
      offset,
      replaces: committed,
      followed: list!.getState().isAtEnd,
    });
  const returned = changed && held?.replaces === key;
  const arriving =
    changed && offset === undefined ? arrival?.(last!) : undefined;
  const settle = useEffectEvent(() => {
    if (!list) return;
    if (returned) {
      if (!held?.followed) list.cancelScroll();
      setHeld(null);
      return;
    }
    if (offset !== undefined) {
      void list.scrollToEnd({ animated: false });
      return;
    }
    if (!arriving || followsEnd) return;
    const { positionAtIndex, scroll, scrollLength } = list.getState();
    const below = positionAtIndex(data.length - 1) - scroll - scrollLength;
    void list.scrollToEnd({
      animated: arriving === "glide" && below <= scrollLength,
    });
  });
  useLayoutEffect(() => {
    setCommitted(key);
    settle();
  }, [key]);
  const anchorIndex = held
    ? data.findLastIndex((item) => keyExtractor(item) === held.key)
    : -1;
  return {
    space:
      held && anchorIndex >= 0
        ? { anchorIndex, anchorOffset: held.offset }
        : undefined,
    // Let Legend retain its end intent while a new last row is still an estimate.
    followEnd: !changed
      ? FOLLOW_LAYOUT
      : returned && !held?.followed
        ? false
        : arriving === "glide"
          ? { animated: true }
          : true,
  };
}

const ESTIMATED_ITEM_SIZE = 160;

type FrameOffset = { index: number; top: number; left: number };

function visibleFrames(list: ReadingListHandle) {
  const state = list.getState();
  const frames = new Map<string, FrameOffset[]>();
  for (let i = state.start; i <= state.end; i++) {
    const item: HTMLElement | null = state.elementAtIndex(i);
    const row = item?.querySelector<HTMLElement>("[data-reading-key]");
    if (!row) continue;
    const offsets: FrameOffset[] = [];
    row
      .querySelectorAll<HTMLElement>("[data-reading-scroll]")
      .forEach((frame, index) => {
        const { scrollTop: top, scrollLeft: left } = frame;
        if (top || left) offsets.push({ index, top, left });
      });
    if (offsets.length) frames.set(row.dataset.readingKey!, offsets);
  }
  return frames;
}

function restoreFrames(
  list: ReadingListHandle,
  frames: Map<string, FrameOffset[]>,
) {
  const state = list.getState();
  for (const [key, offsets] of frames) {
    const row = state.indexByKey(key);
    if (row === undefined) continue;
    const item: HTMLElement | null = state.elementAtIndex(row);
    const ports = item?.querySelectorAll<HTMLElement>("[data-reading-scroll]");
    for (const { index, top, left } of offsets)
      ports?.[index]?.scrollTo({ top, left, behavior: "instant" });
  }
}

// WebKit truncates fractional initial offsets. Keep the nearest pixel on
// this row, even as the surrounding rows replace their estimated heights.
function alignWindow(list: ReadingListHandle, key: string, offset: number) {
  const actual = list.anchorVisibleContent({ key, hold: false });
  if (!actual) return;
  const delta = Math.round(offset - actual.offset);
  if (delta)
    void list.scrollToKey({
      key,
      viewOffset: -actual.offset - delta,
      animated: false,
    });
}

// Legend hides a new window until it has measured the rows. Keep the old
// pixels in place during that layout without mounting a second live reader.
function replaceWindow(
  node: HTMLElement,
  mount: (transition?: ViewTransition) => void,
) {
  const doc = node.ownerDocument;
  if (!doc.startViewTransition || doc.activeViewTransition || doc.hidden)
    return mount();
  node.style.viewTransitionName = "reading-window";
  const transition = doc.startViewTransition(() => {
    flushSync(() => mount(transition));
  });
  // A fast layout or a reopened search can release the snapshot before
  // WebKit creates its pseudo-elements. Only ready rejects on that path.
  void transition.ready.catch((error: unknown) => {
    if (!(error instanceof DOMException && error.name === "AbortError"))
      throw error;
  });
  void transition.finished.finally(() => {
    node.style.removeProperty("view-transition-name");
  });
}

type ReadingWindow = {
  generation: number;
  anchor: { index: number; viewOffset: number; key?: string } | null;
  restoring?: {
    frames: Map<string, FrameOffset[]>;
    transition?: ViewTransition;
  };
};

// The first windowed list, before any complete render handed it an anchor.
function freshWindow(windowed: ReadingWindow): boolean {
  return windowed.generation === 0 && windowed.anchor === null;
}

export function ReadingList<T>({
  data,
  role = "region",
  className,
  keyExtractor,
  renderItem,
  label,
  footer,
  header,
  ref,
  style,
  renderAll = false,
  trackScrollEdges = false,
  maintainScrollAtEndThreshold,
  initialEndLayoutReady,
  initialPlace,
  arrival,
  keepsPlace = false,
  onFollowChange,
}: {
  role?: "region" | "group";
  className?: string;
  data: readonly T[];
  keyExtractor(item: T): string;
  renderItem(item: T, index: number): ReactNode;
  label: string;
  footer?: ReactNode;
  header?: ReactNode;
  ref?: Ref<ReadingListHandle>;
  style?: CSSProperties;
  renderAll?: boolean;
  trackScrollEdges?: boolean;
  maintainScrollAtEndThreshold?: number;
  initialEndLayoutReady?: boolean;
  // Where the reader left these rows. Without it the list opens at its end.
  initialPlace?: ReadingPlace;
  // How the reader is taken to an item they just added, wherever they were reading.
  // Any other new row takes its place at once, so a stream never lags behind.
  arrival?(item: T): "glide" | "jump" | undefined;
  // The last rows can be taken back, and what then remains stays where the reader
  // sees it. New rows fill the space below before the list follows them.
  keepsPlace?: boolean;
  // The handle is available for search as soon as it mounts. End position
  // is unknown until the initial scroll has released control of the list.
  onFollowChange?(list: ReadingListHandle, atEnd: boolean | undefined): void;
}) {
  const ownerId = useId();
  const rowSelector = `[data-reading-key][data-reading-owner="${CSS.escape(ownerId)}"]`;
  const root = useRef<HTMLDivElement>(null);
  const [list, setList] = useState<ReadingListHandle | null>(null);
  // Let end-following own size changes during an animated jump. Corrections
  // for newly measured rows can otherwise pull the viewport back from the end.
  // Keep data anchoring for prepended history.
  const followsEnd = useSyncExternalStore(
    useCallback(
      (notify: () => void) =>
        list?.getState().listen("isFollowingEnd", notify) ?? (() => {}),
      [list],
    ),
    () => list?.getState().isFollowingEnd ?? false,
    () => false,
  );
  const currentList = useRef<ReadingListHandle | null>(null);
  const resumeFollowing = useRef<ReadingListHandle | null>(null);
  const [windowed, setWindowed] = useState<ReadingWindow>(() => {
    const index = initialPlace ? data.length - 1 - initialPlace.below : -1;
    return {
      generation: 0,
      anchor:
        initialPlace && index >= 0
          ? { index, viewOffset: -initialPlace.offset }
          : null,
    };
  });
  const visible = useContentVisible();
  const initialEnd = useInitialEndPlacement({
    list,
    currentList,
    waitForHostLayout: initialEndLayoutReady !== undefined && !ref,
    layoutReady: initialEndLayoutReady,
    eligible: visible && !renderAll && freshWindow(windowed),
  });
  const waitingForInitialEnd = initialEnd.waiting;
  const releaseInitialEnd = initialEnd.release;
  useScrollEdges(list, trackScrollEdges && visible);
  useEndHeldThroughLayout(list);
  const renderedAll = useRef(renderAll);
  const [selected, setSelected] = useState<string[]>([]);
  const [focused, setFocused] = useState<FocusedRow | null>(null);
  const allowFollow = focused?.mode !== "anchor";
  const { followEnd, space } = useTail({
    list,
    data,
    keyExtractor,
    followsEnd,
    arrival,
    keepsPlace,
  });
  const following = allowFollow && followsEnd;
  const [composing, setComposing] = useState<string | null>(null);
  const focusOwner = useRef<{ key: string; target: Element } | null>(null);
  const retainFocusVisibility = useRef(true);
  const releaseFocus = useCallback(() => {
    focusOwner.current = null;
    setFocused(null);
    setComposing(null);
  }, []);
  // WebKit reports no blur when the focused element is removed.
  useEffect(() => {
    if (!focused || !root.current) return;
    const observer = new MutationObserver(() => {
      if (focusOwner.current?.target.isConnected === false) releaseFocus();
    });
    observer.observe(root.current, { childList: true, subtree: true });
    return () => observer.disconnect();
  }, [focused, releaseFocus]);
  const publish = useEffectEvent(
    (value: ReadingListHandle, atEnd: boolean | undefined) =>
      onFollowChange?.(value, atEnd),
  );
  const bind = useCallback(
    (value: ReadingListHandle | null) => {
      currentList.current = value;
      setList(value);
      if (typeof ref === "function") return ref(value);
      if (ref) ref.current = value;
    },
    [ref],
  );
  useEffect(() => {
    if (!list) return;
    if (waitingForInitialEnd) {
      publish(list, undefined);
      return;
    }
    // A new line moves the end one layout ahead of the reader who follows it.
    if (following) {
      publish(list, true);
      return;
    }
    const state = list.getState();
    publish(list, state.isAtEnd);
    // A disclosure and the scroll that reveals it can move the edge in
    // opposite directions during a single layout. Publish the settled edge.
    let frame: number | undefined;
    const stop = state.listen("isAtEnd", () => {
      if (frame !== undefined) return;
      frame = requestAnimationFrame(() => {
        frame = undefined;
        publish(list, list.getState().isAtEnd);
      });
    });
    return () => {
      stop();
      if (frame !== undefined) cancelAnimationFrame(frame);
    };
  }, [list, waitingForInitialEnd, following]);
  useLayoutEffect(() => {
    if (!list || !visible) return;
    const shouldFollow = resumeFollowing.current === list;
    resumeFollowing.current = null;
    if (shouldFollow) void list.scrollToEnd({ animated: false });
    return () => {
      // A replaced windowed list is already unmounted; only the live list settles.
      if (currentList.current !== list) return;
      // Cancelling a pending scroll also clears Legend's end-following intent.
      const following = list.getState().isFollowingEnd;
      resumeFollowing.current = following ? list : null;
      releaseInitialEnd();
      list.cancelScroll();
      if (!following) list.anchorVisibleContent();
    };
  }, [list, releaseInitialEnd, visible]);
  const compact = useEffectEvent(() => {
    const node = root.current;
    if (
      !visible ||
      !renderedAll.current ||
      renderAll ||
      !node ||
      !list ||
      currentList.current !== list
    )
      return;
    const ownsFocus = () => {
      const active = node.ownerDocument.activeElement;
      return (
        active &&
        (node.contains(active) || focusOwner.current?.target === active)
      );
    };
    if (ownsFocus()) return;

    renderedAll.current = false;
    // Legend keeps every container it has filled, so ending a complete render
    // starts a fresh windowed list once the reader can release its focus owner.
    const state = list.getState();
    // A fresh list already allocates a viewport of estimated rows plus its buffer.
    if (
      state.data.length <=
        Math.ceil(state.scrollLength / ESTIMATED_ITEM_SIZE) ||
      (state.startBuffered === 0 && state.endBuffered === state.data.length - 1)
    )
      return;
    replaceWindow(node, (transition) => {
      // Focus or a new search may have arrived while the snapshot was taken.
      if (currentList.current === list && ownsFocus())
        renderedAll.current = true;
      if (currentList.current !== list || renderedAll.current) {
        transition?.skipTransition();
        return;
      }
      const state = list.getState();
      const anchor = state.isAtEnd
        ? undefined
        : list.anchorVisibleContent({ hold: false });
      const index = anchor && state.indexByKey(anchor.key);
      const frames = visibleFrames(list);
      setWindowed((previous) => ({
        generation: previous.generation + 1,
        restoring: { frames, transition },
        anchor:
          anchor && index !== undefined
            ? { index, key: anchor.key, viewOffset: -anchor.offset }
            : null,
      }));
    });
  });
  useLayoutEffect(() => {
    if (renderAll) renderedAll.current = true;
  }, [renderAll]);
  useEffect(() => {
    // A revealed reader can get its original focus back in a parent layout effect.
    compact();
  }, [renderAll, list, visible]);
  const selectionChanged = useEffectEvent(() => {
    const node = root.current;
    if (!list || !node) return;
    const rows = selectedRows(node, rowSelector);
    const indices = rows
      .map((row) => list.getState().indexByKey(row.dataset.readingKey!))
      .filter((index): index is number => index !== undefined);
    if (!indices.length) {
      if (selected.length) setSelected([]);
      return;
    }
    const from = indices.reduce((left, right) => Math.min(left, right));
    const to = indices.reduce((left, right) => Math.max(left, right));
    const keys = data.slice(from, to + 1).map(keyExtractor);
    if (
      keys.length === selected.length &&
      keys.every((key, index) => key === selected[index])
    )
      return;
    releaseInitialEnd();
    list.cancelScroll();
    list.anchorVisibleContent({ key: rows[0]!.dataset.readingKey });
    setSelected(keys);
  });
  useEffect(() => {
    const owner = root.current?.ownerDocument;
    if (!owner) return;
    const view = owner.defaultView;
    let frame: number | undefined;
    const focusChanged = (event?: FocusEvent) => {
      selectionChanged();
      // Focus can move before a new request to render the full list has committed.
      if (event && view && renderedAll.current && frame === undefined) {
        frame = view.requestAnimationFrame(() => {
          frame = undefined;
          compact();
        });
      }
      if (focusOwner.current?.target === (event?.target ?? owner.activeElement))
        return;
      releaseFocus();
    };
    const focusLost = (event: FocusEvent) => {
      // Clicking a non-focusable surface can leave without a matching focusin.
      if (!event.relatedTarget && focusOwner.current) focusChanged();
    };
    selectionChanged();
    focusChanged();
    owner.addEventListener("selectionchange", selectionChanged);
    owner.addEventListener("focusin", focusChanged);
    owner.addEventListener("focusout", focusLost);
    return () => {
      owner.removeEventListener("selectionchange", selectionChanged);
      owner.removeEventListener("focusin", focusChanged);
      owner.removeEventListener("focusout", focusLost);
      if (frame !== undefined) view?.cancelAnimationFrame(frame);
    };
  }, [list, rowSelector, releaseFocus]);
  useFocusedControlVisible({
    root,
    rowSelector,
    focused,
    list,
    visible,
    retain: retainFocusVisibility,
  });
  // A tall row's saved offset can land several estimated rows past its start.
  // Measure that row in the first window before releasing it to virtualization.
  const { restoring } = windowed;
  const pinned = pinnedKeys(
    new Set(data.map(keyExtractor)),
    selected,
    focused?.key ?? null,
    composing,
    restoring ? (windowed.anchor?.key ?? null) : null,
  );
  // Search can reopen before the first measurement. Expanding the new
  // window then would apply its anchor correction twice.
  const alwaysRender =
    renderAll && !restoring ? { top: data.length } : { keys: pinned };
  useLayoutEffect(() => {
    if (!renderAll || restoring || !list || currentList.current !== list)
      return;
    const frames = visibleFrames(list);
    const atEnd = list.getState().isAtEnd;
    if (!atEnd) list.cancelScroll();
    const anchor = atEnd ? undefined : list.anchorVisibleContent();
    // Reordering mounted rows can clear inner offsets and truncate a
    // fractional outer scroll position. Re-align before the next paint.
    if (frames.size || anchor)
      queueMicrotask(() => {
        if (currentList.current !== list) return;
        if (anchor) {
          const previous = windowed.anchor;
          // WebKit truncates the initial scroll and the next measurement
          // separately. Don't accumulate a pixel on each return to Find.
          const offset =
            previous?.key === anchor.key &&
            Math.abs(previous.viewOffset + anchor.offset) <= 1
              ? -previous.viewOffset
              : anchor.offset;
          alignWindow(list, anchor.key, offset);
        }
        restoreFrames(list, frames);
      });
  }, [list, renderAll, restoring, windowed.anchor]);
  const ready = () => {
    const reader = currentList.current;
    if (!restoring || !reader) return;
    const { anchor } = windowed;
    if (anchor?.key) alignWindow(reader, anchor.key, -anchor.viewOffset);
    restoreFrames(reader, restoring.frames);
    restoring.transition?.skipTransition();
    setWindowed(({ generation, anchor }) => ({ generation, anchor }));
  };
  return (
    <div
      ref={root}
      data-slot="reading-list"
      style={{ display: "flex", flex: 1, minHeight: 0, minWidth: 0, ...style }}
      onFocusCapture={waitingForInitialEnd ? releaseInitialEnd : undefined}
      onWheelCapture={() => {
        releaseInitialEnd();
        retainFocusVisibility.current = false;
      }}
      onInputCapture={() => {
        retainFocusVisibility.current = true;
      }}
      onClickCapture={(event) => {
        // Reopening the same control after scrolling need not move focus.
        const trigger =
          event.target instanceof Element &&
          event.target.closest('[aria-expanded="false"]');
        if (!trigger) return;
        retainFocusVisibility.current = true;
        // At the end Legend ignores a new anchor until following is interrupted.
        // Release it on expansion, so tabbing past a disclosure keeps following.
        if (trigger.closest(PASSAGE)) list?.cancelScroll();
      }}
      onPointerDownCapture={(event) => {
        releaseInitialEnd();
        if (event.target === readingViewport(list))
          retainFocusVisibility.current = false;
      }}
    >
      <LegendList
        key={windowed.generation}
        ref={bind}
        role={role}
        aria-label={label}
        tabIndex={0}
        onKeyDown={(event) => readerKeyDown(event, currentList.current)}
        className={className}
        contentContainerClassName="reading-list-content"
        data={data}
        extraData={renderItem}
        keyExtractor={keyExtractor}
        estimatedItemSize={ESTIMATED_ITEM_SIZE}
        recycleItems={false}
        maintainVisibleContentPosition={{
          data: true,
          size: !allowFollow || !followsEnd,
        }}
        maintainScrollAtEnd={allowFollow && followEnd}
        maintainScrollAtEndThreshold={maintainScrollAtEndThreshold}
        onReady={restoring ? ready : initialEnd.onReady}
        onLayout={initialEnd.onLayout}
        anchoredEndSpace={space}
        initialScrollAtEnd={windowed.anchor === null}
        initialScrollIndex={windowed.anchor ?? undefined}
        alwaysRender={alwaysRender}
        style={{
          width: "100%",
          height: "100%",
          minHeight: 0,
          flex: 1,
        }}
        ListHeaderComponent={header ? <>{header}</> : undefined}
        ListFooterComponent={footer ? <>{footer}</> : undefined}
        renderItem={({ item, index }) => {
          const key = keyExtractor(item);
          return (
            <div
              data-reading-key={key}
              data-reading-owner={ownerId}
              onFocusCapture={(event) => {
                retainFocusVisibility.current = true;
                focusOwner.current = { key, target: event.target };
                const mode = readingFocus(event.target);
                setFocused({ key, mode });
                // Let Legend retain end-follow intent during a focus-only visit.
                const state = list?.getState();
                if (mode !== "anchor" && state?.isFollowingEnd) return;
                if (!state?.isAtEnd || !state.isFollowingEnd)
                  list?.cancelScroll();
                list?.anchorVisibleContent({ key });
              }}
              onCompositionStartCapture={() => {
                retainFocusVisibility.current = true;
                setComposing(key);
                list?.cancelScroll();
              }}
              onCompositionEndCapture={() => setComposing(null)}
            >
              {renderItem(item, index)}
            </div>
          );
        }}
      />
    </div>
  );
}
