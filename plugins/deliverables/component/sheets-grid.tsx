import {
  useCallback,
  useId,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type KeyboardEvent,
} from "react";
import type { Translate } from "@flame/component-sdk";
import { isImeKey } from "@flame/ui";
import * as token from "@flame/ui/tokens.stylex";
import { cellAddressSchema, type CellValue } from "../contracts/content";
import {
  type SheetCellView,
  type SheetView,
  type ShownCell,
  type WorkbookLayout,
} from "../contracts/layouts";
import { entryText, splitCellId } from "./sheets-draft";

const ROW_HEIGHT = 28;
const VIEW_ROWS = 18;
const ROW_HEADER_WIDTH = 80;
const COLUMN_WIDTH = 144;
const OVERSCAN = 8;
const MAX_ROWS = 1_048_576;
const MAX_COLUMNS = 16_384;

type WindowSlot =
  | { kind: "item"; index: number }
  | { kind: "gap"; index: number; count: number };

// The active cell must remain mounted even when the reader scrolls away from it.
function windowSlots(
  total: number,
  visibleStart: number,
  visibleCount: number,
  active: number,
): WindowSlot[] {
  const first = Math.max(1, visibleStart - OVERSCAN);
  const last = Math.min(total, visibleStart + visibleCount + OVERSCAN);
  const indices = Array.from(
    { length: Math.max(0, last - first + 1) },
    (_, offset) => first + offset,
  );
  if (active < first || active > last) indices.push(active);
  indices.sort((a, b) => a - b);
  const slots: WindowSlot[] = [];
  let next = 1;
  for (const index of indices) {
    if (index > next)
      slots.push({ kind: "gap", index: next, count: index - next });
    slots.push({ kind: "item", index });
    next = index + 1;
  }
  if (next <= total)
    slots.push({ kind: "gap", index: next, count: total - next + 1 });
  return slots;
}

export interface Point {
  row: number;
  column: number;
}

// Typing starts in the cell or in the contents field; only the cell that owns
// the entry renders an input, so the two never compete for focus.
export interface Entry {
  ref: string;
  text: string;
  source: "cell" | "bar";
}

function columnName(column: number): string {
  let name = "";
  for (let rest = column; rest > 0; rest = Math.floor((rest - 1) / 26))
    name = String.fromCharCode(65 + ((rest - 1) % 26)) + name;
  return name;
}

export const refOf = ({ row, column }: Point) => `${columnName(column)}${row}`;

export function pointOf(ref: string): Point {
  const match = /^([A-Z]+)([0-9]+)$/u.exec(ref)!;
  let column = 0;
  for (const letter of match[1]!)
    column = column * 26 + letter.charCodeAt(0) - 64;
  return { row: Number(match[2]), column };
}

export function inGrid(point: Point) {
  return (
    point.row >= 1 &&
    point.row <= MAX_ROWS &&
    point.column >= 1 &&
    point.column <= MAX_COLUMNS
  );
}

// External view targets name a revision, but their object strings are untrusted.
export function resolveCell(layout: WorkbookLayout, id: string) {
  const { sheet: name, ref } = splitCellId(id);
  const sheet = layout.sheets.find((entry) => entry.id === name);
  if (!sheet || !cellAddressSchema.safeParse(ref).success) return;
  const point = pointOf(ref);
  if (inGrid(point)) return { sheet, ref, point };
}

function rangeOf(ref: string) {
  const [start, end = start] = ref.split(":");
  return { start: pointOf(start!), end: pointOf(end!) };
}

export function bounds(anchor: Point, focus: Point) {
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

export const within = (
  range: { start: Point; end: Point },
  point: Point,
): boolean =>
  point.row >= range.start.row &&
  point.row <= range.end.row &&
  point.column >= range.start.column &&
  point.column <= range.end.column;

export function lockOf(sheet: SheetView, point: Point) {
  return sheet.locked.find(
    (entry) =>
      within(rangeOf(entry.range), point) &&
      !(entry.anchor && entry.anchor === refOf(point)),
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
  if (edited)
    return edited.type === "formula"
      ? { text: edited.value, pending: true, numeric: false }
      : {
          text: entryText(edited).replace(/^'/u, ""),
          pending: false,
          numeric: edited.type === "number",
        };
  if (!saved) return { text: "", pending: false, numeric: false };
  if (saved.input?.type === "formula" && saved.shown.type === "blank")
    return { text: saved.input.value, pending: true, numeric: false };
  return {
    text: shownText(saved.shown),
    pending: false,
    numeric: saved.shown.type === "number",
  };
}

const STEPS: Record<string, [number, number]> = {
  ArrowUp: [-1, 0],
  ArrowDown: [1, 0],
  ArrowLeft: [0, -1],
  ArrowRight: [0, 1],
};

type GridIntent =
  | { type: "move"; row: number; column: number; extend: boolean }
  | { type: "edit"; text?: string }
  | { type: "clear" }
  | { type: "undo" };

// Arrows move (Shift extends); Tab leaves the grid unless a cell is being edited.
// Enter or F2 edits the cell and a printable key replaces it.
function gridIntent(event: KeyboardEvent<HTMLElement>): GridIntent | undefined {
  const command = event.metaKey || event.ctrlKey;
  if (command && event.key.toLowerCase() === "z") return { type: "undo" };
  if (command || event.altKey) return undefined;
  const step = STEPS[event.key];
  if (step)
    return {
      type: "move",
      row: step[0],
      column: step[1],
      extend: event.shiftKey,
    };
  if (event.key === "Enter" || event.key === "F2") return { type: "edit" };
  if (event.key === "Delete" || event.key === "Backspace")
    return { type: "clear" };
  if (event.key.length === 1) return { type: "edit", text: event.key };
  return undefined;
}

export function Grid({
  sheet,
  edits,
  anchor,
  focus,
  editing,
  editable,
  onSelect,
  onEdit,
  onCommit,
  onClear,
  onUndo,
  t,
}: {
  sheet: SheetView;
  edits: ReadonlyMap<string, CellValue>;
  anchor: Point;
  focus: Point;
  editing: Entry | undefined;
  editable: boolean;
  onSelect(focus: Point, extend: boolean): void;
  onEdit(editing: Entry | undefined): void;
  onCommit(move?: Point): void;
  onClear(): void;
  onUndo(): void;
  t: Translate;
}) {
  const [viewportWindow, setViewportWindow] = useState({
    row: 1,
    column: 1,
    columns: 1,
  });
  const saved = useMemo(
    () => new Map(sheet.cells.map((cell) => [cell.ref, cell])),
    [sheet.cells],
  );
  const rows = Math.min(MAX_ROWS, Math.max(sheet.rows + 20, 40, focus.row + 1));
  const columns = Math.min(
    MAX_COLUMNS,
    Math.max(sheet.columns + 3, 8, focus.column + 1),
  );
  const range = bounds(anchor, focus);
  const rowSlots = windowSlots(rows, viewportWindow.row, VIEW_ROWS, focus.row);
  const columnSlots = windowSlots(
    columns,
    viewportWindow.column,
    viewportWindow.columns,
    focus.column,
  );
  const grid = useRef<HTMLDivElement>(null);
  const gridId = useId();
  const cellId = (point: Point) => `${gridId}-${refOf(point)}`;
  const readWindow = useCallback(() => {
    const viewport = grid.current;
    if (!viewport) return;
    const next = {
      row: Math.max(1, Math.floor(viewport.scrollTop / ROW_HEIGHT) + 1),
      column: Math.max(1, Math.floor(viewport.scrollLeft / COLUMN_WIDTH) + 1),
      columns: Math.max(
        1,
        Math.ceil((viewport.clientWidth - ROW_HEADER_WIDTH) / COLUMN_WIDTH) + 1,
      ),
    };
    setViewportWindow((current) =>
      current.row === next.row &&
      current.column === next.column &&
      current.columns === next.columns
        ? current
        : next,
    );
  }, []);
  useLayoutEffect(() => {
    const viewport = grid.current;
    if (!viewport) return;
    readWindow();
    const observer = new ResizeObserver(readWindow);
    observer.observe(viewport);
    return () => observer.disconnect();
  }, [readWindow]);
  useLayoutEffect(() => {
    const viewport = grid.current;
    if (!viewport) return;
    const top = (focus.row - 1) * ROW_HEIGHT;
    if (top < viewport.scrollTop) viewport.scrollTop = top;
    else if (top + ROW_HEIGHT * 2 > viewport.scrollTop + viewport.clientHeight)
      viewport.scrollTop = top + ROW_HEIGHT * 2 - viewport.clientHeight;
    const left = (focus.column - 1) * COLUMN_WIDTH;
    if (left < viewport.scrollLeft) viewport.scrollLeft = left;
    else if (
      left + COLUMN_WIDTH + ROW_HEADER_WIDTH >
      viewport.scrollLeft + viewport.clientWidth
    )
      viewport.scrollLeft =
        left + COLUMN_WIDTH + ROW_HEADER_WIDTH - viewport.clientWidth;
    readWindow();
  }, [focus.row, focus.column, sheet.id, readWindow]);
  const writable = (point: Point) => editable && !lockOf(sheet, point);

  const boundedPoint = (point: Point): Point => ({
    row: Math.min(Math.max(point.row, 1), MAX_ROWS),
    column: Math.min(Math.max(point.column, 1), MAX_COLUMNS),
  });
  const move = (point: Point, extend = false) =>
    onSelect(boundedPoint(point), extend);
  const begin = (text: string) => {
    if (!writable(focus)) return;
    onEdit({ ref: refOf(focus), text, source: "cell" });
  };
  const keys = (event: KeyboardEvent<HTMLDivElement>) => {
    if (editing || event.defaultPrevented || isImeKey(event.nativeEvent))
      return;
    const intent = gridIntent(event);
    if (!intent) return;
    event.preventDefault();
    switch (intent.type) {
      case "undo":
        return onUndo();
      case "clear":
        return onClear();
      case "move":
        return move(
          { row: focus.row + intent.row, column: focus.column + intent.column },
          intent.extend,
        );
      case "edit":
        return begin(
          intent.text ??
            entryText(
              edits.get(refOf(focus)) ?? saved.get(refOf(focus))?.input,
            ),
        );
    }
  };
  const editorKeys = (event: KeyboardEvent<HTMLInputElement>) => {
    if (!editing || event.defaultPrevented || isImeKey(event.nativeEvent))
      return;
    if (event.key === "Escape") {
      event.preventDefault();
      onEdit(undefined);
      grid.current?.focus({ preventScroll: true });
    } else if (event.key === "Enter" || event.key === "Tab") {
      event.preventDefault();
      const next =
        event.key === "Enter"
          ? { row: focus.row + (event.shiftKey ? -1 : 1), column: focus.column }
          : {
              row: focus.row,
              column: focus.column + (event.shiftKey ? -1 : 1),
            };
      onCommit(boundedPoint(next));
      grid.current?.focus({ preventScroll: true });
    }
  };
  const cellStyle = {
    height: ROW_HEIGHT,
    boxSizing: "border-box" as const,
    borderRight: `1px solid ${token.surface.border}`,
    borderBottom: `1px solid ${token.surface.border}`,
    padding: "0 6px",
    whiteSpace: "nowrap" as const,
    overflow: "hidden",
    textOverflow: "ellipsis",
    width: COLUMN_WIDTH,
    minWidth: COLUMN_WIDTH,
    maxWidth: COLUMN_WIDTH,
  };
  const headerStyle = {
    ...cellStyle,
    position: "sticky" as const,
    background: token.surface.default,
    color: token.color.foregroundSoft,
    fontWeight: 500,
    textAlign: "center" as const,
  };
  const rowHeaderStyle = {
    ...headerStyle,
    width: ROW_HEADER_WIDTH,
    minWidth: ROW_HEADER_WIDTH,
    maxWidth: ROW_HEADER_WIDTH,
  };
  const gapStyle = (count: number) => ({
    width: count * COLUMN_WIDTH,
    padding: 0,
    border: 0,
  });
  return (
    <div
      ref={grid}
      role="grid"
      aria-label={t("sheets.grid", { name: sheet.name })}
      aria-rowcount={rows + 1}
      aria-colcount={columns + 1}
      aria-activedescendant={cellId(focus)}
      aria-multiselectable="true"
      tabIndex={0}
      dir="ltr"
      onKeyDown={keys}
      onScroll={readWindow}
      style={{
        // Makes the grid the offset parent of its sticky headers, so their
        // offsets are positions in its scrolled content.
        position: "relative",
        maxHeight: ROW_HEIGHT * (VIEW_ROWS + 1),
        overflow: "auto",
        border: `1px solid ${token.surface.border}`,
        borderRadius: token.radius.sm,
        background: token.surface.surfaceSecondary,
        fontVariantNumeric: "tabular-nums",
        userSelect: "none",
      }}
    >
      <table
        role="presentation"
        style={{
          borderCollapse: "separate",
          borderSpacing: 0,
          tableLayout: "fixed",
          width: ROW_HEADER_WIDTH + columns * COLUMN_WIDTH,
        }}
      >
        <thead>
          <tr role="row" aria-rowindex={1}>
            <th
              style={{ ...rowHeaderStyle, top: 0, left: 0, zIndex: 3 }}
              aria-hidden
            />
            {columnSlots.map((slot) =>
              slot.kind === "gap" ? (
                <th key={slot.index} aria-hidden style={gapStyle(slot.count)} />
              ) : (
                <th
                  key={slot.index}
                  role="columnheader"
                  aria-colindex={slot.index + 1}
                  style={{ ...headerStyle, top: 0, zIndex: 2 }}
                >
                  {columnName(slot.index)}
                </th>
              ),
            )}
          </tr>
        </thead>
        <tbody>
          {rowSlots.map((rowSlot) => {
            if (rowSlot.kind === "gap")
              return (
                <tr key={rowSlot.index} aria-hidden>
                  <td
                    colSpan={columnSlots.length + 1}
                    style={{
                      height: rowSlot.count * ROW_HEIGHT,
                      padding: 0,
                      border: 0,
                    }}
                  />
                </tr>
              );
            const row = rowSlot.index;
            return (
              <tr key={row} role="row" aria-rowindex={row + 1}>
                <th
                  role="rowheader"
                  aria-colindex={1}
                  style={{ ...rowHeaderStyle, left: 0, zIndex: 1 }}
                >
                  {row}
                </th>
                {columnSlots.map((columnSlot) => {
                  if (columnSlot.kind === "gap")
                    return (
                      <td
                        key={columnSlot.index}
                        aria-hidden
                        style={gapStyle(columnSlot.count)}
                      />
                    );
                  const column = columnSlot.index;
                  const point = { row, column };
                  const ref = refOf(point);
                  const edited = edits.get(ref);
                  const shown = display(saved.get(ref), edited);
                  const lock = lockOf(sheet, point);
                  const focused = row === focus.row && column === focus.column;
                  const selected = within(range, point);
                  return (
                    <td
                      key={column}
                      id={cellId(point)}
                      role="gridcell"
                      aria-colindex={column + 1}
                      aria-selected={selected}
                      aria-readonly={!editable || !!lock}
                      title={lock ? t(`sheets.locked.${lock}`) : undefined}
                      onPointerDown={(event) => {
                        if (editing?.ref === ref && editing.source === "cell")
                          return;
                        grid.current?.focus({ preventScroll: true });
                        move(point, event.shiftKey);
                      }}
                      onDoubleClick={() => {
                        if (writable(point))
                          onEdit({
                            ref,
                            text: entryText(edited ?? saved.get(ref)?.input),
                            source: "cell",
                          });
                      }}
                      style={{
                        ...cellStyle,
                        textAlign: shown.numeric ? "end" : "start",
                        color: shown.pending
                          ? token.color.foregroundSoft
                          : undefined,
                        background: edited
                          ? token.surface.accentSoft
                          : lock
                            ? token.surface.surfaceTertiary
                            : selected && !focused
                              ? token.surface.default
                              : undefined,
                        outline: focused
                          ? `2px solid ${token.color.accent}`
                          : undefined,
                        outlineOffset: -2,
                      }}
                    >
                      {editing?.ref === ref && editing.source === "cell" ? (
                        <input
                          autoFocus
                          aria-label={t("sheets.formula", { ref })}
                          value={editing.text}
                          onFocus={(event) =>
                            event.currentTarget.setSelectionRange(
                              editing.text.length,
                              editing.text.length,
                            )
                          }
                          onChange={(event) =>
                            onEdit({
                              ref,
                              text: event.target.value,
                              source: "cell",
                            })
                          }
                          onKeyDown={editorKeys}
                          onBlur={() => onCommit()}
                          style={{
                            width: "100%",
                            border: 0,
                            outline: "none",
                            background: "transparent",
                            font: "inherit",
                            color: "inherit",
                            padding: 0,
                          }}
                        />
                      ) : editing?.ref === ref ? (
                        editing.text
                      ) : (
                        shown.text
                      )}
                    </td>
                  );
                })}
              </tr>
            );
          })}
        </tbody>
      </table>
    </div>
  );
}
