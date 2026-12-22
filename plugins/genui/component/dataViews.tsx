import { useLayoutEffect, useState } from "react";
import type { Signal } from "@a2ui/web_core";
import { ArrowDown, ArrowUp, ArrowUpDown } from "@flame/icons/react";
import {
  compareJSONNumbers,
  isJSONObject,
  isJSONNumber,
} from "@frame/sdk/json";
import {
  Button,
  ComparisonCell,
  ComparisonTable,
  Icon,
  Metadata,
  ToggleButton,
} from "@flame/ui";
import * as token from "@flame/ui/tokens.stylex";
import type { TableColumnKind } from "../contracts/catalog";
import { quantity } from "../contracts/quantities";
import { rowFields } from "../contracts/surfaceData";
import { useDisplay } from "./display";

type DataRow = { index: number; id?: string; get(field: string): unknown };
type Projection = { search: string; rows?: DataRow[] };

// The SDK publishes a new array snapshot on every nested write. Keep just
// the latest filter per key field and never retain older snapshots.
const snapshots = new WeakMap<
  unknown[],
  {
    read: ReturnType<typeof rowFields>;
    projections: Map<string | undefined, Projection>;
  }
>();

function valueText(value: unknown): string | undefined {
  if (
    isJSONNumber(value) ||
    typeof value === "string" ||
    typeof value === "boolean"
  )
    return String(value);
}

function quantityText(value: unknown): string | undefined {
  const text = valueText(value);
  return text?.trim() ? text : undefined;
}

export interface LinkedRows {
  rows?: unknown;
  keyField?: string;
  selected?: string;
  selection?: Signal<unknown>;
  setSelected: (key: string) => void;
  filter?: string;
}

export interface RowView {
  rows: DataRow[];
  indexLabel?: string;
  selected?: string;
  onSelect: (key: string) => void;
}

function matches(value: unknown, search: string): boolean {
  if (Array.isArray(value))
    return value.some((child) => matches(child, search));
  if (isJSONObject(value))
    return Object.values(value).some((child) => matches(child, search));
  return !!valueText(value)?.toLocaleLowerCase().includes(search);
}

function projectRows(
  items: unknown[],
  keyField: string | undefined,
  search: string,
) {
  let snapshot = snapshots.get(items);
  if (!snapshot) {
    snapshot = { read: rowFields(items), projections: new Map() };
    snapshots.set(items, snapshot);
  }
  const { read, projections } = snapshot;
  const previous = projections.get(keyField);
  if (previous?.search === search) return previous.rows;
  const keys = new Set<string>();
  const rows: DataRow[] = [];
  for (const [index, value] of items.entries()) {
    if (!isJSONObject(value)) continue;
    const get = (field: string) => read(index, field);
    let id: string | undefined;
    if (keyField) {
      const key = get(keyField);
      if (typeof key !== "string" || !key.trim() || keys.has(key)) {
        projections.set(keyField, { search });
        return;
      }
      keys.add(key);
      id = key;
    }
    if (!search || matches(value, search)) rows.push({ get, index, id });
  }
  projections.set(keyField, { search, rows });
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
  options: { filter, keyField, selected, selection, setSelected },
  indexLabel,
  render,
}: {
  data: unknown;
  options: LinkedRows;
  indexLabel?: string;
  render: (view: RowView) => React.ReactNode;
}) {
  const { t } = useDisplay();
  const rows = Array.isArray(data)
    ? projectRows(data, keyField, filter?.trim().toLocaleLowerCase() ?? "")
    : [];
  const hidden = selected && !rows?.some((row) => row.id === selected);
  return (
    <>
      {hidden && selection && (
        <HiddenSelection
          selection={selection}
          selected={selected}
          clear={() => setSelected("")}
        />
      )}
      {!rows ? (
        <Metadata>{t("data.invalidKeys")}</Metadata>
      ) : (
        render({ rows, selected, onSelect: setSelected, indexLabel })
      )}
    </>
  );
}

function compare(
  a: unknown,
  b: unknown,
  numeric: boolean,
  descending: boolean,
) {
  const left = numeric ? quantityText(a) : valueText(a);
  const right = numeric ? quantityText(b) : valueText(b);
  if (left === undefined || right === undefined)
    return Number(left === undefined) - Number(right === undefined);
  const x = numeric ? quantity(a) : undefined;
  const y = numeric ? quantity(b) : undefined;
  if ((x === undefined) !== (y === undefined)) return x === undefined ? 1 : -1;
  const order =
    x !== undefined && y !== undefined
      ? compareJSONNumbers(x, y)
      : left.localeCompare(right);
  return descending ? -order : order;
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
      compare(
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
                      onPressedChange={(pressed) => onSelect(pressed ? id : "")}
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

export type ChartKind = "bar" | "line" | "sparkline";
type Point = {
  category: string;
  value: string;
  magnitude?: number;
  id?: string;
  index: number;
  active: boolean;
  above: boolean;
};

function Trend({
  points,
  compact,
  limit,
  threshold,
}: {
  points: Point[];
  compact: boolean;
  limit: number;
  threshold?: number;
}) {
  const height = compact ? 40 : 120;
  const center = height / 2;
  const y = (value: number) => center - (value / limit) * (center - 4);
  const x = (index: number) =>
    points.length === 1 ? 200 : 5 + (index / (points.length - 1)) * 390;
  const segments = points.map(({ magnitude }, index) => {
    if (magnitude === undefined) return "";
    const move = points[index - 1]?.magnitude === undefined;
    return (move ? "M" : "L") + x(index) + " " + y(magnitude);
  });
  return (
    <svg
      aria-hidden="true"
      width="100%"
      height={height}
      viewBox={`0 0 400 ${height}`}
      preserveAspectRatio="none"
    >
      <path d={`M0 ${center} H400`} stroke="currentColor" opacity={0.25} />
      {threshold !== undefined && Math.abs(threshold) <= limit && (
        <path
          d={`M0 ${y(threshold)} H400`}
          stroke={token.color.warningSoftForeground}
          strokeDasharray="5 4"
        />
      )}
      <path
        d={segments.join(" ")}
        fill="none"
        stroke={token.color.accent}
        vectorEffect="non-scaling-stroke"
        strokeWidth="2"
      />
      {points.map(
        ({ index, magnitude, active, above }, i) =>
          magnitude !== undefined && (
            <circle
              key={index}
              cx={x(i)}
              cy={y(magnitude)}
              r={active ? 4 : 2.5}
              fill={
                above ? token.color.warningSoftForeground : token.color.accent
              }
              stroke={active ? "currentColor" : "none"}
              strokeWidth={2}
            />
          ),
      )}
    </svg>
  );
}

function Bar({ point, limit }: { point: Point; limit: number }) {
  if (point.magnitude === undefined) return null;
  const negative = point.magnitude < 0;
  return (
    <div
      aria-hidden="true"
      style={{
        position: "relative",
        height: 6,
        marginBlockEnd: token.space.s2,
      }}
    >
      <div
        style={{
          position: "absolute",
          height: "100%",
          left: "50%",
          borderInlineStart: "1px solid currentColor",
        }}
      />
      <div
        style={{
          position: "absolute",
          width: (Math.abs(point.magnitude) / limit) * 50 + "%",
          ...(negative ? { right: "50%" } : { left: "50%" }),
          height: "100%",
          backgroundColor: point.above
            ? token.color.warningSoftForeground
            : point.active
              ? token.color.accent
              : "currentColor",
          opacity: point.active ? 1 : negative ? 0.45 : 0.75,
        }}
      />
    </div>
  );
}

export function Chart(
  props: RowView & {
    label: string;
    kind: ChartKind;
    categoryField: string;
    valueField: string;
    threshold?: number | string;
  },
) {
  const { t } = useDisplay();
  const {
    label,
    kind,
    categoryField,
    valueField,
    indexLabel,
    selected,
    onSelect,
    threshold: bound,
    rows: records,
  } = props;
  const missing = t("data.missing");
  if (!records.length) return <Metadata>{t("data.empty")}</Metadata>;
  const threshold = quantity(bound);
  const line = Number(threshold);
  const points = records.map(({ get, index, id }): Point => {
    const category = valueText(get(categoryField)) ?? missing;
    const raw = get(valueField);
    const value = quantityText(raw) ?? missing;
    const exact = quantity(raw);
    const magnitude =
      exact !== undefined && Number.isFinite(Number(exact))
        ? Number(exact)
        : undefined;
    return {
      category,
      value,
      magnitude,
      index,
      id,
      active: !!id && id === selected,
      above:
        threshold !== undefined &&
        exact !== undefined &&
        compareJSONNumbers(exact, threshold) >= 0,
    };
  });
  const limit =
    points.reduce(
      (max, { magnitude }) => Math.max(max, Math.abs(magnitude ?? 0)),
      0,
    ) || 1;
  const compact = kind === "sparkline";
  return (
    <figure aria-label={label} style={{ margin: 0, minWidth: 0 }}>
      <figcaption>
        {label}
        {threshold !== undefined && <Metadata> ≥ {String(bound)}</Metadata>}
      </figcaption>
      {indexLabel && (
        <Metadata>
          <code>{categoryField}</code> · <code>{valueField}</code>
        </Metadata>
      )}
      {kind !== "bar" && (
        <Trend
          points={points}
          compact={compact}
          limit={limit}
          threshold={Number.isFinite(line) ? line : undefined}
        />
      )}
      <ul
        className={
          compact && !indexLabel && !points.some((point) => point.id)
            ? "sr-only"
            : undefined
        }
        style={{
          margin: 0,
          padding: 0,
          listStyle: "none",
          display: kind === "bar" ? "block" : "flex",
          flexWrap: "wrap",
          gap: token.space.s2,
        }}
      >
        {points.map((point) => {
          const { id, category, index, value, active, above } = point;
          const content = (
            <>
              {category} · {value}
              {above && " ≥ " + String(bound)}
              {indexLabel && " · " + indexLabel + " " + index}
            </>
          );
          return (
            <li key={id ?? index}>
              {id ? (
                <ToggleButton
                  size="sm"
                  variant="ghost"
                  pressed={active}
                  onPressedChange={(pressed) => onSelect(pressed ? id : "")}
                >
                  {content}
                </ToggleButton>
              ) : (
                <Metadata>{content}</Metadata>
              )}
              {kind === "bar" && <Bar point={point} limit={limit} />}
            </li>
          );
        })}
      </ul>
    </figure>
  );
}
