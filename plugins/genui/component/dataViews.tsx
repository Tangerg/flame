import { DataModel } from "@a2ui/web_core";
import { useState } from "react";
import { ArrowDown, ArrowUp, ArrowUpDown } from "@flame/icons/react";
import {
  compareJSONNumbers,
  ExactNumber,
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
import { useDisplay } from "./display";

type DataRow = { index: number; value: Record<string, unknown> };

export function dataRecords(rows: unknown): DataRow[] {
  const records: DataRow[] = [];
  if (Array.isArray(rows)) {
    rows.forEach((value, index) => {
      if (isJSONObject(value)) records.push({ value, index });
    });
  }
  return records;
}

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

const decimal = /^-?(?:0|[1-9]\d*)(?:\.\d+)?$/;

function isQuantity(value: unknown): boolean {
  return (
    isJSONNumber(value) || (typeof value === "string" && decimal.test(value))
  );
}

interface LinkedRows {
  label: string;
  rows: DataRow[];
  indexLabel?: string;
  keyField?: string;
  selected?: string;
  onSelect: (key: string) => void;
  filter?: string;
  empty: string;
  missing: string;
}

function matches(value: unknown, search: string): boolean {
  if (Array.isArray(value))
    return value.some((child) => matches(child, search));
  if (isJSONObject(value))
    return Object.values(value).some((child) => matches(child, search));
  return !!valueText(value)?.toLocaleLowerCase().includes(search);
}

function visibleRows({ rows, keyField, filter }: LinkedRows) {
  const keys = new Set<string>();
  const search = filter?.trim().toLocaleLowerCase();
  const records = [];
  for (const { value, index } of rows) {
    const data = new DataModel(value);
    const key = keyField ? data.get<unknown>(keyField) : undefined;
    if (keyField) {
      if (typeof key !== "string" || !key || keys.has(key)) return;
      keys.add(key);
    }
    if (!search || matches(value, search))
      records.push({
        data,
        index,
        id: typeof key === "string" ? key : undefined,
      });
  }
  return records;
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
  if (numeric && isQuantity(a) !== isQuantity(b)) return isQuantity(a) ? -1 : 1;
  const order =
    numeric && isQuantity(a)
      ? compareJSONNumbers(
          isJSONNumber(a) ? a : new ExactNumber(left),
          isJSONNumber(b) ? b : new ExactNumber(right),
        )
      : left.localeCompare(right);
  return descending ? -order : order;
}

export function DataTable(
  props: LinkedRows & {
    columns: ReadonlyArray<{
      field: string;
      label: string;
      kind?: TableColumnKind;
    }>;
  },
) {
  const { t } = useDisplay();
  const { label, columns, indexLabel, empty, missing, selected, onSelect } =
    props;
  const [sort, setSort] = useState<{ column: number; descending: boolean }>();
  const records = visibleRows(props);
  if (!records) return <Metadata>{t("data.invalidKeys")}</Metadata>;
  if (!records.length) return <Metadata>{empty}</Metadata>;
  const rows = records.map(({ data, id, index }) => ({
    id,
    index,
    values: columns.map(({ field }) => data.get<unknown>(field)),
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
                    (content === undefined || isQuantity(value))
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
  props: LinkedRows & {
    kind: ChartKind;
    categoryField: string;
    valueField: string;
    threshold?: number;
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
    threshold,
    empty,
    missing,
  } = props;
  const records = visibleRows(props);
  if (!records) return <Metadata>{t("data.invalidKeys")}</Metadata>;
  if (!records.length) return <Metadata>{empty}</Metadata>;
  const points = records.map(({ data, index, id }): Point => {
    const category = valueText(data.get<unknown>(categoryField)) ?? missing;
    const raw = data.get<unknown>(valueField);
    const value = quantityText(raw) ?? missing;
    const magnitude =
      isQuantity(raw) && Number.isFinite(Number(raw)) ? Number(raw) : undefined;
    return {
      category,
      value,
      magnitude,
      index,
      id,
      active: !!id && id === selected,
      above:
        threshold !== undefined &&
        magnitude !== undefined &&
        magnitude >= threshold,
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
        {threshold !== undefined && <Metadata> ≥ {threshold}</Metadata>}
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
          threshold={threshold}
        />
      )}
      <ul
        className={
          compact && !indexLabel && !props.keyField ? "sr-only" : undefined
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
              {above && " ≥ " + threshold}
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
