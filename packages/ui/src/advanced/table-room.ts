import { isProseTitle } from "../basic/prose";
import { isNumericCell } from "../basic/prose-table";
import { onResize, type Measure, type Write } from "../resize";
import {
  hasScrollRange,
  isSameShare,
  scrollShare,
  SHOWS_ALL,
  type ScrollShare,
} from "../scroll-reach";
import { trackReadingWidth } from "./reading-width";
import {
  columnFit,
  FREE,
  isSameFit,
  setValueWidth,
  type ColumnFit,
} from "./table-columns";
import { trackRows, type RowRange } from "./table-viewport";

function headerActionInset(
  table: HTMLTableElement,
  direction: string,
  width: number,
): number | undefined {
  const head = table.tHead;
  if (
    head?.rows.length !== 1 ||
    getComputedStyle(table).direction !== direction
  ) {
    return;
  }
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

export interface TableLayout {
  share: ScrollShare;
  fit: ColumnFit;
  /** Which of its rows are in view, unless all of them are. */
  rows: RowRange | null;
}

export const FITS: TableLayout = { share: SHOWS_ALL, fit: FREE, rows: null };

/** Whether values name its columns, such as hours or years, all but the first. */
function isSeries(table: HTMLTableElement) {
  const cells = [...(table.tHead?.rows[0]?.cells ?? [])];
  return cells.length > 2 && cells.slice(1).every(isNumericCell);
}

/** The title right above a table shares its line with the actions of the table. */
function titleAbove(frame: HTMLElement) {
  const before = frame.previousElementSibling;
  return before && isProseTitle(before) ? before : null;
}

/** In a narrower column, a table keeps the width of its words and scrolls. */
const NARROW_PX = 384;
/** How wide a column of words is at least. */
const REGULAR_EM = 7;

/**
 * Finds the room for a table among text. One that fits its column is left alone. Any other
 * takes the room that the list offers beside the column, and what is still too wide scrolls,
 * by columns that fill the frame. Each step reads what the one before it has changed.
 */
export function trackTable(
  {
    frame,
    actions,
    viewport,
    table,
  }: {
    frame: HTMLElement;
    actions: HTMLElement;
    viewport: HTMLElement;
    table: HTMLTableElement;
  },
  tell: (change: Partial<TableLayout>) => void,
) {
  const rows = trackRows(viewport, table, (next) => tell({ rows: next }));
  // Its least width, once that is more than the column has.
  let needs: number | undefined;
  // How much wider than its parent it is while it keeps to the column.
  let extra = 0;
  // The room that its columns share, and the least width of one of them.
  let filled: { room: number; regular: number } | undefined;
  let fit: ReturnType<typeof columnFit> | undefined;
  let told = FITS;
  let place: { top: number; end: number } | undefined;
  let title: Element | null = null;
  let from = { left: 0, top: 0 };
  let text = "";
  let stopFollowing: (() => void) | undefined;

  const widen = (isWide: boolean) => {
    if (isWide === frame.hasAttribute("data-wide")) return;
    frame.toggleAttribute("data-wide", isWide);
    stopFollowing?.();
    stopFollowing = isWide ? trackReadingWidth(frame) : undefined;
  };
  const fill = (next: typeof filled) => {
    filled = next;
    fit = undefined;
    setValueWidth(viewport, undefined);
    if (!next) {
      viewport.style.removeProperty("--table-room");
      viewport.style.removeProperty("--table-columns");
      return;
    }
    const { room, regular } = next;
    viewport.style.setProperty("--table-room", `${room}px`);
    viewport.style.setProperty(
      "--table-columns",
      `${Math.max(1, Math.round(room / regular))}`,
    );
  };

  // The actions take only empty space in the last heading. Moving them must not change the
  // width of any column.
  const headingPlace = (): typeof place => {
    const header = table.tHead?.getBoundingClientRect();
    const toolbar = actions.getBoundingClientRect();
    if (!header || header.height < toolbar.height) return;
    const { direction } = getComputedStyle(frame);
    const end = headerActionInset(table, direction, toolbar.width);
    if (end === undefined) return;
    return { top: (header.height - toolbar.height) / 2, end };
  };

  const giveTitle = (next: Element | null) => {
    if (next === title) return;
    title?.removeAttribute("data-table-title");
    next?.setAttribute("data-table-title", "");
    title = next;
  };

  const settle: Measure = () => {
    const { across, down } = told.share;
    const isWhole = across === 1 && down === 1;
    const above = isWhole ? titleAbove(frame) : null;
    const next = isWhole && !above ? headingPlace() : undefined;
    const settleRows = rows.measure(from);
    const isSame =
      next?.top === place?.top && next?.end === place?.end && above === title;
    if (isSame) return settleRows;
    return () => {
      place = next;
      giveTitle(above);
      frame.toggleAttribute("data-table-actions", next !== undefined);
      actions.style.marginBlockStart = next ? `${next.top}px` : "";
      actions.style.marginInlineEnd = next ? `${next.end}px` : "";
      return settleRows?.();
    };
  };
  const look: Measure = () => {
    const { across, down } = scrollShare(viewport);
    const { pinned, whole } = fit!;
    const next = {
      share: {
        across,
        // The strip below its last row must not be what has it scroll.
        down: hasScrollRange(viewport.scrollHeight, viewport.offsetHeight)
          ? down
          : 1,
      },
      fit: { pinned, whole },
    };
    if (isSameShare(told.share, next.share) && isSameFit(told.fit, next.fit)) {
      return settle();
    }
    return () => {
      told = { ...told, ...next };
      tell(next);
      return settle;
    };
  };
  const fitColumns: Measure = () => {
    if (fit) return look();
    fit = columnFit(table, viewport);
    const { value } = fit;
    if (value === undefined) return look();
    return () => {
      setValueWidth(viewport, value);
      return look;
    };
  };
  const fillFrame: Measure = () => {
    const room = viewport.clientWidth;
    const isFilled = needs !== undefined && hasScrollRange(needs, room);
    const regular = isFilled
      ? REGULAR_EM * parseFloat(getComputedStyle(table).fontSize)
      : 0;
    if (
      isFilled
        ? room === filled?.room && regular === filled.regular && fit
        : !filled
    ) {
      return fitColumns();
    }
    return () => {
      fill(isFilled ? { room, regular } : undefined);
      return fitColumns;
    };
  };
  const findRoom = (column: number): Write | void => {
    const { clientWidth, scrollWidth } = viewport;
    if (!filled && hasScrollRange(scrollWidth, clientWidth)) {
      needs = scrollWidth;
    }
    const isWide = needs !== undefined && hasScrollRange(needs, column);
    if (isWide === frame.hasAttribute("data-wide")) return fillFrame();
    return () => {
      widen(isWide);
      if (isWide) return fillFrame;
      // It may have grown since its least width was read.
      needs = undefined;
      fill(undefined);
      return () => findRoom(column);
    };
  };
  const measure: Measure = () => {
    const width = viewport.clientWidth;
    if (width <= 0) return;
    from = { left: viewport.scrollLeft, top: viewport.scrollTop };
    const parent = frame.parentElement!.clientWidth;
    const isWide = frame.hasAttribute("data-wide");
    if (!isWide) extra = width - parent;
    const column = parent + extra;
    const isNarrow = column < NARROW_PX;
    const isKnown =
      isNarrow === frame.hasAttribute("data-narrow") &&
      (needs !== undefined || !(isWide || filled));
    if (isKnown && !isWide) return findRoom(column);
    return () => {
      // Its least width shows only while nothing has been done about it.
      if (!isKnown) {
        needs = undefined;
        frame.toggleAttribute("data-narrow", isNarrow);
        widen(false);
        fill(undefined);
      }
      // Meanwhile the list has told a wide frame its new width.
      return () => findRoom(column);
    };
  };

  const observe = () => {
    table.toggleAttribute("data-series", isSeries(table));
    return onResize([frame, table, actions], measure);
  };
  let stop = observe();
  return {
    /** Looks again after its cells have changed. */
    refresh() {
      const last = text;
      text = table.textContent;
      // One that has only grown needs no less than before.
      if (!text.startsWith(last)) needs = undefined;
      fit = undefined;
      stop();
      stop = observe();
    },
    stop() {
      stop();
      giveTitle(null);
      stopFollowing?.();
      rows.stop();
    },
  };
}
