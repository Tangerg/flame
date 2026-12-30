import type { Key, ReactNode } from "react";
import { Table, type TableColumnProps, type TableProps } from "./table";

interface ReportField<Row> extends Pick<TableColumnProps, "sort" | "onSort"> {
  label: string;
  render(row: Row): ReactNode;
}

export interface ReportTableProps<Row> extends Pick<
  TableProps,
  "label" | "style"
> {
  rows: readonly Row[];
  rowKey(row: Row): Key;
  name: ReportField<Row> & { fluid?: boolean };
  columns: readonly (ReportField<Row> & { id: string; numeric?: boolean })[];
  compare?: {
    value(row: Row): number | undefined;
    maximum?: number;
  };
  details(row: Row): ReactNode;
}

export function ReportTable<Row>({
  rows,
  rowKey,
  name,
  columns,
  compare,
  details,
  ...table
}: ReportTableProps<Row>) {
  const maximum = compare
    ? (compare.maximum ??
      rows.reduce((max, row) => Math.max(max, compare.value(row) ?? 0), 0))
    : 0;
  return (
    <Table {...table}>
      <Table.Header>
        <Table.Column isRowHeader sort={name.sort} onSort={name.onSort}>
          {name.label}
        </Table.Column>
        {columns.map(({ id, label, numeric, sort, onSort }) => (
          <Table.Column key={id} numeric={numeric} sort={sort} onSort={onSort}>
            {label}
          </Table.Column>
        ))}
      </Table.Header>
      <Table.Body>
        {rows.map((row) => {
          const amount = compare?.value(row);
          return (
            <Table.Row key={rowKey(row)} details={details(row)}>
              <Table.RowHeader
                fluid={name.fluid}
                bar={
                  amount !== undefined && maximum > 0
                    ? amount / maximum
                    : undefined
                }
              >
                {name.render(row)}
              </Table.RowHeader>
              {columns.map(({ id, numeric, render }) => (
                <Table.Cell key={id} numeric={numeric}>
                  {render(row)}
                </Table.Cell>
              ))}
            </Table.Row>
          );
        })}
      </Table.Body>
    </Table>
  );
}
