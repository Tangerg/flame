import type { ReactNode } from "react";
import { CopyMenu } from "./copy-menu";
import { MoreMenu } from "./more-menu";
import { MissingValue, RecordHeading } from "../basic/records";
import { Table, type TableProps } from "./table";

/** A column's position and order. An absent sort preserves input order. */
export interface ValueTableSort {
  column: number;
  descending: boolean;
}

interface ValueColumn<Row> {
  label: string;
  field?: string;
  isRowHeader?: boolean;
  numeric?: boolean | ((row: Row) => boolean);
  value(row: Row): string | number | null | undefined;
}

/** Named columns of text or numbers, with optional sorting, selection and Markdown copy. */
export interface ValueTableProps<Row> extends Pick<
  TableProps,
  "label" | "style"
> {
  rows: readonly Row[];
  rowKey(row: Row): string;
  columns: readonly ValueColumn<Row>[];
  missingLabel: string;
  sorting?: {
    value?: ValueTableSort;
    onChange(value: ValueTableSort | undefined): void;
    compare(left: Row, right: Row, order: ValueTableSort): number;
  };
  selection?: {
    value?: string;
    onChange?(key: string | undefined): void;
    unnamedLabel(position: number): string;
  };
  copy?: {
    label: string;
    table: string;
    row: string;
    actions?: ReactNode;
  };
  source?: {
    details: ReactNode;
    label: string;
    index(row: Row): string;
  };
}

function markdownRow(values: string[]) {
  const cells = values.map((value) =>
    value
      .replace(/([\\|\x60*_~<>\[\]&])/g, "\\$1")
      .replace(/\r\n?|\n/g, "<br>"),
  );
  return "| " + cells.join(" | ") + " |";
}

function nextSort(current: ValueTableSort | undefined, column: number) {
  if (current?.column !== column) return { column, descending: false };
  if (!current.descending) return { column, descending: true };
}

/** Reads scalar values in display order and keeps selection attached to row keys. */
export function ValueTable<Row>({
  label,
  style,
  rows,
  rowKey,
  columns,
  missingLabel,
  sorting,
  selection,
  copy,
  source,
}: ValueTableProps<Row>) {
  const order = sorting?.value;
  const ordered =
    sorting && order && columns[order.column]
      ? [...rows].sort((a, b) => sorting.compare(a, b, order))
      : rows;
  const onSelect = selection?.onChange;
  const selected = selection?.value;
  const current =
    copy && selected !== undefined
      ? ordered.find((row) => rowKey(row) === selected)
      : undefined;
  function namesRow(column: number) {
    return columns[column]?.isRowHeader || (column === 0 && !!onSelect);
  }
  function markdown(records: readonly Row[]) {
    return [
      markdownRow(columns.map(({ label }) => label)),
      markdownRow(columns.map(() => "---")),
      ...records.map((row) =>
        markdownRow(columns.map(({ value }) => String(value(row) ?? "—"))),
      ),
    ].join("\n");
  }
  return (
    <>
      {copy && (
        <RecordHeading
          title={label}
          actions={
            <MoreMenu label={copy.label}>
              <CopyMenu.Item
                label={copy.table}
                material={() => markdown(ordered)}
              />
              {current !== undefined && (
                <CopyMenu.Item
                  label={copy.row}
                  material={() => markdown([current])}
                />
              )}
              {copy.actions}
            </MoreMenu>
          }
        />
      )}
      {source?.details}
      <Table label={label} style={style}>
        <Table.Header>
          {columns.map(({ label, field, numeric }, i) => (
            <Table.Column
              key={i}
              numeric={!!numeric && !namesRow(i)}
              isRowHeader={namesRow(i)}
              sort={
                order?.column === i
                  ? order.descending
                    ? "descending"
                    : "ascending"
                  : undefined
              }
              onSort={sorting && (() => sorting.onChange(nextSort(order, i)))}
            >
              {source && field ? (
                <span>
                  {label}
                  <br />
                  <code>{field}</code>
                </span>
              ) : (
                label
              )}
            </Table.Column>
          ))}
          {source && <Table.Column numeric>{source.label}</Table.Column>}
        </Table.Header>
        <Table.Body>
          {ordered.map((row, position) => {
            const key = rowKey(row);
            return (
              <Table.Row
                key={key}
                selected={key === selected}
                onSelectedChange={
                  onSelect && ((next) => onSelect(next ? key : undefined))
                }
              >
                {columns.map(({ value, numeric }, i) => {
                  const text = value(row);
                  const cell = text ?? <MissingValue label={missingLabel} />;
                  if (namesRow(i)) {
                    return (
                      <Table.RowHeader
                        key={i}
                        aria-label={
                          text == null && onSelect
                            ? selection.unnamedLabel(position + 1)
                            : undefined
                        }
                      >
                        {cell}
                      </Table.RowHeader>
                    );
                  }
                  return (
                    <Table.Cell
                      key={i}
                      numeric={
                        typeof numeric === "function"
                          ? text == null || numeric(row)
                          : numeric
                      }
                    >
                      {cell}
                    </Table.Cell>
                  );
                })}
                {source && <Table.Cell numeric>{source.index(row)}</Table.Cell>}
              </Table.Row>
            );
          })}
        </Table.Body>
      </Table>
    </>
  );
}
