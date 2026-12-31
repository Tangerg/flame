import { useLayoutEffect, useState } from "react";
import { useSignalValue } from "@a2ui/react";
import * as token from "@flame/ui/tokens.stylex";
import type { ComponentContext, Signal } from "@a2ui/web_core";
import { isJSONObject, isJSONNumber } from "@frame/sdk/json";
import { ValueTable, Button, MoreMenu, Metadata } from "@flame/ui";
import { quantity } from "../contracts/quantities";
import {
  compareCells,
  recordKeys,
  sourcePath,
  valueText,
} from "../contracts/records";
import { sourceRecords } from "../contracts/projections";
import type { Operation } from "../contracts/operations";
import {
  isDraftPath,
  operationResultPath,
  rowFields,
} from "../contracts/surfaceData";
import { useDisplay, useInteractions, usePreference } from "./display";

type DataRow = {
  index: number;
  source: string;
  id?: string;
  get(field: string): unknown;
};

interface LinkedRows {
  rows?: unknown;
  selection?: {
    field: string;
    value?: string | number;
    setValue: (key: string | number) => void;
  };
}

interface SourceView {
  toggle(): void;
  details: React.ReactNode;
}

export interface RowView {
  context: ComponentContext;
  rows: DataRow[];
  source?: SourceView;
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
    if (!isJSONObject(value)) return;
    const get = (field: string) => read(index, field);
    const key = selection ? String(get(selection.field)) : undefined;
    const source = original
      ? sourceRecords(value)
          .map((record) => {
            const position = original.get(record);
            if (position === undefined) {
              throw new Error("genui: projected row has no source record");
            }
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
  clear,
}: {
  selection: Signal<unknown>;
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
      <Metadata>{t("data.hiddenSelection")}</Metadata>{" "}
      {clear && (
        <Button size="sm" variant="ghost" onClick={clear}>
          {t("data.clearSelection")}
        </Button>
      )}
    </div>
  );
}

type RenderRows = (view: RowView) => React.ReactNode;

function sourceOf(operations: ReadonlyMap<string, Operation>, path: string) {
  return [...operations.values()].find(({ id }) =>
    path.startsWith(operationResultPath(id) + "/"),
  )?.binding;
}

function SourcedRows({
  context,
  resolved,
  rows,
  children,
}: {
  context: ComponentContext;
  resolved: string;
  rows: unknown;
  children: (
    records: unknown,
    original?: ReadonlyMap<unknown, number>,
    source?: SourceView,
  ) => React.ReactNode;
}) {
  "use no memo"; // The SDK's records change in place.
  const { dataContext, componentModel } = context;
  const source = useSignalValue(dataContext.dataModel.getSignal(resolved));
  const [inspecting, inspect] = useState(false);
  const { t } = useDisplay();
  const operations = useInteractions(inspecting)?.operations;
  const binding = operations && sourceOf(operations, resolved);
  const expression = componentModel.properties.rows;
  const derived = expression?.["@call"] !== undefined;
  // React props contain copies. Resolve against the SDK's current records
  // for source identity and for in-place edits of nested draft fields.
  const records = !derived
    ? source
    : inspecting || isDraftPath(resolved)
      ? dataContext.resolveDynamicValue(expression)
      : rows;
  const original =
    inspecting && derived && Array.isArray(source)
      ? new Map(source.map((record, index) => [record, index]))
      : undefined;
  return children(records, original, {
    toggle: () => inspect(!inspecting),
    details: inspecting && (
      <div style={{ overflowWrap: "anywhere" }}>
        <Metadata>
          <code>{resolved}</code>
        </Metadata>
        {binding && (
          <>
            <Metadata>
              {t("interaction.method")} · {binding.operation}
            </Metadata>
            <Metadata>
              {t("interaction.installation")} · {binding.source.installationId}{" "}
              · {binding.source.contributionId}
            </Metadata>
          </>
        )}
      </div>
    ),
  });
}

export function displayRows(
  context: ComponentContext,
  { rows, selection }: LinkedRows,
  render: RenderRows,
) {
  const { dataContext, componentModel } = context;
  const { properties } = componentModel;
  const selected = properties.selection?.value?.["@path"];
  const signal =
    typeof selected === "string"
      ? dataContext.dataModel.getSignal(dataContext.resolvePath(selected))
      : undefined;
  const path = sourcePath(properties.rows);
  function show(
    data: unknown,
    original?: ReadonlyMap<unknown, number>,
    source?: SourceView,
  ) {
    return (
      <RowResults
        context={context}
        data={data}
        selection={selection}
        signal={signal}
        original={original}
        source={source}
        render={render}
      />
    );
  }
  return (
    <div
      style={{
        display: "grid",
        gridTemplateColumns: "minmax(0, 1fr)",
        gap: token.space.s1,
        minWidth: 0,
        maxWidth: "100%",
        overflowWrap: "anywhere",
      }}
    >
      {path === undefined ? (
        show(rows)
      ) : (
        <SourcedRows
          context={context}
          resolved={dataContext.resolvePath(path)}
          rows={rows}
        >
          {show}
        </SourcedRows>
      )}
    </div>
  );
}

function RowResults({
  context,
  data,
  selection,
  signal,
  original,
  source,
  render,
}: {
  context: ComponentContext;
  data: unknown;
  selection?: LinkedRows["selection"];
  signal?: Signal<unknown>;
  original?: ReadonlyMap<unknown, number>;
  source?: SourceView;
  render: (view: RowView) => React.ReactNode;
}) {
  "use no memo"; // The SDK's records change in place.
  const { t, readOnly, edit } = useDisplay();
  const selected = valueText(selection?.value);
  if (!Array.isArray(data)) return <Metadata>{t("data.unavailable")}</Metadata>;
  const rows = projectRows(data, selection, original);
  if (!rows) {
    return (
      <Metadata>
        {t(selection ? "data.invalidKeys" : "data.invalidRows")}
      </Metadata>
    );
  }
  const hidden = selected && !rows.some((row) => row.id === selected);
  // Shared controls expose string IDs. Convert only validated, homogeneous
  // keys at this boundary. Numeric inputs such as Slider cannot be cleared.
  const numeric = typeof selection?.value === "number";
  function select(id: string) {
    if (numeric && !id) return;
    if (edit(context)) selection?.setValue(numeric ? Number(id) : id);
  }
  return (
    <>
      {hidden && signal && selection && (
        <HiddenSelection
          selection={signal}
          clear={readOnly || numeric ? undefined : () => select("")}
        />
      )}
      {render({
        context,
        rows,
        selected,
        onSelect: !readOnly && selection ? select : undefined,
        source,
      })}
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
      isRowHeader?: boolean;
      numeric?: boolean;
    }>;
  },
) {
  const { label, rows: records, columns, source, selected, onSelect } = props;
  const { t } = useDisplay();
  const [sort, setSort] = usePreference(props.context, "sort", undefined);
  if (!records.length) return <EmptyRows label={label} />;
  const rows = records.map(({ get, id, index, source }) => ({
    id,
    source,
    index,
    values: columns.map(({ field }) => {
      const value = get(field);
      return typeof value === "string" && !value.trim() ? undefined : value;
    }),
  }));
  const numericColumns = columns.map(({ numeric }, index) => {
    if (numeric !== undefined) return numeric;
    const present = rows
      .map((row) => row.values[index])
      .filter((value) => valueText(value) !== undefined);
    return present.length > 0 && present.every(isJSONNumber);
  });
  return (
    <ValueTable<(typeof rows)[number]>
      label={label}
      rows={rows}
      rowKey={(row) => row.id ?? String(row.index)}
      style={{ maxHeight: "24rem" }}
      columns={columns.map(({ label, field, isRowHeader }, i) => ({
        label,
        field,
        isRowHeader,
        numeric:
          numericColumns[i] && ((row) => quantity(row.values[i]) !== undefined),
        value: (row) => valueText(row.values[i]),
      }))}
      missingLabel={t("data.missing")}
      sorting={{
        value: sort,
        onChange: setSort,
        compare: (a, b, { column, descending }) =>
          compareCells(
            a.values[column],
            b.values[column],
            !!numericColumns[column],
            descending,
          ),
      }}
      selection={{
        value: selected,
        onChange: onSelect && ((id) => onSelect(id ?? "")),
        unnamedLabel: (number) => t("data.selectRow", { number }),
      }}
      copy={{
        label: t("data.actions", { label }),
        table: t("data.copyTable"),
        row: t("data.copyRow"),
        actions: source && (
          <MoreMenu.Item
            label={t(source.details ? "data.hideSource" : "data.source")}
            onClick={source.toggle}
          />
        ),
      }}
      source={
        source?.details
          ? {
              label: t("data.index"),
              details: source.details,
              index: (row) => row.source,
            }
          : undefined
      }
    />
  );
}
