import type { Translate } from "@flame/component-sdk";
import {
  CellGrid,
  cellBounds,
  cellAddress,
  cellInRange,
  type CellGridProps,
  type CellPoint,
  type CellRange,
} from "@flame/ui";
import {
  cellAddressSchema,
  cellRangeSchema,
  type CellValue,
} from "../contracts/content";
import type { SheetCellView, SheetView, ShownCell } from "../contracts/layouts";
import { entryText, splitCellId } from "./sheets-draft";

const MAX_ROWS = 1_048_576;
const MAX_COLUMNS = 16_384;

export function pointOf(ref: string): CellPoint {
  const match = /^([A-Z]+)([0-9]+)$/u.exec(ref)!;
  let column = 0;
  for (const letter of match[1]!) {
    column = column * 26 + letter.charCodeAt(0) - 64;
  }
  return { row: Number(match[2]), column };
}

export function inGrid(point: CellPoint) {
  return (
    point.row >= 1 &&
    point.row <= MAX_ROWS &&
    point.column >= 1 &&
    point.column <= MAX_COLUMNS
  );
}

/**
 * External view targets name a revision, but their object strings are untrusted.
 */
export function resolveCell<Sheet extends { id: string }>(
  { sheets }: { sheets: readonly Sheet[] },
  id: string,
) {
  const { sheet: name, ref } = splitCellId(id);
  const sheet = sheets.find((entry) => entry.id === name);
  if (!sheet || !cellAddressSchema.safeParse(ref).success) return;
  const point = pointOf(ref);
  if (inGrid(point)) return { sheet, ref, point };
}

function rangeOf(ref: string) {
  const [start, end = start] = ref.split(":");
  return { start: pointOf(start!), end: pointOf(end!) };
}

export function readRange(text: string) {
  const ref = text
    .trim()
    .replace(
      /(^|:)\$?([a-zA-Z]+)\$?(?=\d)/gu,
      (_, separator: string, column: string) =>
        separator + column.toUpperCase(),
    );
  if (
    !cellAddressSchema.safeParse(ref).success &&
    !cellRangeSchema.safeParse(ref).success
  ) {
    return;
  }
  const { start, end } = rangeOf(ref);
  if (inGrid(start) && inGrid(end)) return cellBounds(start, end);
}

export function rangeText({ start, end }: CellRange) {
  const first = cellAddress(start);
  const last = cellAddress(end);
  return first === last ? first : `${first}:${last}`;
}

export function lockOf(sheet: SheetView, point: CellPoint) {
  return sheet.locked.find(
    (entry) =>
      cellInRange(rangeOf(entry.range), point) &&
      !(entry.anchor && entry.anchor === cellAddress(point)),
  )?.reason;
}

export function shownText(shown: ShownCell): string {
  switch (shown.type) {
    case "blank":
      return "";
    case "boolean":
      return shown.value ? "TRUE" : "FALSE";
    default:
      return String(shown.value);
  }
}

// A formula shows its last calculated result; edited or uncalculated formulas
// show their text until recalculation produces one.
function display(
  saved: SheetCellView | undefined,
  edited: CellValue | undefined,
): { text: string; pending: boolean; numeric: boolean } {
  if (edited) {
    return edited.type === "formula"
      ? { text: edited.value, pending: true, numeric: false }
      : {
          text: entryText(edited).replace(/^'/u, ""),
          pending: false,
          numeric: edited.type === "number",
        };
  }
  if (!saved) return { text: "", pending: false, numeric: false };
  if (saved.input?.type === "formula" && saved.shown.type === "blank") {
    return { text: saved.input.value, pending: true, numeric: false };
  }
  return {
    text: shownText(saved.shown),
    pending: false,
    numeric: saved.shown.type === "number",
  };
}

/** How far the sheet reaches, with what has been typed beyond it. */
function usedArea(sheet: SheetView, edits: ReadonlyMap<string, CellValue>) {
  let row = sheet.rows;
  let column = sheet.columns;
  for (const ref of edits.keys()) {
    const point = pointOf(ref);
    row = Math.max(row, point.row);
    column = Math.max(column, point.column);
  }
  return { row, column };
}

export function SheetGrid({
  sheet,
  edits,
  t,
  ...props
}: Pick<
  CellGridProps,
  "grid" | "address" | "readOnly" | "onCommit" | "onClear" | "onUndo"
> & {
  sheet: SheetView;
  edits: ReadonlyMap<string, CellValue>;
  t: Translate;
}) {
  const saved = new Map(sheet.cells.map((cell) => [cell.ref, cell]));
  const used = usedArea(sheet, edits);
  const end = props.grid.range.end;
  return (
    <CellGrid
      {...props}
      label={t("sheets.grid", { name: sheet.name })}
      description={t("sheets.keyboard")}
      entryLabel={(ref) => t("sheets.formula", { ref })}
      rows={Math.min(MAX_ROWS, Math.max(used.row + 20, 40, end.row + 1))}
      columns={Math.min(
        MAX_COLUMNS,
        Math.max(used.column + 3, 8, end.column + 1),
      )}
      getCell={(point, address) => {
        const original = saved.get(address);
        const edited = edits.get(address);
        const lock = lockOf(sheet, point);
        return {
          ...display(original, edited),
          input: entryText(edited ?? original?.input),
          changed: !!edited,
          lock: lock ? t(`sheets.locked.${lock}`) : undefined,
        };
      }}
    />
  );
}
