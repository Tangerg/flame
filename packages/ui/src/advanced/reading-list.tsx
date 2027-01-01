import {
  useCallback,
  useEffect,
  useEffectEvent,
  useId,
  useLayoutEffect,
  useRef,
  useState,
  useSyncExternalStore,
  type KeyboardEvent,
  type ReactNode,
  type Ref,
  type RefObject,
} from "react";
import { flushSync } from "react-dom";
import { LegendList } from "@legendapp/list/react";
import * as stylex from "@stylexjs/stylex";
import { clsx } from "clsx";
import { useContentVisible } from "../content-visibility";
import { focusBar } from "../focus-bar";
import { isImeKey } from "../keyboard";
import { onResize } from "../resize";
import {
  changesSize,
  readingViewport,
  useEndHeldThroughLayout,
  useReadingEnd,
  type ReadingListHandle,
} from "./reading-end";
import {
  isReaderKey,
  scrollReaderWithForeignSelection,
  scrollReaderWithLocalArrow,
} from "../reader-selection";
import { scrollWithHorizontalArrow } from "../basic/scroll-region";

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

// Tells of what moves the start or the end of a list, once it has settled. A disclosure and
// the scroll that reveals it can move the end in opposite directions during a single layout.
function onEdgesMove(
  list: ReadingListHandle,
  viewport: HTMLElement,
  tell: () => void,
): () => void {
  let frame = 0;
  const schedule = () => {
    if (frame) return;
    frame = requestAnimationFrame(() => {
      frame = 0;
      tell();
    });
  };
  const { listen } = list.getState();
  const stops = [
    // Legend resizes the content inside its row observer. Observing that parent
    // again creates a resize loop for each frame of an expanding message.
    onResize([viewport], schedule),
    listen("totalSize", schedule),
    listen("footerSize", schedule),
    listen("anchoredEndSpaceSize", schedule),
    listen("isAtEnd", schedule),
  ];
  viewport.addEventListener("scroll", schedule, { passive: true });
  return () => {
    for (const stop of stops) {
      stop();
    }
    viewport.removeEventListener("scroll", schedule);
    cancelAnimationFrame(frame);
  };
}

function useScrollEdges(list: ReadingListHandle | null, visible: boolean) {
  useLayoutEffect(() => {
    const viewport = visible && readingViewport(list);
    if (!list || !viewport) return;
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
    publishEdges();
    const stop = onEdgesMove(list, viewport, publishEdges);
    return () => {
      stop();
      viewport.removeAttribute("data-scroll-before");
      viewport.removeAttribute("data-scroll-after");
    };
  }, [list, visible]);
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
      if (
        focused.mode === "group" &&
        list.getState().isFollowingEnd &&
        bounds.top >= start
      ) {
        return;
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
    const observer = new ResizeObserver(reveal);
    observer.observe(viewport);
    observer.observe(row);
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

// Legend takes the new height of a shorter row a frame later, in case it is about to grow
// again. A row that folds is shorter on every frame, and what follows it would then move on
// every second one.
function observeFoldingRows(list: RefObject<ReadingListHandle | null>) {
  const heights = new WeakMap<Element, number>();
  return new ResizeObserver((entries) => {
    const state = list.current?.getState();
    for (const { target, borderBoxSize } of entries) {
      const height = borderBoxSize[0]!.blockSize;
      const last = heights.get(target);
      heights.set(target, height);
      if (!state || last === undefined || height >= last) continue;
      if (!target.getAnimations({ subtree: true }).some(changesSize)) continue;
      const key = (target as HTMLElement).dataset.readingKey!;
      const index = state.indexByKey(key);
      const item = index !== undefined && state.elementAtIndex(index);
      if (!item) continue;
      const size = item.getBoundingClientRect();
      list.current?.setItemSize(key, size);
    }
  });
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
  endRoom,
  header,
  ref,
  wrapped = true,
  renderAll = false,
  maintainScrollAtEndThreshold,
  initialEndLayoutReady,
  initialPlace,
  isOwn,
  keepsStart,
  keepsPlace = false,
  onStartReached,
  onFollowChange,
}: {
  role?: "region" | "group";
  className?: string;
  data: readonly T[];
  keyExtractor(item: T): string;
  renderItem(item: T, index: number): ReactNode;
  label: string;
  footer?: ReactNode;
  // Stays free below all of it. A reader with nothing else left to see is at the end.
  endRoom?: string;
  header?: ReactNode;
  ref?: Ref<ReadingListHandle>;
  // Rows that do not wrap keep their own width, and the list scrolls sideways too.
  wrapped?: boolean;
  renderAll?: boolean;
  maintainScrollAtEndThreshold?: number;
  initialEndLayoutReady?: boolean;
  // Where the reader left these rows. Without it the list opens at its end.
  initialPlace?: ReadingPlace;
  // An item that the reader just added themselves. The list takes them to it wherever
  // they were reading and holds it at the top of the view, over a space for what follows.
  isOwn?(item: T): boolean;
  // While an item like this grows, the list follows it only until its start is in the
  // upper third of the view, and leaves the rest to the reader.
  keepsStart?(item: T): boolean;
  // The last rows can be taken back. What then remains stays where the reader sees it,
  // and new rows fill the space below before the list follows them.
  keepsPlace?: boolean;
  // The first row is less than a view away. Rows put before it leave the reader in place.
  onStartReached?(): void;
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
  useScrollEdges(list, visible);
  useEndHeldThroughLayout(list);
  const foldingRows = useRef<ResizeObserver | null>(null);
  const measureRow = useCallback((row: HTMLElement | null) => {
    if (!row) return;
    const rows = foldingRows.current ?? observeFoldingRows(currentList);
    foldingRows.current = rows;
    rows.observe(row);
    return () => rows.unobserve(row);
  }, []);
  const renderedAll = useRef(renderAll);
  const [selected, setSelected] = useState<string[]>([]);
  const [focused, setFocused] = useState<FocusedRow | null>(null);
  const allowFollow = focused?.mode !== "anchor";
  const { followEnd, space, blank, riding, stay } = useReadingEnd({
    list,
    data,
    keyExtractor,
    isOwn,
    keepsStart,
    keepsPlace,
  });
  // What the reader does in the list leaves them where they are.
  const stop = useCallback(() => {
    stay();
    currentList.current?.cancelScroll();
  }, [stay]);
  const following = riding || (allowFollow && followsEnd);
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
  const wheelTurned = useEffectEvent(() => {
    releaseInitialEnd();
    stay();
    retainFocusVisibility.current = false;
  });
  useLayoutEffect(() => {
    const node = root.current!;
    // Around each scroll of its own, Legend has a listener that can stop the wheel.
    // Browsers go through the whole list when the only one comes or goes, so one stays.
    const options = { capture: true, passive: false };
    node.addEventListener("wheel", wheelTurned, options);
    return () => node.removeEventListener("wheel", wheelTurned, options);
  }, []);
  const publish = useEffectEvent(
    (value: ReadingListHandle, atEnd: boolean | undefined) =>
      onFollowChange?.(value, atEnd),
  );
  const roomBelow = useRef<HTMLDivElement>(null);
  const isAtEnd = useEffectEvent((value: ReadingListHandle) => {
    const { isAtEnd, distanceFromEnd } = value.getState();
    if (isAtEnd) return true;
    const room = roomBelow.current?.offsetHeight ?? 0;
    return distanceFromEnd <= room + (space ? blank.current : 0);
  });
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
    const tell = () => publish(list, isAtEnd(list));
    tell();
    const viewport = readingViewport(list);
    if (viewport) return onEdgesMove(list, viewport, tell);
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
      const following = stay() || list.getState().isFollowingEnd;
      resumeFollowing.current = following ? list : null;
      releaseInitialEnd();
      list.cancelScroll();
      if (!following) list.anchorVisibleContent();
    };
  }, [list, releaseInitialEnd, stay, visible]);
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
    stop();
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
    if (!atEnd) stop();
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
      data-fills-below={space && ""}
      data-unwrapped={wrapped ? undefined : ""}
      {...stylex.props(focusBar.surface)}
      onFocusCapture={waitingForInitialEnd ? releaseInitialEnd : undefined}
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
        if (trigger.closest(PASSAGE)) stop();
      }}
      onPointerDownCapture={(event) => {
        releaseInitialEnd();
        stay();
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
        onKeyDown={(event) => {
          if (isReaderKey(event, event.currentTarget)) stay();
          readerKeyDown(event, currentList.current);
        }}
        className={clsx(
          "reading-viewport",
          stylex.props(focusBar.pane).className,
          className,
        )}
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
        onStartReached={onStartReached}
        onStartReachedThreshold={1}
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
        ListFooterComponent={
          footer || endRoom ? (
            <>
              {footer}
              {endRoom && (
                <div
                  ref={roomBelow}
                  aria-hidden="true"
                  style={{ height: endRoom }}
                />
              )}
            </>
          ) : undefined
        }
        renderItem={({ item, index }) => {
          const key = keyExtractor(item);
          return (
            <div
              ref={measureRow}
              data-reading-key={key}
              data-reading-owner={ownerId}
              onFocusCapture={(event) => {
                retainFocusVisibility.current = true;
                focusOwner.current = { key, target: event.target };
                const mode = readingFocus(event.target);
                setFocused({ key, mode });
                // Let Legend retain end-follow intent during a focus-only visit.
                const state = list?.getState();
                if (mode !== "anchor" && (riding || state?.isFollowingEnd)) {
                  return;
                }
                if (!state?.isAtEnd || !state.isFollowingEnd) stop();
                list?.anchorVisibleContent({ key });
              }}
              onCompositionStartCapture={() => {
                retainFocusVisibility.current = true;
                setComposing(key);
                stop();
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
