import { useRef, useState } from "react";

export interface CellPoint {
  row: number;
  column: number;
}

export interface CellRange {
  start: CellPoint;
  end: CellPoint;
}

export function columnName(column: number): string {
  let name = "";
  for (let rest = column; rest > 0; rest = Math.floor((rest - 1) / 26)) {
    name = String.fromCharCode(65 + ((rest - 1) % 26)) + name;
  }
  return name;
}

export function cellAddress({ row, column }: CellPoint): string {
  if (
    !Number.isSafeInteger(row) ||
    row < 1 ||
    !Number.isSafeInteger(column) ||
    column < 1
  ) {
    throw new RangeError("Cell coordinates must be positive integers");
  }
  return `${columnName(column)}${row}`;
}

export function cellBounds(anchor: CellPoint, focus: CellPoint): CellRange {
  return {
    start: {
      row: Math.min(anchor.row, focus.row),
      column: Math.min(anchor.column, focus.column),
    },
    end: {
      row: Math.max(anchor.row, focus.row),
      column: Math.max(anchor.column, focus.column),
    },
  };
}

export const cellInRange = (range: CellRange, point: CellPoint): boolean =>
  point.row >= range.start.row &&
  point.row <= range.end.row &&
  point.column >= range.start.column &&
  point.column <= range.end.column;

interface Entry {
  address: string;
  text: string;
  source: "cell" | "bar";
}

const first = { row: 1, column: 1 };

export function useCellGrid(onSelectionChange?: () => void) {
  const ref = useRef<HTMLDivElement>(null);
  const [{ anchor, focus }, setSelection] = useState({
    anchor: first,
    focus: first,
  });
  const [entry, setEntry] = useState<Entry>();
  const pending = useRef<Entry | undefined>(undefined);

  function edit(value: Entry | undefined) {
    pending.current = value;
    setEntry(value);
  }

  return {
    ref,
    anchor,
    focus,
    range: cellBounds(anchor, focus),
    entry,
    edit,
    takeEntry() {
      const value = pending.current;
      if (value) edit(undefined);
      return value;
    },
    select(next: CellPoint, origin = next) {
      edit(undefined);
      setSelection({ anchor: origin, focus: next });
      onSelectionChange?.();
    },
  };
}
