import { useLayoutEffect, useState } from "react";
import type { Signal } from "@a2ui/web_core";
import { ArrowDown, ArrowUp, ArrowUpDown } from "@flame/icons/react";
import { isJSONObject, isJSONNumber } from "@frame/sdk/json";
import {
  Button,
  ComparisonCell,
  ComparisonTable,
  Icon,
  Metadata,
  ToggleButton,
} from "@flame/ui";
import type { TableColumnKind } from "../contracts/catalog";
import { quantity } from "../contracts/quantities";
import { compareCells, recordKeys, valueText } from "../contracts/records";
import { rowFields } from "../contracts/surfaceData";
import { useDisplay } from "./display";

type DataRow = { index: number; id?: string; get(field: string): unknown };
function quantityText(value: unknown): string | undefined {
  const text = valueText(value);
  return text?.trim() ? text : undefined;
}

export interface LinkedRows {
  rows?: unknown;
  selection?: {
    field: string;
    value?: string;
    setValue: (key: string) => void;
  };
}

export interface RowView {
  rows: DataRow[];
  indexLabel?: string;
  selected?: string;
  onSelect?: (key: string) => void;
}

function projectRows(
  items: unknown[],
  keyField?: string,
  original?: ReadonlyMap<unknown, number>,
) {
  const read = rowFields(items);
  const keys = keyField && recordKeys(items, keyField, read);
  if (keyField && !keys) return;
  const rows: DataRow[] = [];
  for (const [index, value] of items.entries()) {
    if (!isJSONObject(value)) continue;
    const get = (field: string) => read(index, field);
    const key = keyField ? get(keyField) : undefined;
    const sourceIndex = original ? original.get(value) : index;
    if (sourceIndex === undefined)
      throw new Error("genui: projected row has no source record");
    rows.push({
      get,
      id: typeof key === "string" ? key : undefined,
      index: sourceIndex,
    });
  }
  return rows;
}

// Linked charts and tables share the SDK signal for one selection. Announce
// it once, transferring the notice when a tab or disclosure unmounts.
const notices = new WeakMap<Signal<unknown>, Set<(first: boolean) => void>>();

function HiddenSelection({
  selection,
  selected,
  clear,
}: {
  selection: Signal<unknown>;
  selected: string;
  clear(): void;
}) {
  const { t } = useDisplay();
  const [first, setFirst] = useState(false);
  useLayoutEffect(() => {
    let views = notices.get(selection);
    if (!views) {
      views = new Set();
      notices.set(selection, views);
    }
    views.add(setFirst);
    setFirst(views.size === 1);
    return () => {
      views.delete(setFirst);
      views.values().next().value?.(true);
    };
  }, [selection]);
  if (!first) return null;
  return (
    <div role="status" style={{ overflowWrap: "anywhere" }}>
      <Metadata>{t("data.hiddenSelection", { key: selected })}</Metadata>{" "}
      <Button size="sm" variant="ghost" onClick={clear}>
        {t("data.clearSelection")}
      </Button>
    </div>
  );
}

export function RowResults({
  data,
  selection,
  signal,
  original,
  indexLabel,
  render,
}: {
  data: unknown;
  selection?: LinkedRows["selection"];
  signal?: Signal<unknown>;
  original?: ReadonlyMap<unknown, number>;
  indexLabel?: string;
  render: (view: RowView) => React.ReactNode;
}) {
  const { t } = useDisplay();
  const selected = selection?.value;
  const rows = Array.isArray(data)
    ? projectRows(data, selection?.field, original)
    : [];
  const hidden = selected && !rows?.some((row) => row.id === selected);
  return (
    <>
      {hidden && signal && selection && (
        <HiddenSelection
          selection={signal}
          selected={selected}
          clear={() => selection.setValue("")}
        />
      )}
      {!rows ? (
        <Metadata>{t("data.invalidKeys")}</Metadata>
      ) : (
        render({ rows, selected, onSelect: selection?.setValue, indexLabel })
      )}
    </>
  );
}

export function DataTable(
  props: RowView & {
    label: string;
    columns: ReadonlyArray<{
      field: string;
      label: string;
      kind?: TableColumnKind;
    }>;
  },
) {
  const { t } = useDisplay();
  const missing = t("data.missing");
  const {
    label,
    rows: records,
    columns,
    indexLabel,
    selected,
    onSelect,
  } = props;
  const [sort, setSort] = useState<{ column: number; descending: boolean }>();
  if (!records.length) return <Metadata>{t("data.empty")}</Metadata>;
  const rows = records.map(({ get, id, index }) => ({
    id,
    index,
    values: columns.map(({ field }) => get(field)),
  }));
  const numericColumns = columns.map(({ kind }, index) => {
    if (kind !== undefined) return kind === "quantity";
    const present = rows
      .map((row) => row.values[index])
      .filter((value) => valueText(value) !== undefined);
    return present.length > 0 && present.every(isJSONNumber);
  });
  if (sort)
    rows.sort((a, b) =>
      compareCells(
        a.values[sort.column],
        b.values[sort.column],
        !!numericColumns[sort.column],
        sort.descending,
      ),
    );
  return (
    <ComparisonTable label={label} style={{ maxHeight: "24rem" }}>
      <thead>
        <tr>
          {columns.map(({ label, field, kind }, i) => (
            <ComparisonCell
              key={i}
              scope="col"
              numeric={numericColumns[i]}
              sort={
                sort?.column === i
                  ? sort.descending
                    ? "descending"
                    : "ascending"
                  : undefined
              }
              leading={kind === "rowHeader" && i === 0}
            >
              <Button
                size="sm"
                variant="ghost"
                onClick={() =>
                  setSort(
                    sort?.column !== i
                      ? { column: i, descending: false }
                      : sort.descending
                        ? undefined
                        : { column: i, descending: true },
                  )
                }
              >
                {label}
                <Icon
                  glyph={
                    sort?.column !== i
                      ? ArrowUpDown
                      : sort.descending
                        ? ArrowDown
                        : ArrowUp
                  }
                />
              </Button>
              {indexLabel && (
                <Metadata>
                  <code>{field}</code>
                </Metadata>
              )}
            </ComparisonCell>
          ))}
          {indexLabel && (
            <ComparisonCell scope="col" numeric>
              {indexLabel}
            </ComparisonCell>
          )}
        </tr>
      </thead>
      <tbody>
        {rows.map(({ values, index, id }) => (
          <tr key={id ?? index}>
            {values.map((value, j) => {
              const kind = columns[j]?.kind;
              const rowHeader = kind === "rowHeader";
              const content =
                kind === "quantity" ? quantityText(value) : valueText(value);
              return (
                <ComparisonCell
                  key={j}
                  scope={rowHeader ? "row" : undefined}
                  numeric={
                    numericColumns[j] &&
                    (content === undefined || quantity(value) !== undefined)
                  }
                  leading={rowHeader && j === 0}
                >
                  {id && j === 0 ? (
                    <ToggleButton
                      size="sm"
                      variant="ghost"
                      pressed={id === selected}
                      onPressedChange={(pressed) =>
                        onSelect?.(pressed ? id : "")
                      }
                    >
                      {content ?? id}
                    </ToggleButton>
                  ) : (
                    (content ?? (
                      <>
                        <span aria-hidden="true">—</span>
                        <span className="sr-only">{missing}</span>
                      </>
                    ))
                  )}
                </ComparisonCell>
              );
            })}
            {indexLabel && <ComparisonCell numeric>{index}</ComparisonCell>}
          </tr>
        ))}
      </tbody>
    </ComparisonTable>
  );
}
