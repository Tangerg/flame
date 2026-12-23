import { useLayoutEffect, useState } from "react";
import { useSignalValue } from "@a2ui/react";
import * as token from "@flame/ui/tokens.stylex";
import type { ComponentContext, Signal } from "@a2ui/web_core";
import { ArrowDown, ArrowUp, ArrowUpDown, Ellipsis } from "@flame/icons/react";
import { isJSONObject, isJSONNumber } from "@frame/sdk/json";
import {
  Button,
  ComparisonCell,
  ComparisonTable,
  Dropdown,
  Icon,
  RecordHeading,
  useCopy,
  Metadata,
  Skeleton,
  ToggleButton,
} from "@flame/ui";
import type { TableColumnKind } from "../contracts/catalog";
import { quantity } from "../contracts/quantities";
import {
  compareCells,
  recordKeys,
  sourcePath,
  valueText,
} from "../contracts/records";
import { sourceRecords } from "../contracts/projections";
import { isDraftPath, rowFields } from "../contracts/surfaceData";
import { useDisplay, useInteractions, usePreference } from "./display";
import { MissingValue } from "./readings";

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
  const { dataContext, componentModel } = context;
  const source = useSignalValue(dataContext.dataModel.getSignal(resolved));
  const [inspecting, inspect] = useState(false);
  const { t } = useDisplay();
  const binding = useInteractions(inspecting)?.sourceOf(resolved);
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
  const { t, preview } = useDisplay();
  const selected = valueText(selection?.value);
  if (preview && !Array.isArray(data))
    return <Skeleton style={{ height: "3rem" }} />;
  if (!Array.isArray(data)) return <Metadata>{t("data.unavailable")}</Metadata>;
  const rows = projectRows(data, selection, original);
  if (!rows)
    return (
      <Metadata>
        {t(selection ? "data.invalidKeys" : "data.invalidRows")}
      </Metadata>
    );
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
          clear={numeric ? undefined : () => select("")}
        />
      )}
      {render({
        context,
        rows,
        selected,
        onSelect: selection && select,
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
      kind?: TableColumnKind;
    }>;
  },
) {
  const { label, rows: records, columns, source, selected, onSelect } = props;
  const { t } = useDisplay();
  const indexLabel = source?.details ? t("data.index") : undefined;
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
  const selectedRow = selected
    ? rows.find((row) => row.id === selected)
    : undefined;
  const actions = t("data.actions", { label });
  function markdown(ordered: typeof rows) {
    return [
      markdownRow(columns.map(({ label }) => label)),
      markdownRow(columns.map(() => "---")),
      ...ordered.map(({ values }) =>
        markdownRow(values.map((value) => valueText(value) ?? "—")),
      ),
    ].join("\n");
  }
  return (
    <>
      <RecordHeading
        title={label}
        actions={
          <Dropdown>
            <Button aria-label={actions} variant="ghost" isIconOnly size="sm">
              <Icon glyph={Ellipsis} />
            </Button>
            <Dropdown.Popover placement="bottom end" aria-label={actions}>
              <Dropdown.Menu>
                <CopyItem
                  label={t("data.copyTable")}
                  content={() => markdown(rows)}
                />
                {selectedRow && (
                  <CopyItem
                    label={t("data.copyRow")}
                    content={() => markdown([selectedRow])}
                  />
                )}
                {source && (
                  <Dropdown.Item onClick={source.toggle}>
                    {t(source.details ? "data.hideSource" : "data.source")}
                  </Dropdown.Item>
                )}
              </Dropdown.Menu>
            </Dropdown.Popover>
          </Dropdown>
        }
      />
      {source?.details}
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
          {rows.map(({ values, index, id, source }, position) => (
            <tr key={id ?? index}>
              {values.map((value, j) => {
                const kind = columns[j]?.kind;
                const rowHeader = kind === "rowHeader";
                const content = valueText(value);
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
                        aria-label={
                          content === undefined
                            ? t("data.selectRow", { number: position + 1 })
                            : undefined
                        }
                        pressed={id === selected}
                        onPressedChange={(pressed) =>
                          onSelect?.(pressed ? id : "")
                        }
                      >
                        {content ?? <MissingValue />}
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
    </>
  );
}

function markdownRow(values: string[]) {
  const cells = values.map((value) =>
    value
      .replace(/([\\|\x60*_~<>\[\]&])/g, "\\$1")
      .replace(/\r\n?|\n/g, "<br>"),
  );
  return "| " + cells.join(" | ") + " |";
}

function CopyItem({ label, content }: { label: string; content(): string }) {
  const copy = useCopy(content, label);
  return <Dropdown.Item onClick={() => void copy()}>{label}</Dropdown.Item>;
}
