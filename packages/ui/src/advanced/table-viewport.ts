import type { KeyboardEvent } from "react";
import { handoffFocus } from "../focus";
import { isReaderKey } from "../reader-selection";
import { readingRangeRevealed } from "./reading-range";
import { trackReadingWidth } from "./reading-width";
import { hasScrollRange } from "../scroll-reach";
import { scrollWithHorizontalArrow } from "../basic/scroll-region";

const SCROLL_EDGE_TOLERANCE = 0.5;

export function headerActionInset(
  table: HTMLTableElement,
  direction: string,
  width: number,
): number | undefined {
  const head = table.tHead;
  if (
    head?.rows.length !== 1 ||
    getComputedStyle(table).direction !== direction
  )
    return;
  const cells = head.rows[0]!.cells;
  const end = cells.item(cells.length - 1);
  if (!end) return;
  const box = end.getBoundingClientRect();
  if (box.width < width) return;
  const gap = parseFloat(getComputedStyle(end).paddingInlineStart);
  // A right-aligned number column can leave the free space before its label.
  const content = table.ownerDocument.createRange();
  content.selectNodeContents(end);
  const label = content.getBoundingClientRect();
  const after =
    direction === "rtl" ? label.left - box.left : box.right - label.right;
  if (!label.width || after >= width + gap) return 0;
  const inset = after + label.width + gap;
  return box.width - inset >= width ? inset : undefined;
}

// The preview has wider outer gutters. Compare the space for the numbers
// independently of the padding that the last column contributes.
export function numericColumnWidth(cells: HTMLTableCellElement[]) {
  if (
    !cells.every(
      (cell) => cell.hasAttribute("data-numeric") && cell.colSpan === 1,
    )
  )
    return 0;
  const widths = cells.map((cell) => {
    const style = getComputedStyle(cell);
    return (
      cell.offsetWidth -
      parseFloat(style.paddingLeft) -
      parseFloat(style.paddingRight)
    );
  });
  if (Math.max(...widths) - Math.min(...widths) > 1) return 0;
  return Math.max(...cells.map((cell) => cell.offsetWidth));
}

interface BodyRowAnchor {
  row: HTMLTableRowElement;
  inset: number;
}

function bodyViewport(table: HTMLTableElement, viewport: HTMLElement) {
  const frame = viewport.getBoundingClientRect();
  // The expanded reader is scaled during the opening transition.
  const scaleX = frame.width / Math.max(viewport.offsetWidth, 1);
  const scaleY = frame.height / Math.max(viewport.offsetHeight, 1);
  const top = frame.top + viewport.clientTop * scaleY;
  const left = frame.left + viewport.clientLeft * scaleX;
  return {
    top: Math.max(top, table.tHead?.getBoundingClientRect().bottom ?? top),
    bottom: top + viewport.clientHeight * scaleY,
    left,
    right: left + viewport.clientWidth * scaleX,
  };
}

function visibleBodyRows(table: HTMLTableElement | null) {
  const viewport = table?.parentElement;
  // Measure against the full box. Reserving space for the horizontal
  // thumb must not keep a short table in vertical scrolling mode.
  if (
    !table ||
    !viewport ||
    !hasScrollRange(viewport.scrollHeight, viewport.offsetHeight)
  )
    return null;

  const { top, bottom } = bodyViewport(table, viewport);
  if (top >= bottom) return null;

  const rows = table.rows;
  const start = table.tHead?.rows.length ?? 0;
  const end = rows.length - (table.tFoot?.rows.length ?? 0);
  if (start >= end) return null;
  // Cells can wrap. Locate each boundary by position without walking every
  // preceding row on each frame of a drag.
  const rowAt = (y: number) => {
    let low = start;
    let high = end - 1;
    while (low < high) {
      const mid = Math.floor((low + high) / 2);
      if (rows[mid]!.getBoundingClientRect().bottom <= y) low = mid + 1;
      else high = mid;
    }
    return low;
  };

  // Sample one line inside each edge so a sliver of padding doesn't count.
  // The expanded view starts at that same row. Resize keeps the exact inset.
  const edge = Math.min(
    (bottom - top) / 2,
    parseFloat(getComputedStyle(table).lineHeight),
  );
  const previewRow = rowAt(top + edge);
  const first = previewRow - start + 1;
  const last = rowAt(bottom - edge) - start + 1;
  const row = rows[rowAt(top + SCROLL_EDGE_TOLERANCE)]!;
  return {
    previewRow,
    count: end - start,
    range: first === last ? String(first) : `${first}–${last}`,
    anchor:
      viewport.scrollTop > 0
        ? { row, inset: Math.max(0, top - row.getBoundingClientRect().top) }
        : null,
  };
}

function anchoredScrollTop(
  viewport: HTMLElement,
  table: HTMLTableElement,
  anchor: BodyRowAnchor,
): number | undefined {
  const { top, bottom } = bodyViewport(table, viewport);
  const bounds = anchor.row.getBoundingClientRect();
  if (top >= bottom || bounds.height <= 0) return;
  const inset = Math.min(anchor.inset, Math.max(0, bounds.height - 1));
  const delta = bounds.top + inset - top;
  return viewport.scrollTop + delta;
}

function inlineTable(viewport: HTMLElement): HTMLTableElement | null {
  const table = viewport.firstElementChild;
  return table instanceof HTMLTableElement ? table : null;
}

function fitsBodyViewport(
  element: Element,
  area: ReturnType<typeof bodyViewport>,
): boolean {
  const bounds = element.getBoundingClientRect();
  return (
    bounds.width > 0 &&
    bounds.height > 0 &&
    bounds.top >= area.top - SCROLL_EDGE_TOLERANCE &&
    bounds.bottom <= area.bottom + SCROLL_EDGE_TOLERANCE &&
    bounds.left >= area.left - SCROLL_EDGE_TOLERANCE &&
    bounds.right <= area.right + SCROLL_EDGE_TOLERANCE
  );
}

function visibleCellFocus(
  viewport: HTMLElement,
  table: HTMLTableElement | null,
): Element | null {
  const focused = viewport.ownerDocument.activeElement;
  if (
    !table ||
    !focused ||
    !table.contains(focused) ||
    table.tHead?.contains(focused)
  ) {
    return null;
  }
  return fitsBodyViewport(focused, bodyViewport(table, viewport))
    ? focused
    : null;
}

export function handleTableKeyDown(
  event: KeyboardEvent<HTMLElement>,
  table: HTMLTableElement | null,
): void {
  if (!table) return;
  const viewport = table.closest<HTMLElement>('[role="region"][aria-label]');
  if (!viewport || !isReaderKey(event, viewport)) return;
  if (event.key !== "Tab") {
    if (!viewport.hasAttribute("data-whole-columns")) return;
    const column = table.tHead?.rows[0]?.cells[1];
    if (!column) return;
    scrollWithHorizontalArrow(
      event,
      (delta) => {
        // WKWebView can paint the relative movement while the thumb
        // already reflects the snapped position. Target the column directly.
        const step = column.getBoundingClientRect().width;
        viewport.scrollTo({
          left: viewport.scrollLeft + Math.sign(delta) * step,
          behavior: "instant",
        });
      },
      viewport,
    );
    return;
  }
  if (viewport.scrollTop <= SCROLL_EDGE_TOLERANCE) return;

  // The scrollport precedes every row in tab order, even after the reader scrolls.
  const area = bodyViewport(table, viewport);
  const actions = table.querySelectorAll<HTMLElement>(
    ':scope > tbody :is(a[href], button, [role="button"][tabindex])',
  );
  for (const action of actions) {
    if (
      action.tabIndex < 0 ||
      !fitsBodyViewport(action, area) ||
      !handoffFocus(viewport, action)
    )
      continue;
    event.preventDefault();
    return;
  }
}

function revealedFocusTop(
  viewport: HTMLElement,
  table: HTMLTableElement,
  focused: Element,
  plannedTop: number,
): number {
  const { top, bottom } = bodyViewport(table, viewport);
  const bounds = focused.getBoundingClientRect();
  if (bounds.height <= 0) return plannedTop;

  // Constrain the row target just enough to reveal the control under the sticky header.
  const min = Math.ceil(viewport.scrollTop + bounds.bottom - bottom);
  const max = Math.floor(viewport.scrollTop + bounds.top - top);
  return min <= max ? Math.max(min, Math.min(max, plannedTop)) : plannedTop;
}

export interface RowRange {
  count: number;
  range: string;
}

/** Lets a table that does not fit its column use the room that the list offers beside it. */
export function trackTableRoom(viewport: HTMLElement) {
  const frame = viewport.closest<HTMLElement>('[data-slot="table-reader"]')!;
  let column = 0;
  let stop: (() => void) | undefined;
  const measure = () => {
    const width = frame.parentElement!.clientWidth;
    // Whether it fits shows only while it has the width of the column.
    if (width !== column) {
      frame.removeAttribute("data-wide");
      stop?.();
      stop = undefined;
    }
    column = width;
    if (
      !frame.hasAttribute("data-wide") &&
      hasScrollRange(viewport.scrollWidth, viewport.clientWidth)
    ) {
      frame.setAttribute("data-wide", "");
      stop = trackReadingWidth(frame);
    }
  };
  measure();
  return { measure, disconnect: () => stop?.() };
}

export function trackTableScroll(
  viewport: HTMLElement,
  showRange: (range: RowRange | null) => void,
  direction: 1 | -1,
) {
  let clientWidth = viewport.clientWidth;
  let scrollWidth = viewport.scrollWidth;
  let clientHeight = viewport.clientHeight;
  let scrollHeight = viewport.scrollHeight;
  let observedLeft = viewport.scrollLeft;
  let observedTop = viewport.scrollTop;
  // A table that initially fits has no scroll event to establish its start.
  let edge: "start" | "end" | undefined = "start";
  const readRows = (table: HTMLTableElement | null) => {
    const rows = visibleBodyRows(table);
    showRange(rows && { range: rows.range, count: rows.count });
    return rows?.anchor ?? null;
  };
  let anchor = readRows(inlineTable(viewport));
  let focused = visibleCellFocus(viewport, inlineTable(viewport));
  const currentWidth = () =>
    viewport.clientWidth === clientWidth &&
    viewport.scrollWidth === scrollWidth;
  const currentHeight = () =>
    viewport.clientHeight === clientHeight &&
    viewport.scrollHeight === scrollHeight;

  const capturePosition = (event?: Event) => {
    // Native clamping can dispatch scroll before the new layout is observed.
    // A deliberate reveal already used the new dimensions.
    const revealed = event?.type === readingRangeRevealed;
    if (!revealed && (clientWidth <= 0 || !currentWidth())) return;
    const {
      scrollLeft: left,
      clientWidth: width,
      scrollWidth: content,
    } = viewport;
    if (hasScrollRange(content, width)) {
      const offset = direction * left;
      if (offset <= 1) edge = "start";
      else if (offset >= content - width - 1) edge = "end";
      else edge = undefined;
    }
    if (!revealed && !currentHeight()) return;
    const top = viewport.scrollTop;
    if (left === observedLeft && top === observedTop) return;

    const table = inlineTable(viewport);
    if (top !== observedTop) anchor = readRows(table);
    focused = visibleCellFocus(viewport, table);
    observedLeft = left;
    observedTop = top;
  };
  const onFocusIn = () => {
    if (currentWidth() && currentHeight()) {
      focused = visibleCellFocus(viewport, inlineTable(viewport));
    }
  };
  const onFocusOut = (event: FocusEvent) => {
    if (
      event.target === focused &&
      focused !== viewport.ownerDocument.activeElement
    ) {
      focused = null;
    }
  };
  capturePosition();
  viewport.addEventListener(readingRangeRevealed, capturePosition);
  viewport.addEventListener("scroll", capturePosition, { passive: true });
  viewport.addEventListener("focusin", onFocusIn);
  viewport.addEventListener("focusout", onFocusOut);

  // A width change keeps the first visible body row where it was.
  const anchoredTop = (table: HTMLTableElement | null, currentTop: number) => {
    if (table && anchor && table.contains(anchor.row))
      return anchoredScrollTop(viewport, table, anchor) ?? currentTop;
    anchor = visibleBodyRows(table)?.anchor ?? null;
    return currentTop;
  };
  const focusRevealingTop = (
    table: HTMLTableElement | null,
    plannedTop: number,
  ) => {
    if (!focused) return plannedTop;
    if (
      table &&
      table.contains(focused) &&
      focused === viewport.ownerDocument.activeElement
    )
      return revealedFocusTop(viewport, table, focused, plannedTop);
    focused = null;
    return plannedTop;
  };

  return {
    measure() {
      const nextClientWidth = viewport.clientWidth;
      const nextScrollWidth = viewport.scrollWidth;
      const nextClientHeight = viewport.clientHeight;
      const nextScrollHeight = viewport.scrollHeight;
      const widthChanged =
        nextClientWidth !== clientWidth || nextScrollWidth !== scrollWidth;
      const heightChanged =
        nextClientHeight !== clientHeight || nextScrollHeight !== scrollHeight;
      if (nextClientWidth <= 0 || nextClientHeight <= 0) return;
      if (!widthChanged && !heightChanged) {
        readRows(inlineTable(viewport));
        return;
      }
      // A new horizontal thumb takes space from the last row. Keep that
      // edge in view without following new rows as a reply streams.
      const keepBottom =
        nextScrollHeight === scrollHeight &&
        hasScrollRange(scrollHeight, clientHeight) &&
        observedTop >= scrollHeight - clientHeight - 1;
      clientWidth = nextClientWidth;
      scrollWidth = nextScrollWidth;
      clientHeight = nextClientHeight;
      scrollHeight = nextScrollHeight;

      // A newly wider cell can move the browser's snap target even when
      // the reader has never left the first column.
      let left: number | undefined;
      if (widthChanged && edge) {
        const target =
          edge === "start"
            ? 0
            : direction * Math.max(0, scrollWidth - clientWidth);
        if (viewport.scrollLeft !== target) left = target;
      }
      const table = inlineTable(viewport);
      const currentTop = viewport.scrollTop;
      let targetTop = currentTop;
      if (keepBottom) targetTop = Math.max(0, scrollHeight - clientHeight);
      else if (widthChanged) targetTop = anchoredTop(table, currentTop);
      const plannedTop = focusRevealingTop(table, targetTop);
      const top =
        Math.abs(plannedTop - currentTop) > SCROLL_EDGE_TOLERANCE
          ? plannedTop
          : undefined;
      if (left !== undefined || top !== undefined) {
        viewport.scrollTo({ left, top, behavior: "instant" });
      }
      // Anchoring the bottom changes which row is at the top. If new
      // rows arrive later, resize from that updated reading position.
      observedLeft = viewport.scrollLeft;
      observedTop = viewport.scrollTop;
      const visibleAnchor = readRows(table);
      if (keepBottom) anchor = visibleAnchor;
    },
    disconnect() {
      viewport.removeEventListener(readingRangeRevealed, capturePosition);
      viewport.removeEventListener("scroll", capturePosition);
      viewport.removeEventListener("focusin", onFocusIn);
      viewport.removeEventListener("focusout", onFocusOut);
    },
  };
}

function trailingVisibleHeaderIndex(
  table: HTMLTableElement | null,
): number | null {
  const viewport = table?.parentElement;
  const header = table?.tHead?.rows.item(0);
  if (!viewport || !header || viewport.clientWidth <= 0) return null;

  const rtl = getComputedStyle(viewport).direction === "rtl";
  if (
    (rtl ? -viewport.scrollLeft : viewport.scrollLeft) <= SCROLL_EDGE_TOLERANCE
  ) {
    return null;
  }

  const left = viewport.getBoundingClientRect().left + viewport.clientLeft;
  const right = left + viewport.clientWidth;
  let trailingEdge = -Infinity;
  let index: number | null = null;
  for (const cell of header.cells) {
    const bounds = cell.getBoundingClientRect();
    const visibleWidth =
      Math.min(right, bounds.right) - Math.max(left, bounds.left);
    const edge = rtl ? -bounds.left : bounds.right;
    if (visibleWidth > SCROLL_EDGE_TOLERANCE && edge > trailingEdge) {
      trailingEdge = edge;
      index = cell.cellIndex;
    }
  }
  return index;
}

function previewColumnOffset(
  viewport: HTMLDivElement,
  table: HTMLTableElement | null,
  index: number | null,
): number {
  if (!table || index === null) return 0;
  const cell = table.tHead?.rows.item(0)?.cells.item(index);
  const viewportWidth = viewport.clientWidth;
  if (!cell || viewportWidth <= 0) return 0;

  const renderedWidth = table.getBoundingClientRect().width;
  const layoutWidth = table.offsetWidth;
  if (renderedWidth <= 0 || layoutWidth <= 0) return 0;
  // Use the table to remove the dialog's entry scale without relying on offset parents.
  const layoutPixels = layoutWidth / renderedWidth;
  const bounds = cell.getBoundingClientRect();
  const left =
    (bounds.left - viewport.getBoundingClientRect().left) * layoutPixels +
    viewport.scrollLeft -
    viewport.clientLeft;
  const width = bounds.width * layoutPixels;
  const rtl = getComputedStyle(viewport).direction === "rtl";
  const start = rtl ? viewportWidth - (left + width) : left;
  // An oversized column can only align its leading edge.
  const distance = Math.min(start, start + width - viewportWidth);
  if (distance <= SCROLL_EDGE_TOLERANCE) return 0;
  return (rtl ? -1 : 1) * Math.ceil(distance);
}

export interface TablePosition {
  rowIndex: number | null;
  headerIndex: number | null;
}

export function tablePosition(table: HTMLTableElement | null): TablePosition {
  return {
    rowIndex: visibleBodyRows(table)?.previewRow ?? null,
    headerIndex: trailingVisibleHeaderIndex(table),
  };
}

export function restoreTablePosition(
  viewport: HTMLDivElement,
  table: HTMLTableElement | null,
  opening: TablePosition,
) {
  const firstRow = table?.tBodies.item(0)?.rows.item(0);
  const row =
    opening.rowIndex === null ? null : table?.rows.item(opening.rowIndex);
  // Row layout offsets are unaffected by the dialog's opening scale.
  const top = row && firstRow ? row.offsetTop - firstRow.offsetTop : 0;
  const left = previewColumnOffset(viewport, table, opening.headerIndex);
  viewport.scrollTo({ top, left, behavior: "instant" });
}
