import * as stylex from "@stylexjs/stylex";
import { useState } from "react";
import { FormField } from "./form";
import { Table } from "./table";
import { Input } from "../basic/text-field";
import { space, weight } from "../tokens.stylex";

const styles = stylex.create({
  corner: { display: "block", paddingInlineStart: space.s1_5 },
  input: {
    minWidth: 0,
    paddingInline: space.s1_5,
    scrollMarginInline: space.s1,
    "--field-border": "transparent",
    "--field-control-shadow": "0 0 transparent",
    "--field-fill": "transparent",
    "--field-hover-fill": "var(--fill-hover)",
    textOverflow: "ellipsis",
  },
  heading: { fontWeight: weight.medium },
  numberColumn: {
    textAlign: "end",
    fontVariantNumeric: "tabular-nums",
    scrollMarginInlineStart: `calc(var(--pinned-field-width) + ${space.s1})`,
  },
  cell: { contain: "inline-size" },
});

export interface NumberMatrixData {
  rows: string[];
  columns: { name: string; values: (number | null)[] }[];
}

function parse(text: string) {
  return text.trim() ? Number(text) : null;
}

function invalid(value: number | null) {
  return value !== null && !Number.isFinite(value);
}

export function useNumberMatrix(initial: NumberMatrixData) {
  const [rows, setRows] = useState(initial.rows);
  const [columns, setColumns] = useState(() =>
    initial.columns.map(({ name, values }) => ({
      name,
      values: values.map((value) => (value === null ? "" : String(value))),
    })),
  );
  const [checked, setChecked] = useState(false);

  return {
    rows,
    columns,
    checked,
    renameRow(index: number, name: string) {
      setRows(rows.with(index, name));
    },
    renameColumn(index: number, name: string) {
      setColumns(columns.with(index, { ...columns[index]!, name }));
    },
    edit(row: number, index: number, text: string) {
      const column = columns[index]!;
      setColumns(
        columns.with(index, {
          ...column,
          values: column.values.with(row, text),
        }),
      );
    },
    read(): NumberMatrixData | undefined {
      const values = columns.map(({ name, values }) => ({
        name,
        values: values.map(parse),
      }));
      if (values.some((column) => column.values.some(invalid))) {
        setChecked(true);
        return;
      }
      return { rows, columns: values };
    },
  };
}

export interface NumberMatrixProps {
  field: ReturnType<typeof useNumberMatrix>;
  label: string;
  labels: {
    corner: string;
    row(number: number): string;
    column(number: number): string;
    invalid: string;
  };
  maxLength?: { row?: number; column?: number };
  readOnly?: boolean;
}

export function NumberMatrix({
  field,
  label,
  labels,
  maxLength,
  readOnly,
}: NumberMatrixProps) {
  const { rows, columns, checked } = field;
  const heading = stylex.props(styles.input, styles.heading);
  return (
    <Table label={label} layout="fields" bleed={false}>
      <Table.Header>
        <Table.Column isRowHeader>
          <span {...stylex.props(styles.corner)}>{labels.corner}</span>
        </Table.Column>
        {columns.map(({ name }, column) => (
          <Table.Column key={column}>
            <Input
              {...stylex.props(
                styles.input,
                styles.heading,
                styles.numberColumn,
              )}
              aria-label={labels.column(column + 1)}
              placeholder={labels.column(column + 1)}
              size={1}
              value={name}
              maxLength={maxLength?.column}
              onChange={(event) =>
                field.renameColumn(column, event.target.value)
              }
              fullWidth
              readOnly={readOnly}
            />
          </Table.Column>
        ))}
      </Table.Header>
      <Table.Body>
        {rows.map((title, row) => (
          <Table.Row key={row}>
            <Table.RowHeader>
              <Input
                {...heading}
                aria-label={labels.row(row + 1)}
                placeholder={labels.row(row + 1)}
                size={1}
                value={title}
                maxLength={maxLength?.row}
                onChange={(event) => field.renameRow(row, event.target.value)}
                fullWidth
                readOnly={readOnly}
              />
            </Table.RowHeader>
            {columns.map(({ name, values }, column) => {
              const text = values[row]!;
              const columnName = name.trim() || labels.column(column + 1);
              const rowName = title.trim() || labels.row(row + 1);
              return (
                <Table.Cell key={column}>
                  <div {...stylex.props(styles.cell)}>
                    <FormField
                      error={checked && invalid(parse(text)) && labels.invalid}
                    >
                      <Input
                        {...stylex.props(styles.input, styles.numberColumn)}
                        aria-label={`${columnName} · ${rowName}`}
                        inputMode="decimal"
                        placeholder="–"
                        value={text}
                        onChange={(event) =>
                          field.edit(row, column, event.target.value)
                        }
                        fullWidth
                        readOnly={readOnly}
                      />
                    </FormField>
                  </div>
                </Table.Cell>
              );
            })}
          </Table.Row>
        ))}
      </Table.Body>
    </Table>
  );
}
