import type { Key } from "react";
import { RecordExcerpt, RecordMeta, RecordSummary } from "../basic/records";
import { Switch, type SwitchProps } from "../basic/switch";
import { Table } from "./table";

export interface SwitchMatrixProps<Row, Column extends string> {
  label: string;
  name: string;
  rows: readonly Row[];
  identify(row: Row): {
    id: Key;
    title: string;
    meta?: string;
    description?: string;
  };
  columns: readonly { id: Column; label: string }[];
  control(
    row: Row,
    column: NoInfer<Column>,
  ): Pick<SwitchProps, "ref" | "disabled"> & {
    label: string;
    checked: boolean;
    onCheckedChange: NonNullable<SwitchProps["onCheckedChange"]>;
  };
}

export function SwitchMatrix<Row, Column extends string>({
  label,
  name,
  rows,
  identify,
  columns,
  control,
}: SwitchMatrixProps<Row, Column>) {
  return (
    <Table label={label} layout="controls">
      <Table.Header>
        <Table.Column isRowHeader>{name}</Table.Column>
        {columns.map((column) => (
          <Table.Column key={column.id}>{column.label}</Table.Column>
        ))}
      </Table.Header>
      <Table.Body>
        {rows.map((row) => {
          const { id, title, meta, description } = identify(row);
          return (
            <Table.Row key={id}>
              <Table.RowHeader fluid>
                <RecordSummary
                  title={title}
                  status={meta && <RecordMeta>{meta}</RecordMeta>}
                  description={
                    description && <RecordExcerpt>{description}</RecordExcerpt>
                  }
                />
              </Table.RowHeader>
              {columns.map((column) => {
                const { label: accessibleName, ...props } = control(
                  row,
                  column.id,
                );
                return (
                  <Table.Cell key={column.id} control>
                    <Switch {...props} aria-label={accessibleName}>
                      <Table.ControlLabel>{column.label}</Table.ControlLabel>
                    </Switch>
                  </Table.Cell>
                );
              })}
            </Table.Row>
          );
        })}
      </Table.Body>
    </Table>
  );
}
