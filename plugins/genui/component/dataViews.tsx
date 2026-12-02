import type { CSSProperties } from "react";
import { DataModel } from "@a2ui/web_core";
import { isJSONNumber } from "@frame/sdk/json";
import { Metadata, ScrollRegion } from "@flame/ui";
import * as token from "@flame/ui/tokens.stylex";
import type { TableColumnKind } from "../contracts/catalog";

export function dataRecords(rows: unknown): Array<Record<string, unknown>> {
  return Array.isArray(rows)
    ? rows.filter(
        (row): row is Record<string, unknown> =>
          row !== null && typeof row === "object" && !Array.isArray(row),
      )
    : [];
}

function valueText(value: unknown): string | undefined {
  if (
    isJSONNumber(value) ||
    typeof value === "string" ||
    typeof value === "boolean"
  )
    return String(value);
}

const cell: CSSProperties = {
  padding: `${token.space.s2} ${token.space.s3}`,
  textAlign: "start",
  verticalAlign: "top",
  minWidth: "8ch",
  maxWidth: "36ch",
  whiteSpace: "pre-wrap",
  overflowWrap: "anywhere",
};
const numericCell: CSSProperties = {
  ...cell,
  textAlign: "end",
  whiteSpace: "nowrap",
  fontVariantNumeric: "tabular-nums",
};
const header: CSSProperties = {
  position: "sticky",
  insetBlockStart: 0,
  backgroundColor: token.surface.canvas,
  borderBlockEnd: `1px solid ${token.surface.divider}`,
  whiteSpace: "pre-wrap",
  zIndex: 2,
};
const pinned: CSSProperties = {
  position: "sticky",
  insetInlineStart: 0,
  backgroundColor: token.surface.canvas,
  zIndex: 1,
};
const decimal = /^-?(?:0|[1-9]\d*)(?:\.\d+)?$/;

export function DataTable({
  label,
  columns,
  rows,
  empty,
  missing,
}: {
  label: string;
  columns: ReadonlyArray<{ field: string; label: string; kind?: TableColumnKind }>;
  rows: Array<Record<string, unknown>>;
  empty: string;
  missing: string;
}) {
  if (rows.length === 0) return <Metadata>{empty}</Metadata>;

  const values = rows.map((row) => {
    const data = new DataModel(row);
    return columns.map(({ field }) => data.get<unknown>(field));
  });
  const styles = columns.map(({ kind }, index) => {
    if (kind === "rowHeader") return index === 0 ? { ...cell, ...pinned } : cell;
    const present = values.map((row) => row[index]).filter((value) => valueText(value) !== undefined);
    const numeric = (kind === "quantity" || present.length > 0) &&
      present.every((value) => isJSONNumber(value) ||
        (kind === "quantity" && typeof value === "string" && decimal.test(value)));
    return numeric ? numericCell : cell;
  });

  return (
    <ScrollRegion label={label} style={{ maxHeight: "24rem" }}>
      <table style={{ width: "100%", borderCollapse: "separate", borderSpacing: 0 }}>
        <caption className="sr-only">{label}</caption>
        <thead>
          <tr>
            {columns.map(({ label, kind }, i) => (
              <th
                key={i}
                scope="col"
                style={{ ...styles[i], ...header, zIndex: kind === "rowHeader" && i === 0 ? 3 : 2 }}
              >
                {label}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {values.map((row, i) => (
            <tr key={i}>
              {row.map((value, j) => {
                const isRowHeader = columns[j]?.kind === "rowHeader";
                const Cell = isRowHeader ? "th" : "td";
                return (
                  <Cell key={j} scope={isRowHeader ? "row" : undefined} style={styles[j]}>
                    {valueText(value) ?? (
                      <>
                        <span aria-hidden="true">—</span>
                        <span className="sr-only">{missing}</span>
                      </>
                    )}
                  </Cell>
                );
              })}
            </tr>
          ))}
        </tbody>
      </table>
    </ScrollRegion>
  );
}

export function BarChart({
  label,
  categoryField,
  valueField,
  rows,
  empty,
}: {
  label: string;
  categoryField: string;
  valueField: string;
  rows: Array<Record<string, unknown>>;
  empty: string;
}) {
  const points = rows.map((row) => {
    const data = new DataModel(row);
    const category = valueText(data.get<unknown>(categoryField)) ?? "—";
    const value = valueText(data.get<unknown>(valueField));
    const magnitude = value?.trim() ? Number(value) : NaN;
    return { category, value, magnitude };
  });
  const limit = points.reduce(
    (max, point) =>
      Number.isFinite(point.magnitude)
        ? Math.max(max, Math.abs(point.magnitude))
        : max,
    1,
  );
  return (
    <figure aria-label={label} style={{ margin: 0 }}>
      <figcaption>{label}</figcaption>
      <ul style={{ margin: 0, padding: 0, listStyle: "none" }}>
        {points.map(({ category, value, magnitude }, index) => (
          <li key={index}>
            <Metadata>
              {category} · {value ?? "—"}
            </Metadata>
            {Number.isFinite(magnitude) && (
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
                    width: `${(Math.abs(magnitude) / limit) * 50}%`,
                    ...(magnitude < 0 ? { right: "50%" } : { left: "50%" }),
                    height: "100%",
                    backgroundColor: "currentColor",
                    opacity: magnitude < 0 ? 0.45 : 0.75,
                  }}
                />
              </div>
            )}
          </li>
        ))}
      </ul>
      {points.length === 0 && <Metadata>{empty}</Metadata>}
    </figure>
  );
}
