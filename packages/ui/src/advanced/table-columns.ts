import { isNumericCell } from "../basic/prose-table";
import { closestScrollRegion } from "../basic/scroll-region";
import { onResize } from "../resize";
import { hasScrollRange } from "../scroll-reach";

// The preview has wider outer gutters. Compare the space for the numbers
// independently of the padding that the last column contributes.
function numericColumnWidth(cells: HTMLTableCellElement[]) {
  if (!cells.every((cell) => isNumericCell(cell) && cell.colSpan === 1)) {
    return 0;
  }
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

export interface ColumnFit {
  /** The first column names the rows and leaves room for the others beside it. */
  pinned: boolean;
  /** A whole number of the others takes up that room. */
  whole: boolean;
}

export const FREE: ColumnFit = { pinned: false, whole: false };

export const isSameFit = (one: ColumnFit, other: ColumnFit) =>
  one.pinned === other.pinned && one.whole === other.whole;

/**
 * How the columns of a table can fill its scroller, read while they have the widths they ask
 * for. `value` is the width that numbers get instead.
 */
export function columnFit(
  table: HTMLTableElement,
  port: HTMLElement,
): ColumnFit & { value?: number } {
  const width = port.clientWidth;
  if (!hasScrollRange(table.offsetWidth, width)) return FREE;
  const columns = [...(table.tHead?.rows[0]?.cells ?? [])];
  const [first, ...values] = columns;
  const label = first?.offsetWidth ?? 0;
  if (
    !first ||
    values.length < 2 ||
    label <= 0 ||
    label > Math.round(width / 3) ||
    // Don't leave links or a whole column behind the row labels.
    table.querySelector("a, button, input, [tabindex]")
  ) {
    return FREE;
  }
  const available = width - label;
  const unit = numericColumnWidth(values);
  if (unit > 0) {
    if (unit > available) return FREE;
    // Preserve fractional space. Rounding both widths independently
    // can make WebKit snap the first column a pixel past the edge.
    const exact =
      parseFloat(getComputedStyle(port).width) -
      parseFloat(getComputedStyle(first).width);
    const value = exact / Math.floor(available / unit);
    return { pinned: true, whole: true, value };
  }
  if (columns.some((cell) => cell.offsetWidth > available)) return FREE;
  // A mixed-width table must be free to reveal any part of a cell.
  const step = width / Math.round(width / label);
  const whole = columns.every((cell) => Math.abs(cell.offsetWidth - step) < 1);
  return { pinned: true, whole };
}

export function setValueWidth(port: HTMLElement, value: number | undefined) {
  if (value === undefined) {
    port.style.removeProperty("--table-value-width");
  } else {
    port.style.setProperty("--table-value-width", `${value}px`);
  }
}

/** Keeps the columns of a table that is shown in full in line with its dialog. */
export function trackColumnFit(
  table: HTMLTableElement,
  tell: (fit: ColumnFit) => void,
): () => void {
  const port = closestScrollRegion(table)!;
  let width = 0;
  const read = () => {
    const { value, ...fit } = columnFit(table, port);
    return () => {
      setValueWidth(port, value);
      tell(fit);
    };
  };
  const stop = onResize([port], () => {
    if (port.clientWidth === width) return;
    width = port.clientWidth;
    return () => {
      setValueWidth(port, undefined);
      return read;
    };
  });
  return () => {
    stop();
    setValueWidth(port, undefined);
  };
}
