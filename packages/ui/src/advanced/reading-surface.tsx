import {
  Component,
  type ComponentPropsWithRef,
  type Ref,
  type SyntheticEvent,
} from "react";
import { isInProse } from "../basic/prose";
import {
  closestScrollPort,
  isScrollPort,
  scrollPortsIn,
} from "../basic/scroll-frame";
import { useContentVisible } from "../content-visibility";
import { readingViewport, type ReadingListHandle } from "./reading-end";
import { readingRow } from "./reading-list";

export interface ReadingSurfaceProps extends ComponentPropsWithRef<"div"> {
  reader: ReadingListHandle | null;
  /** A new value tells that the list is about to get another width. */
  widthKey: string | number | boolean;
  /** Whether something else, such as a found passage, holds the reader in place. */
  isHeld?(): boolean;
}

interface Props extends Omit<ReadingSurfaceProps, "ref"> {
  rootRef: Ref<HTMLDivElement> | undefined;
  visible: boolean;
}

const BLOCKS = "p,h1,h2,h3,h4,h5,h6,li,pre,figure,table";

interface BlockAnchor {
  node: HTMLElement;
  line: { text: Text; offset: number } | null;
  portion: number;
  viewportOffset: number;
}

interface ReadingAnchor {
  block: BlockAnchor | null;
  row: ReturnType<ReadingListHandle["anchorVisibleContent"]>;
}

interface PresentationSnapshot {
  anchor: ReadingAnchor;
  width: number;
}

/**
 * The first part of a text between two heights. What scrolls by itself is one
 * part.
 */
function firstPart(
  viewport: HTMLElement,
  start: number,
  end: number,
): HTMLElement | undefined {
  const isShown = (node: HTMLElement) => {
    const { height, top, bottom } = node.getBoundingClientRect();
    return (
      height > 0 &&
      bottom > start &&
      top < end &&
      isInProse(node) &&
      !node.closest("[hidden], [inert]")
    );
  };
  const port = scrollPortsIn(viewport).find(isShown);
  const block = [...viewport.querySelectorAll<HTMLElement>(BLOCKS)].find(
    (node) => isShown(node) && !closestScrollPort(node),
  );
  if (!port || !block) return port ?? block;
  const order = block.compareDocumentPosition(port);
  return order & Node.DOCUMENT_POSITION_PRECEDING ? port : block;
}

function captureAnchor(
  reader: ReadingListHandle,
  viewport: HTMLElement,
): ReadingAnchor | null {
  const view = viewport.getBoundingClientRect();
  // Anchor the first readable line, outside the list's fading edge.
  const start =
    view.top + (parseFloat(getComputedStyle(viewport).scrollPaddingTop) || 0);
  const node = firstPart(viewport, start, view.bottom);
  if (!node) {
    const row = reader.anchorVisibleContent({ hold: false });
    return row ? { block: null, row } : null;
  }

  const bounds = node.getBoundingClientRect();
  let top = Math.max(bounds.top, start);
  let line: BlockAnchor["line"] = null;
  // A table above the reading line can extend through the rest of a turn
  // behind its clip. Its own reader keeps the row, the list keeps the frame.
  if (bounds.top < start && !isScrollPort(node)) {
    const caret = node.ownerDocument.caretRangeFromPoint?.(
      Math.max(bounds.left, view.left) + 2,
      Math.min(bounds.bottom - 1, start + 3),
    );
    if (
      caret &&
      caret.startContainer instanceof Text &&
      node.contains(caret.startContainer)
    ) {
      const rect = caret.getBoundingClientRect();
      if (rect.height && rect.bottom >= start) {
        line = { text: caret.startContainer, offset: caret.startOffset };
        top = rect.top;
      }
    }
  }

  const key = readingRow(reader, node)?.key;
  return {
    block: {
      node,
      line,
      portion: (top - bounds.top) / bounds.height,
      viewportOffset: top - view.top,
    },
    row: reader.anchorVisibleContent({ key, hold: false }),
  };
}

function blockTop(
  anchor: BlockAnchor,
  viewport: HTMLElement,
): number | undefined {
  const { node, line, portion } = anchor;
  if (!viewport.contains(node)) return;
  const bounds = node.getBoundingClientRect();
  if (!bounds.height) return;
  if (line && node.contains(line.text) && line.offset <= line.text.length) {
    const caret = node.ownerDocument.createRange();
    caret.setStart(line.text, line.offset);
    caret.collapse(true);
    const rect = caret.getBoundingClientRect();
    if (rect.height) return rect.top;
  }
  return bounds.top + bounds.height * portion;
}

type ReaderState = ReturnType<ReadingListHandle["getState"]>;

// The reader has re-measured at the new width when its viewport, scroll range
// and content length agree; positions read before then are transient.
function settledAtNewWidth(
  viewport: HTMLElement,
  state: ReaderState,
  previousWidth: number,
): boolean {
  const height = viewport.clientHeight;
  return (
    viewport.clientWidth !== previousWidth &&
    height !== 0 &&
    Math.abs(height - state.scrollLength) <= 1 &&
    Math.abs(Math.max(height, state.contentLength) - viewport.scrollHeight) <= 1
  );
}

// The anchored row's rendered bounds, or null while its measurement is stale.
function measuredRow(
  state: ReaderState,
  row: ReadingAnchor["row"],
): { index: number | undefined; bounds: DOMRect | undefined } | null {
  const index = row ? state.indexByKey(row.key) : undefined;
  const bounds =
    index === undefined
      ? undefined
      : state.elementAtIndex(index)?.getBoundingClientRect();
  if (bounds && index !== undefined) {
    const measured = state.sizeAtIndex(index);
    if (!Number.isFinite(measured) || Math.abs(measured - bounds.height) > 1) {
      return null;
    }
  }
  return { index, bounds };
}

// A text block holds the reading line exactly; the row offset is the fallback.
function anchoredTop(
  { block, row }: ReadingAnchor,
  rowBounds: DOMRect | undefined,
  viewport: HTMLElement,
): number | undefined {
  const top = block ? blockTop(block, viewport) : undefined;
  if (top !== undefined && block) return top - block.viewportOffset;
  return rowBounds && row ? rowBounds.top + row.offset : undefined;
}

class AnchoredSurface extends Component<
  Props,
  unknown,
  PresentationSnapshot | null
> {
  private anchor: ReadingAnchor | null = null;
  private stopSettling: (() => void) | undefined;

  private retire = () => {
    this.anchor = null;
    this.stopSettling?.();
  };

  private retireOnInput = (event: SyntheticEvent<HTMLDivElement>) => {
    if (
      event.target instanceof Node &&
      event.currentTarget.contains(event.target)
    ) {
      this.retire();
    }
  };

  private retireOnScroll = (event: SyntheticEvent<HTMLDivElement>) => {
    // Find can move the reading position from outside this surface. Keep the
    // original passage only through the split's own anchor corrections.
    if (!this.anchor || this.stopSettling) return;
    if (event.target === readingViewport(this.props.reader)) this.retire();
  };

  override getSnapshotBeforeUpdate(
    previous: Props,
  ): PresentationSnapshot | null {
    const { reader, visible, widthKey } = this.props;
    if (
      !visible ||
      !previous.visible ||
      !reader ||
      reader !== previous.reader ||
      widthKey === previous.widthKey ||
      // Find already anchors its visible hit. Moving the top paragraph
      // as well would override it when earlier rows finish wrapping.
      this.props.isHeld?.()
    ) {
      return null;
    }
    const viewport = readingViewport(reader);
    if (!viewport?.isConnected) return null;

    // A presentation can clamp to the physical end while the reader is still reading history.
    const anchor =
      this.anchor ??
      (viewport.scrollHeight - viewport.clientHeight - viewport.scrollTop > 1 &&
      !reader.getState().isFollowingEnd
        ? captureAnchor(reader, viewport)
        : null);
    return anchor ? { anchor, width: viewport.clientWidth } : null;
  }

  override componentDidUpdate(
    previous: Props,
    _state: unknown,
    snapshot: PresentationSnapshot | null,
  ) {
    const { reader, visible, widthKey } = this.props;
    if (!visible || reader !== previous.reader) {
      this.retire();
      return;
    }
    if (widthKey === previous.widthKey) return;
    this.stopSettling?.();
    this.anchor = snapshot?.anchor ?? null;
    if (!snapshot || !reader) return;

    const viewport = readingViewport(reader);
    if (!viewport?.isConnected) {
      this.retire();
      return;
    }

    const { row } = snapshot.anchor;
    let queued = false;
    let frame: number | undefined;
    const settle = () => {
      queued = false;
      if (this.stopSettling !== stop) return;
      if (!viewport.isConnected) {
        this.retire();
        return;
      }
      const state = reader.getState();
      if (!settledAtNewWidth(viewport, state, snapshot.width)) return;
      const placed = measuredRow(state, row);
      if (!placed) return;
      const desiredTop = anchoredTop(snapshot.anchor, placed.bounds, viewport);
      if (desiredTop === undefined) {
        if (!row || placed.index === undefined) {
          this.retire();
          return;
        }
        stop();
        void reader.scrollToKey({
          key: row.key,
          viewPosition: 0,
          viewOffset: -row.offset,
          animated: false,
        });
        return;
      }

      const { width, top } = viewport.getBoundingClientRect();
      const offset = Math.max(
        0,
        Math.min(
          viewport.scrollTop + desiredTop - top,
          viewport.scrollHeight - viewport.clientHeight,
        ),
      );
      // An animated split has several valid intermediate layouts. Keep the
      // same paragraph anchored until the viewport stops changing width.
      if (frame !== undefined) cancelAnimationFrame(frame);
      frame = requestAnimationFrame(() => {
        frame = undefined;
        if (viewport.getBoundingClientRect().width === width) stop();
      });
      if (Math.abs(offset - viewport.scrollTop) > 1) {
        void reader.scrollToOffset({ offset, animated: false });
      }
    };
    const schedule = () => {
      if (queued) return;
      queued = true;
      // Read geometry after the current resize notifications finish.
      queueMicrotask(settle);
    };
    const state = reader.getState();
    const observer = new ResizeObserver(schedule);
    const stopSize = state.listen("totalSize", schedule);
    const stopPosition = state.listen("lastPositionUpdate", schedule);
    const stop = () => {
      if (frame !== undefined) cancelAnimationFrame(frame);
      observer.disconnect();
      stopSize();
      stopPosition();
      this.stopSettling = undefined;
    };
    this.stopSettling = stop;
    observer.observe(viewport);
    const index = row ? state.indexByKey(row.key) : undefined;
    const item = index === undefined ? undefined : state.elementAtIndex(index);
    if (item) observer.observe(item);
    schedule();
  }

  override componentWillUnmount() {
    this.retire();
  }

  override render() {
    const {
      reader: _reader,
      isHeld: _isHeld,
      visible: _visible,
      widthKey: _widthKey,
      rootRef,
      ...props
    } = this.props;
    return (
      <div
        ref={rootRef}
        {...props}
        onClickCapture={this.retireOnInput}
        onScrollCapture={this.retireOnScroll}
        onWheelCapture={this.retireOnInput}
        onFocusCapture={this.retireOnInput}
        onPointerDownCapture={this.retireOnInput}
        onKeyDownCapture={this.retireOnInput}
      />
    );
  }
}

/** Around a ReadingList. The passage at the top stays there as the list gets another width. */
export function ReadingSurface({ ref, ...props }: ReadingSurfaceProps) {
  return (
    <AnchoredSurface {...props} rootRef={ref} visible={useContentVisible()} />
  );
}
