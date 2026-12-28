import * as stylex from "@stylexjs/stylex";
import { iconGlyph } from "@/ui/icons/index";
import {
  useCallback,
  useId,
  useLayoutEffect,
  useRef,
  useState,
  type KeyboardEvent,
  type ReactNode,
  type RefObject,
} from "react";
import { FileReferencePresentationContext } from "@/features/workspace/public/FileRefLink";
import { copyRichText } from "@/lib/clipboard";
import { useT } from "@/lib/i18n/index";
import {
  Button,
  CopyButton,
  handoffFocus,
  Icon,
  isImeKey,
  LightboxDialog,
  ScrollFrame,
  scrollReaderWithForeignSelection,
  scrollReaderWithLocalArrow,
  Tooltip,
  useContentVisible,
} from "@flame/ui";
import { type } from "@flame/ui/tokens.stylex";
import { useScrollReach } from "@/ui/atoms/use-scroll-reach";
interface Props {
  markdownSource: string;
  bodyRowCount: number;
  children?: ReactNode;
}

const SCROLL_EDGE_TOLERANCE = 0.5;

function headerActionInset(
  table: HTMLTableElement,
  direction: string,
  width: number,
): number | undefined {
  const head = table.tHead;
  if (head?.rows.length !== 1 || getComputedStyle(table).direction !== direction) return;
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
  const after = direction === "rtl" ? label.left - box.left : box.right - label.right;
  if (!label.width || after >= width + gap) return 0;
  const inset = after + label.width + gap;
  return box.width - inset >= width ? inset : undefined;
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
  if (!table || !viewport || viewport.scrollHeight <= viewport.clientHeight) return null;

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
  const edge = Math.min((bottom - top) / 2, parseFloat(getComputedStyle(table).lineHeight));
  const previewRow = rowAt(top + edge);
  const first = previewRow - start + 1;
  const last = rowAt(bottom - edge) - start + 1;
  const row = rows[rowAt(top + SCROLL_EDGE_TOLERANCE)]!;
  return {
    previewRow,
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

function fitsBodyViewport(element: Element, area: ReturnType<typeof bodyViewport>): boolean {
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

function visibleCellFocus(viewport: HTMLElement, table: HTMLTableElement | null): Element | null {
  const focused = viewport.ownerDocument.activeElement;
  if (!table || !focused || !table.contains(focused) || table.tHead?.contains(focused)) {
    return null;
  }
  return fitsBodyViewport(focused, bodyViewport(table, viewport)) ? focused : null;
}

function tabToVisibleBodyAction(
  event: KeyboardEvent<HTMLElement>,
  table: HTMLTableElement | null,
): void {
  if (
    !table ||
    event.key !== "Tab" ||
    event.defaultPrevented ||
    !event.cancelable ||
    event.shiftKey ||
    event.altKey ||
    event.ctrlKey ||
    event.metaKey ||
    isImeKey(event.nativeEvent)
  )
    return;

  const viewport = table.closest<HTMLElement>('[role="region"][aria-label]');
  if (
    !viewport ||
    event.target !== viewport ||
    viewport.ownerDocument.activeElement !== viewport ||
    viewport.scrollTop <= SCROLL_EDGE_TOLERANCE
  )
    return;

  // The scrollport precedes every row in tab order, even after the reader scrolls.
  const area = bodyViewport(table, viewport);
  const actions = table.querySelectorAll<HTMLElement>(
    ':scope > tbody :is(a[href], button, [role="button"][tabindex])',
  );
  for (const action of actions) {
    if (action.tabIndex < 0 || !fitsBodyViewport(action, area) || !handoffFocus(viewport, action))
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

function trackTableScroll(
  viewport: HTMLElement,
  showRange: (range: string) => void,
  direction: 1 | -1,
) {
  let clientWidth = viewport.clientWidth;
  let scrollWidth = viewport.scrollWidth;
  let clientHeight = viewport.clientHeight;
  let scrollHeight = viewport.scrollHeight;
  let observedLeft = viewport.scrollLeft;
  let observedTop = viewport.scrollTop;
  let edge: "start" | "end" | undefined;
  const readRows = (table: HTMLTableElement | null) => {
    const rows = visibleBodyRows(table);
    showRange(rows?.range ?? "");
    return rows?.anchor ?? null;
  };
  let anchor = readRows(inlineTable(viewport));
  let focused = visibleCellFocus(viewport, inlineTable(viewport));
  const currentWidth = () =>
    viewport.clientWidth === clientWidth && viewport.scrollWidth === scrollWidth;
  const currentHeight = () =>
    viewport.clientHeight === clientHeight && viewport.scrollHeight === scrollHeight;

  const onScroll = () => {
    // Native clamping can dispatch scroll before the new layout is observed.
    if (clientWidth <= 0 || !currentWidth()) return;
    const left = viewport.scrollLeft;
    if (scrollWidth > clientWidth + 1) {
      const offset = direction * left;
      if (offset <= 1) edge = "start";
      else if (offset >= scrollWidth - clientWidth - 1) edge = "end";
      else edge = undefined;
    }
    if (!currentHeight()) return;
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
    if (event.target === focused && focused !== viewport.ownerDocument.activeElement) {
      focused = null;
    }
  };
  onScroll();
  viewport.addEventListener("scroll", onScroll, { passive: true });
  viewport.addEventListener("focusin", onFocusIn);
  viewport.addEventListener("focusout", onFocusOut);

  // A width change keeps the first visible body row where it was.
  const anchoredTop = (table: HTMLTableElement | null, currentTop: number) => {
    if (table && anchor && table.contains(anchor.row))
      return anchoredScrollTop(viewport, table, anchor) ?? currentTop;
    anchor = visibleBodyRows(table)?.anchor ?? null;
    return currentTop;
  };
  const focusRevealingTop = (table: HTMLTableElement | null, plannedTop: number) => {
    if (!focused) return plannedTop;
    if (table && table.contains(focused) && focused === viewport.ownerDocument.activeElement)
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
      const widthChanged = nextClientWidth !== clientWidth || nextScrollWidth !== scrollWidth;
      const heightChanged = nextClientHeight !== clientHeight || nextScrollHeight !== scrollHeight;
      if (nextClientWidth <= 0 || nextClientHeight <= 0 || (!widthChanged && !heightChanged)) {
        return;
      }
      clientWidth = nextClientWidth;
      scrollWidth = nextScrollWidth;
      clientHeight = nextClientHeight;
      scrollHeight = nextScrollHeight;

      // A newly wider cell can move the browser's snap target even when
      // the reader has never left the first column.
      let left: number | undefined;
      if (widthChanged && edge) {
        const target = edge === "start" ? 0 : direction * Math.max(0, scrollWidth - clientWidth);
        if (viewport.scrollLeft !== target) left = target;
      }
      const table = inlineTable(viewport);
      const currentTop = viewport.scrollTop;
      const plannedTop = focusRevealingTop(
        table,
        widthChanged ? anchoredTop(table, currentTop) : currentTop,
      );
      const top =
        Math.abs(plannedTop - currentTop) > SCROLL_EDGE_TOLERANCE ? plannedTop : undefined;
      if (left !== undefined || top !== undefined) {
        viewport.scrollTo({ left, top, behavior: "instant" });
      }
      // Keep the row and focused control through our own scroll and native clamp.
      observedLeft = viewport.scrollLeft;
      observedTop = viewport.scrollTop;
      readRows(table);
    },
    disconnect() {
      viewport.removeEventListener("scroll", onScroll);
      viewport.removeEventListener("focusin", onFocusIn);
      viewport.removeEventListener("focusout", onFocusOut);
    },
  };
}

function trailingVisibleHeaderIndex(table: HTMLTableElement | null): number | null {
  const viewport = table?.parentElement;
  const header = table?.tHead?.rows.item(0);
  if (!viewport || !header || viewport.clientWidth <= 0) return null;

  const rtl = getComputedStyle(viewport).direction === "rtl";
  if ((rtl ? -viewport.scrollLeft : viewport.scrollLeft) <= SCROLL_EDGE_TOLERANCE) {
    return null;
  }

  const left = viewport.getBoundingClientRect().left + viewport.clientLeft;
  const right = left + viewport.clientWidth;
  let trailingEdge = -Infinity;
  let index: number | null = null;
  for (const cell of header.cells) {
    const bounds = cell.getBoundingClientRect();
    const visibleWidth = Math.min(right, bounds.right) - Math.max(left, bounds.left);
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

function useRowLabels(
  tableRef: RefObject<HTMLTableElement | null>,
  children: ReactNode,
  enabled = true,
) {
  useLayoutEffect(() => {
    if (!enabled) return;
    const table = tableRef.current;
    const frame = table?.parentElement;
    const port = frame?.closest<HTMLElement>('[role="region"]');
    const columns = Array.from(table?.tHead?.rows[0]?.cells ?? []);
    const first = columns[0];
    if (!table || !frame || !port || !first || columns.length < 3) return;
    // Don't leave links or a whole column behind the row labels.
    if (table.querySelector("a, button, input, [tabindex]")) return;
    const release = () => {
      delete frame.dataset.pinnedColumn;
      frame.removeAttribute("data-whole-columns");
    };
    const measure = () => {
      const width = port.clientWidth;
      const label = first.offsetWidth;
      const fits =
        table.offsetWidth > width &&
        label > 0 &&
        label <= Math.round(width / 3) &&
        columns.every((cell) => cell.offsetWidth <= width - label);
      if (!fits) return release();
      frame.toggleAttribute("data-pinned-column", true);
      // Snap only when both edges can land between columns. A mixed-width
      // table must be free to reveal any part of a cell.
      const step = width / Math.round(width / label);
      frame.toggleAttribute(
        "data-whole-columns",
        frame === port && columns.every((cell) => Math.abs(cell.offsetWidth - step) < 1),
      );
    };
    measure();
    const resize = new ResizeObserver(measure);
    resize.observe(port);
    for (const cell of columns) resize.observe(cell);
    return () => {
      resize.disconnect();
      release();
    };
  }, [enabled, tableRef, children]);
}

function TablePreview({
  tableRef,
  children,
}: {
  tableRef: RefObject<HTMLTableElement | null>;
  children: ReactNode;
}) {
  useRowLabels(tableRef, children);
  return (
    <div className="md md-table-preview" data-prose="">
      <table ref={tableRef} dir="auto" data-slot="prose-table">
        {children}
      </table>
    </div>
  );
}

export function MarkdownTable({ markdownSource, bodyRowCount, children }: Props) {
  const t = useT();
  const visible = useContentVisible();
  const [range, setRange] = useState("");
  const tableRef = useRef<HTMLTableElement>(null);
  const [direction, setDirection] = useState<"ltr" | "rtl">("ltr");
  // The table resolves the header's first strong character. Both viewports
  // must start at that edge even in a message written the other way.
  useLayoutEffect(() => {
    setDirection(tableRef.current?.matches(":dir(rtl)") ? "rtl" : "ltr");
  }, [children]);
  const track = useCallback(
    (node: HTMLElement) => trackTableScroll(node, setRange, direction === "rtl" ? -1 : 1),
    [direction],
  );
  const { props: scroll, vertical } = useScrollReach(visible ? track : undefined);
  const reachable = scroll.tabIndex === 0;
  const hasClippedRows = vertical && bodyRowCount > 0;
  const rowCountId = useId();
  const expandLabel = t(reachable ? "message.table.viewFull" : "message.table.expand");
  const [preview, setPreview] = useState<"closed" | "open" | "navigated">("closed");
  const previewOpen = preview === "open";
  const expandRef = useRef<HTMLButtonElement>(null);
  useRowLabels(tableRef, children, visible && reachable);
  const previewTableRef = useRef<HTMLTableElement>(null);
  const pendingPreview = useRef<{
    rowIndex: number | null;
    headerIndex: number | null;
  } | null>(null);
  const frameRef = useRef<HTMLDivElement>(null);
  const actionsRef = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    const root = frameRef.current;
    const actions = actionsRef.current;
    const table = tableRef.current;
    if (!visible || !root || !actions || !table) return;
    const measure = () => {
      const head = table.querySelector(":scope > thead");
      const cell = table.querySelector(":scope > tbody > tr > :is(td, th)");
      const toolbar = actions.getBoundingClientRect();
      const header = head?.getBoundingClientRect();
      root.style.setProperty("--frame-header-height", `${header?.height ?? 0}px`);
      const style = getComputedStyle(root);
      // Only overlay unused header space. The controls never affect column widths.
      const inset =
        !reachable && header && header.height >= toolbar.height
          ? headerActionInset(table, style.direction, toolbar.width)
          : undefined;
      root.toggleAttribute("data-table-actions", inset !== undefined);
      root.style.setProperty("--table-action-inset", `${inset ?? 0}px`);
      // Keep one body line visible below the sticky header in a short reading viewport.
      let height =
        (header?.height ?? 0) +
        (inset !== undefined ? 0 : toolbar.height + parseFloat(style.rowGap));
      if (cell) {
        const line = getComputedStyle(cell);
        height +=
          parseFloat(line.lineHeight) +
          parseFloat(line.paddingBlockStart) +
          parseFloat(line.paddingBlockEnd);
      }
      root.style.setProperty("--table-min-height", `${height}px`);
    };
    measure();
    // Moving the toolbar changes the observed frame height.
    let frame: number | undefined;
    const resize = new ResizeObserver(() => {
      if (frame !== undefined) return;
      frame = requestAnimationFrame(() => {
        frame = undefined;
        measure();
      });
    });
    resize.observe(root);
    resize.observe(actions);
    // The table resizes with its header and rows, so streamed cells are measured after
    // layout instead of on every render.
    resize.observe(table);
    const end = table.tHead?.rows.item(0)?.lastElementChild;
    if (end) resize.observe(end);
    return () => {
      resize.disconnect();
      if (frame !== undefined) cancelAnimationFrame(frame);
      delete root.dataset.tableActions;
      root.style.removeProperty("--table-min-height");
      root.style.removeProperty("--table-action-inset");
      root.style.removeProperty("--frame-header-height");
    };
  }, [visible, reachable]);
  const writeTable = useCallback(
    (plainText: string) =>
      copyRichText({
        plainText,
        htmlText: tableRef.current?.outerHTML,
      }),
    [],
  );

  function handlePreviewOpenChange(open: boolean) {
    const table = tableRef.current;
    pendingPreview.current = open
      ? {
          rowIndex: visibleBodyRows(table)?.previewRow ?? null,
          headerIndex: trailingVisibleHeaderIndex(table),
        }
      : null;
    setPreview(open ? "open" : "closed");
  }

  function preparePreview(viewport: HTMLDivElement | null) {
    const opening = pendingPreview.current;
    pendingPreview.current = null;
    if (!opening || !viewport) return;

    const table = previewTableRef.current;
    const firstRow = table?.tBodies.item(0)?.rows.item(0);
    const row = opening.rowIndex === null ? null : table?.rows.item(opening.rowIndex);
    // Row layout offsets are unaffected by the dialog's opening scale.
    const top = row && firstRow ? row.offsetTop - firstRow.offsetTop : 0;
    const left = previewColumnOffset(viewport, table, opening.headerIndex);
    viewport.scrollTo({ top, left, behavior: "instant" });
  }

  return (
    <div
      ref={frameRef}
      className="md-table-container"
      data-markdown-table
      data-reading-focus="passage"
      data-clipped={reachable ? "" : undefined}
      tabIndex={-1}
    >
      <div
        ref={actionsRef}
        className="md-table-actions"
        data-reveal="hover"
        data-markdown-copy="exclude"
      >
        {hasClippedRows && (
          <span className="md-table-row-count">
            <span id={rowCountId} className="sr-only">
              {t("message.table.rows", { count: bodyRowCount })}
            </span>
            <bdi aria-hidden="true" dir="ltr">
              {range && `${range} / `}
              {bodyRowCount}
            </bdi>
          </span>
        )}
        <LightboxDialog
          open={previewOpen}
          onOpenChange={handlePreviewOpenChange}
          onKeyDown={(event) => tabToVisibleBodyAction(event, previewTableRef.current)}
          prepareDocument={preparePreview}
          finalFocus={preview !== "navigated"}
          title={t("message.table.preview")}
          kind="document"
          closeLabel={t("message.table.closePreview")}
          contentLabel={t("message.table.content")}
          contentDirection={direction}
          renderEntry={(trigger) =>
            trigger && (
              <Tooltip disabled={reachable}>
                {trigger}
                <Tooltip.Content>{expandLabel}</Tooltip.Content>
              </Tooltip>
            )
          }
          trigger={
            <Button
              ref={expandRef}
              aria-expanded={previewOpen}
              aria-haspopup="dialog"
              aria-label={expandLabel}
              variant="ghost"
              size="sm"
              isIconOnly={!reachable}
            >
              <Icon glyph={iconGlyph("maximize")} />
              {reachable && expandLabel}
            </Button>
          }
        >
          <FileReferencePresentationContext
            value={{
              origin: expandRef,
              onOpen: () => {
                pendingPreview.current = null;
                setPreview("navigated");
              },
            }}
          >
            <TablePreview tableRef={previewTableRef}>{children}</TablePreview>
          </FileReferencePresentationContext>
        </LightboxDialog>
        <CopyButton
          material={markdownSource}
          label={t("message.table.copy")}
          copiedLabel={t("common.copied")}
          write={writeTable}
        />
      </div>
      <ScrollFrame
        {...scroll}
        dir={direction}
        pinnedHeader
        contentElement={<table ref={tableRef} dir="auto" data-slot="prose-table" />}
        className="md-table-scroller"
        role={reachable ? "region" : undefined}
        aria-label={reachable ? t("message.table.content") : undefined}
        aria-describedby={hasClippedRows ? rowCountId : undefined}
        data-focus-inset={reachable ? "" : undefined}
        onKeyDown={(event) => {
          tabToVisibleBodyAction(event, tableRef.current);
          scrollReaderWithForeignSelection(event, "both", "nearest");
          // WebKit can move the document caret and jump to a different table row.
          scrollReaderWithLocalArrow(event);
        }}
      >
        {children}
      </ScrollFrame>
    </div>
  );
}
