import { Plus, X } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import { useLayoutEffect, useRef, type Key, type ReactNode } from "react";
import { Button } from "./button";
import { availableFocusTarget } from "./focus";
import { Icon } from "./font-scale";
import { FIELD_CONTROL } from "./form-attempt";
import { layout } from "./tokens.stylex";
import { Tooltip } from "./tooltip";

const stacked = "@container field-list (width < 22rem)";

const styles = stylex.create({
  root: {
    display: "grid",
    gridTemplateColumns: "minmax(0, 1fr)",
    gap: layout.labelGap,
    containerType: "inline-size",
    containerName: "field-list",
  },
  rows: {
    display: "grid",
    gridTemplateColumns: "minmax(0, 1fr)",
    margin: 0,
    padding: 0,
    listStyleType: "none",
    gap: {
      default: layout.labelGap,
      ":has([data-slot='form-field'])": layout.sectionGap,
    },
  },
  pairs: { gap: { default: layout.controlGap, [stacked]: layout.fieldGap } },
  pair: {
    gridTemplateColumns: {
      default: "minmax(0, 2fr) minmax(0, 3fr)",
      [stacked]: "minmax(0, 1fr)",
    },
    rowGap: layout.labelGap,
    columnGap: layout.controlGap,
    alignItems: "start",
  },
  row: {
    display: "grid",
    gridTemplateColumns: "minmax(0, 1fr) auto",
    gap: layout.controlGap,
    alignItems: "start",
  },
  fields: {
    display: "grid",
    gridTemplateColumns: "minmax(0, 1fr)",
    gap: layout.fieldGap,
  },
  add: { "--ghost-hang": 1 },
});

export interface FieldListProps<Row> {
  rows: readonly Row[];
  rowKey?(row: Row): Key;
  createRow(): Row;
  onRowsChange(rows: Row[]): void;
  addLabel: string;
  removeLabel(position: number): string;
  disabled?: boolean;
  paired?: boolean;
  maxRows?: number;
  children(row: Row, update: (next: Row) => void): ReactNode;
}

export function FieldList<Row>({
  rows,
  rowKey,
  createRow,
  onRowsChange,
  addLabel,
  removeLabel,
  disabled,
  paired,
  maxRows,
  children,
}: FieldListProps<Row>) {
  const list = useRef<HTMLOListElement>(null);
  const add = useRef<HTMLButtonElement>(null);
  const pending = useRef<number | undefined>(undefined);
  useLayoutEffect(() => {
    const position = pending.current;
    if (position === undefined) return;
    pending.current = undefined;
    const row = list.current?.querySelector<HTMLLIElement>(
      `:scope > li:nth-child(${Math.min(position, rows.length)})`,
    );
    const controls = row?.firstElementChild?.querySelectorAll<HTMLElement>(
      `${FIELD_CONTROL}:not([readonly], [aria-disabled="true"], [type="hidden"])`,
    );
    const field = controls && Array.from(controls).find(availableFocusTarget);
    (field ?? row ?? add.current)?.focus();
  }, [rows]);

  return (
    <div data-slot="field-list" {...stylex.props(styles.root)}>
      {rows.length > 0 && (
        <ol
          ref={list}
          role="list"
          {...stylex.props(styles.rows, paired && styles.pairs)}
        >
          {rows.map((row, index) => (
            <li
              key={rowKey?.(row) ?? index}
              tabIndex={-1}
              {...stylex.props(styles.row)}
            >
              <div {...stylex.props(styles.fields, paired && styles.pair)}>
                {children(row, (next) =>
                  onRowsChange(
                    rows.map((item, i) => (i === index ? next : item)),
                  ),
                )}
              </div>
              <Tooltip.Button
                variant="ghost"
                isIconOnly
                disabled={disabled}
                aria-label={removeLabel(index + 1)}
                onClick={() => {
                  pending.current = index + 1;
                  onRowsChange(rows.filter((_, i) => i !== index));
                }}
              >
                <Icon glyph={X} />
              </Tooltip.Button>
            </li>
          ))}
        </ol>
      )}
      <div {...stylex.props(styles.add)}>
        <Button
          ref={add}
          variant="ghost"
          size="sm"
          disabled={
            disabled || (maxRows !== undefined && rows.length >= maxRows)
          }
          onClick={() => {
            pending.current = rows.length + 1;
            onRowsChange([...rows, createRow()]);
          }}
        >
          <Icon glyph={Plus} size="sm" />
          {addLabel}
        </Button>
      </div>
    </div>
  );
}
