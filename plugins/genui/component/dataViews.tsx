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
  Skeleton,
  ToggleButton,
} from "@flame/ui";
import type { TableColumnKind } from "../contracts/catalog";
import { quantity } from "../contracts/quantities";
import { compareCells, recordKeys, valueText } from "../contracts/records";
import { sourceRecords } from "../contracts/projections";
import { rowFields } from "../contracts/surfaceData";
import { useDisplay } from "./display";
import { MissingValue } from "./readings";

type DataRow = {
  index: number;
  source: string;
  id?: string;
  get(field: string): unknown;
};
function quantityText(value: unknown): string | undefined {
  const text = valueText(value);
  return text?.trim() ? text : undefined;
}

export interface LinkedRows {
  rows?: unknown;
  selection?: {
    field: string;
    value?: string | number;
    setValue: (key: string | number) => void;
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
  selection?: LinkedRows["selection"],
  original?: ReadonlyMap<unknown, number>,
) {
  const read = rowFields(items);
  if (selection && !recordKeys(items, selection, read)) return;
  const rows: DataRow[] = [];
  for (const [index, value] of items.entries()) {
    if (!isJSONObject(value)) continue;
    const get = (field: string) => read(index, field);
    const key = selection ? String(get(selection.field)) : undefined;
    const source = original
      ? sourceRecords(value)
          .map((record) => {
            const position = original.get(record);
            if (position === undefined)
              throw new Error("genui: projected row has no source record");
            return position;
          })
          .join(", ")
      : String(index);
    rows.push({
      get,
      id: key,
      index,
      source,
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
  clear?: () => void;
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
      {clear && (
        <Button size="sm" variant="ghost" onClick={clear}>
          {t("data.clearSelection")}
        </Button>
      )}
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
  const { t, preview } = useDisplay();
  const selected = valueText(selection?.value);
  if (preview && !Array.isArray(data))
    return <Skeleton style={{ height: "3rem" }} />;
  if (!Array.isArray(data)) return <Metadata>{t("data.unavailable")}</Metadata>;
  const rows = projectRows(data, selection, original);
  if (!rows) return <Metadata>{t("data.invalidKeys")}</Metadata>;
  const hidden = selected && !rows.some((row) => row.id === selected);
  // Shared controls expose string IDs. Convert only validated, homogeneous
  // keys at this boundary. Numeric inputs such as Slider cannot be cleared.
  const numeric = typeof selection?.value === "number";
  function select(id: string) {
    if (numeric && !id) return;
    selection?.setValue(numeric ? Number(id) : id);
  }
  return (
    <>
      {hidden && signal && selection && (
        <HiddenSelection
          selection={signal}
          selected={selected}
          clear={numeric ? undefined : () => select("")}
        />
      )}
      {render({ rows, selected, onSelect: selection && select, indexLabel })}
    </>
  );
}

export function EmptyRows({ label }: { label: string }) {
  const { t } = useDisplay();
  return (
    <Metadata>
      {label} · {t("data.empty")}
    </Metadata>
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
  const {
    label,
    rows: records,
    columns,
    indexLabel,
    selected,
    onSelect,
  } = props;
  const [sort, setSort] = useState<{ column: number; descending: boolean }>();
  if (!records.length) return <EmptyRows label={label} />;
  const rows = records.map(({ get, id, index, source }) => ({
    id,
    source,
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
        {rows.map(({ values, index, id, source }) => (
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
                    (content ?? <MissingValue />)
                  )}
                </ComparisonCell>
              );
            })}
            {indexLabel && <ComparisonCell numeric>{source}</ComparisonCell>}
          </tr>
        ))}
      </tbody>
    </ComparisonTable>
  );
}
