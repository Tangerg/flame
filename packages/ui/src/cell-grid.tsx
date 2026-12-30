import { Input as BaseInput } from "@base-ui/react/input";
import * as stylex from "@stylexjs/stylex";
import {
  useCallback,
  useId,
  useLayoutEffect,
  useRef,
  useState,
  type CSSProperties,
  type KeyboardEvent,
  type ReactNode,
} from "react";
import {
  cellAddress,
  columnName,
  cellInRange,
  type CellPoint,
  type CellRange,
  type useCellGrid,
} from "./cell-selection";
import { caretToEnd } from "./focus";
import { isImeKey, isUndoKey } from "./keyboard";
import { Metadata } from "./panel";
import { Input } from "./text-field";
import {
  color,
  fontSize,
  layout,
  leading,
  radius,
  space,
  surface,
  weight,
} from "./tokens.stylex";

const ROW_HEIGHT = 28;
const VIEW_ROWS = 18;
const COLUMN_WIDTH = 144;
const OVERSCAN = 8;

const rowHeaderWidth = (rows: number) =>
  24 + 8 * Math.max(3, String(rows).length);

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
    if (index > next) {
      slots.push({ kind: "gap", index: next, count: index - next });
    }
    slots.push({ kind: "item", index });
    next = index + 1;
  }
  if (next <= total) {
    slots.push({ kind: "gap", index: next, count: total - next + 1 });
  }
  return slots;
}

const styles = stylex.create({
  root: {
    display: "flex",
    flexDirection: "column",
    minWidth: 0,
    gap: layout.controlGap,
    "--cell-place": {
      default: surface.controlEdge,
      ":focus-within": color.accent,
    },
  },
  bar: {
    display: "flex",
    alignItems: "center",
    gap: layout.controlGap,
    "--ghost-hang": 1,
  },
  viewport: {
    position: "relative",
    display: "grid",
    maxHeight: `min(${ROW_HEIGHT * (VIEW_ROWS + 1)}px, 55dvh)`,
    scrollMarginBlockStart: `calc(2 * (var(--control-height-md) + ${layout.controlGap}))`,
    overflow: "auto",
    borderWidth: 1,
    borderStyle: "solid",
    borderColor: surface.border,
    borderRadius: radius.sm,
    // The current cell marks the place.
    outline: "none",
    fontVariantNumeric: "tabular-nums",
    userSelect: "none",
    minWidth: 0,
  },
  table: {
    borderCollapse: "separate",
    borderSpacing: 0,
    tableLayout: "fixed",
  },
  cell: {
    boxSizing: "border-box",
    height: ROW_HEIGHT,
    lineHeight: leading.snug,
    borderInlineEndWidth: 1,
    borderBlockEndWidth: 1,
    borderStyle: "solid",
    borderColor: surface.border,
    paddingBlock: 0,
    paddingInline: space.s1_5,
    whiteSpace: "nowrap",
    overflow: "hidden",
    textOverflow: "ellipsis",
    width: COLUMN_WIDTH,
    minWidth: COLUMN_WIDTH,
    maxWidth: COLUMN_WIDTH,
    textAlign: "start",
  },
  gap: { padding: 0, borderWidth: 0 },
  header: {
    position: "sticky",
    backgroundColor: surface.surfaceSecondary,
    color: color.muted,
    fontSize: fontSize.uiXs,
    fontWeight: weight.medium,
    textAlign: "center",
  },
  top: { top: 0, zIndex: 2 },
  side: {
    left: 0,
    zIndex: 1,
    paddingInline: space.s1,
    width: "var(--row-header-width)",
    minWidth: "var(--row-header-width)",
    maxWidth: "var(--row-header-width)",
  },
  corner: { zIndex: 3 },
  within: { color: color.foreground },
  numeric: { textAlign: "end" },
  pending: { color: color.foregroundSoft },
  selected: { backgroundColor: surface.accentSoft },
  locked: { backgroundColor: surface.surfaceTertiary },
  changed: { color: color.accentSoftForeground, fontWeight: weight.medium },
  focused: { outline: "2px solid var(--cell-place)", outlineOffset: -2 },
  editor: {
    width: "100%",
    minWidth: 0,
    borderWidth: 0,
    outline: "none",
    backgroundColor: "transparent",
    font: "inherit",
    color: "inherit",
    padding: 0,
  },
});

export interface GridCell {
  text: string;
  input?: string;
  numeric?: boolean;
  pending?: boolean;
  changed?: boolean;
  lock?: string;
}

export interface CellGridProps {
  grid: ReturnType<typeof useCellGrid>;
  /** Where the selection stands, before what its cell holds: a `CellJump`. */
  address?: ReactNode;
  label: string;
  description?: string;
  entryLabel(address: string): string;
  rows: number;
  columns: number;
  getCell(point: CellPoint, address: string): GridCell;
  readOnly?: boolean;
  onCommit?(address: string, text: string): void;
  onClear?(range: CellRange): void;
  onUndo?(): void;
}

function keepVisible(
  start: number,
  size: number,
  header: number,
  offset: number,
  viewport: number,
) {
  const edge = start + size + header - viewport;
  if (start < offset) return start;
  if (edge > offset) return Math.min(start, edge);
  return offset;
}

function useWindow(grid: CellGridProps["grid"], rows: number, columns: number) {
  const { focus, ref } = grid;
  const headerWidth = rowHeaderWidth(rows);
  const [viewportWindow, setViewportWindow] = useState({
    row: 1,
    column: 1,
    columns: 1,
  });
  const readWindow = useCallback(() => {
    const viewport = ref.current;
    if (!viewport) return;
    const next = {
      row: Math.max(1, Math.floor(viewport.scrollTop / ROW_HEIGHT) + 1),
      column: Math.max(1, Math.floor(viewport.scrollLeft / COLUMN_WIDTH) + 1),
      columns: Math.max(
        1,
        Math.ceil((viewport.clientWidth - headerWidth) / COLUMN_WIDTH) + 1,
      ),
    };
    setViewportWindow((current) =>
      current.row === next.row &&
      current.column === next.column &&
      current.columns === next.columns
        ? current
        : next,
    );
  }, [headerWidth, ref]);
  useLayoutEffect(() => {
    const viewport = ref.current;
    if (!viewport) return;
    readWindow();
    const observer = new ResizeObserver(readWindow);
    observer.observe(viewport);
    return () => observer.disconnect();
  }, [readWindow, ref]);
  useLayoutEffect(() => {
    const viewport = ref.current;
    if (!viewport) return;

    viewport.scrollTop = keepVisible(
      (focus.row - 1) * ROW_HEIGHT,
      ROW_HEIGHT,
      ROW_HEIGHT,
      viewport.scrollTop,
      viewport.clientHeight,
    );
    viewport.scrollLeft = keepVisible(
      (focus.column - 1) * COLUMN_WIDTH,
      COLUMN_WIDTH,
      headerWidth,
      viewport.scrollLeft,
      viewport.clientWidth,
    );
    readWindow();
  }, [focus, headerWidth, ref, readWindow]);
  return {
    headerWidth,
    readWindow,
    rowSlots: windowSlots(rows, viewportWindow.row, VIEW_ROWS, focus.row),
    columnSlots: windowSlots(
      columns,
      viewportWindow.column,
      viewportWindow.columns,
      focus.column,
    ),
  };
}

const STEPS: Record<string, [number, number]> = {
  ArrowUp: [-1, 0],
  ArrowDown: [1, 0],
  ArrowLeft: [0, -1],
  ArrowRight: [0, 1],
};

export function CellGrid({
  grid,
  address: place,
  label,
  description,
  entryLabel,
  rows,
  columns,
  getCell,
  readOnly,
  onCommit,
  onClear,
  onUndo,
}: CellGridProps) {
  const { focus, anchor, range, entry, edit, select, ref } = grid;
  const { headerWidth, rowSlots, columnSlots, readWindow } = useWindow(
    grid,
    rows,
    columns,
  );
  const id = useId();
  const field = useRef<HTMLInputElement>(null);
  const active = cellAddress(focus);
  const current = getCell(focus, active);
  const canEdit = !!onCommit && !readOnly;
  const labelForValue = entryLabel(active);
  const draft = entry?.address === active ? entry : undefined;
  const bounded = ({ row, column }: CellPoint) => ({
    row: Math.max(1, Math.min(row, rows)),
    column: Math.max(1, Math.min(column, columns)),
  });
  function begin(text = current.input ?? current.text) {
    if (canEdit && !current.lock) {
      edit({ address: active, text, source: "cell" });
    }
  }
  function commit(next?: CellPoint) {
    const value = grid.takeEntry();
    if (!value) return;
    onCommit?.(value.address, value.text);
    if (next) select(bounded(next));
  }

  function keys(event: KeyboardEvent<HTMLDivElement>) {
    if (entry || event.defaultPrevented || isImeKey(event.nativeEvent)) return;
    const { key, shiftKey } = event;
    if (event.metaKey || event.ctrlKey) {
      if (canEdit && onUndo && isUndoKey(event.nativeEvent)) {
        event.preventDefault();
        onUndo();
      }
      return;
    }
    if (event.altKey) return;
    const step = STEPS[key];
    let next: CellPoint;
    if (step) {
      next = bounded({
        row: focus.row + step[0],
        column: focus.column + step[1],
      });
    } else if (key === "Home" || key === "End") {
      next = { row: focus.row, column: key === "Home" ? 1 : columns };
    } else if (key === "PageUp" || key === "PageDown") {
      const page = Math.max(
        1,
        Math.floor(event.currentTarget.clientHeight / ROW_HEIGHT) - 1,
      );
      next = bounded({
        row: focus.row + (key === "PageUp" ? -page : page),
        column: focus.column,
      });
    } else {
      if (key === "Tab" && shiftKey) {
        event.preventDefault();
        field.current?.focus();
      } else if (key === "Delete" || key === "Backspace") {
        event.preventDefault();
        if (canEdit) onClear?.(range);
      } else if (key === "Enter" || key === "F2" || key.length === 1) {
        event.preventDefault();
        begin(key.length === 1 ? key : undefined);
      }
      return;
    }
    event.preventDefault();
    select(next, shiftKey ? anchor : next);
  }

  function editorKeys(event: KeyboardEvent<HTMLInputElement>) {
    if (event.defaultPrevented || isImeKey(event.nativeEvent)) return;
    const fromCell = draft?.source === "cell";
    if (event.key === "Escape") {
      if (!draft) return;
      event.preventDefault();
      event.stopPropagation();
      edit(undefined);
    } else if (event.key === "Enter" || (fromCell && event.key === "Tab")) {
      event.preventDefault();
      const shift = event.shiftKey ? -1 : 1;
      commit(
        !fromCell
          ? undefined
          : event.key === "Enter"
            ? { row: focus.row + shift, column: focus.column }
            : { row: focus.row, column: focus.column + shift },
      );
    } else {
      return;
    }
    if (fromCell) ref.current?.focus({ preventScroll: true });
  }

  return (
    <div data-slot="cell-grid" {...stylex.props(styles.root)}>
      <div {...stylex.props(styles.bar)}>
        {place}
        <Input
          ref={field}
          fullWidth
          aria-label={labelForValue}
          aria-describedby={current.lock ? `${id}-lock` : undefined}
          value={draft?.text ?? current.input ?? current.text}
          onChange={(event) =>
            edit({
              address: active,
              text: event.currentTarget.value,
              source: "bar",
            })
          }
          onBlur={() => commit()}
          onKeyDown={editorKeys}
          readOnly={(!canEdit && draft?.source !== "bar") || !!current.lock}
        />
      </div>
      <div
        ref={ref}
        role="grid"
        aria-label={label}
        aria-description={description}
        aria-rowcount={rows + 1}
        aria-colcount={columns + 1}
        aria-activedescendant={`${id}-${active}`}
        aria-multiselectable="true"
        aria-readonly={!canEdit}
        tabIndex={0}
        dir="ltr"
        onKeyDown={keys}
        onScroll={readWindow}
        style={
          {
            gridTemplateRows: `${(rows + 1) * ROW_HEIGHT}px`,
            "--row-header-width": `${headerWidth}px`,
          } as CSSProperties
        }
        {...stylex.props(styles.viewport)}
      >
        <table
          role="presentation"
          style={{ width: headerWidth + columns * COLUMN_WIDTH }}
          {...stylex.props(styles.table)}
        >
          <thead>
            <tr role="row" aria-rowindex={1}>
              <th
                aria-hidden
                {...stylex.props(
                  styles.cell,
                  styles.header,
                  styles.side,
                  styles.top,
                  styles.corner,
                )}
              />
              {columnSlots.map((slot) =>
                slot.kind === "gap" ? (
                  <th
                    key={slot.index}
                    aria-hidden
                    style={{ width: slot.count * COLUMN_WIDTH }}
                    {...stylex.props(styles.gap)}
                  />
                ) : (
                  <th
                    key={slot.index}
                    role="columnheader"
                    aria-colindex={slot.index + 1}
                    {...stylex.props(
                      styles.cell,
                      styles.header,
                      styles.top,
                      slot.index >= range.start.column &&
                        slot.index <= range.end.column &&
                        styles.within,
                    )}
                  >
                    {columnName(slot.index)}
                  </th>
                ),
              )}
            </tr>
          </thead>
          <tbody>
            {rowSlots.map((rowSlot) => {
              if (rowSlot.kind === "gap") {
                return (
                  <tr key={rowSlot.index} aria-hidden>
                    <td
                      colSpan={columnSlots.length + 1}
                      style={{ height: rowSlot.count * ROW_HEIGHT }}
                      {...stylex.props(styles.gap)}
                    />
                  </tr>
                );
              }
              const row = rowSlot.index;
              return (
                <tr key={row} role="row" aria-rowindex={row + 1}>
                  <th
                    role="rowheader"
                    aria-colindex={1}
                    {...stylex.props(
                      styles.cell,
                      styles.header,
                      styles.side,
                      row >= range.start.row &&
                        row <= range.end.row &&
                        styles.within,
                    )}
                  >
                    {row}
                  </th>
                  {columnSlots.map((slot) => {
                    if (slot.kind === "gap") {
                      return (
                        <td
                          key={slot.index}
                          aria-hidden
                          style={{ width: slot.count * COLUMN_WIDTH }}
                          {...stylex.props(styles.gap)}
                        />
                      );
                    }
                    const column = slot.index;
                    const point = { row, column };
                    const address = cellAddress(point);
                    const focused = address === active;
                    const cell = focused ? current : getCell(point, address);
                    const selected = cellInRange(range, point);
                    const here = focused ? draft : undefined;
                    return (
                      <td
                        key={column}
                        id={`${id}-${address}`}
                        role="gridcell"
                        aria-colindex={column + 1}
                        aria-selected={selected}
                        aria-readonly={!canEdit || !!cell.lock}
                        title={cell.lock}
                        onPointerDown={(event) => {
                          if (here?.source === "cell") return;
                          ref.current?.focus({ preventScroll: true });
                          select(point, event.shiftKey ? anchor : point);
                        }}
                        onDoubleClick={() => {
                          if (focused && !here) begin();
                        }}
                        {...stylex.props(
                          styles.cell,
                          cell.numeric && styles.numeric,
                          cell.pending && styles.pending,
                          !!cell.lock && styles.locked,
                          selected && !focused && styles.selected,
                          cell.changed && styles.changed,
                          focused && styles.focused,
                        )}
                      >
                        {here?.source === "cell" ? (
                          <BaseInput
                            autoFocus
                            ref={caretToEnd}
                            aria-label={labelForValue}
                            value={here.text}
                            onChange={(event) =>
                              edit({ ...here, text: event.currentTarget.value })
                            }
                            onKeyDown={editorKeys}
                            onBlur={() => commit()}
                            {...stylex.props(styles.editor)}
                          />
                        ) : (
                          (here?.text ?? cell.text)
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
      {current.lock && <Metadata id={`${id}-lock`}>{current.lock}</Metadata>}
    </div>
  );
}
