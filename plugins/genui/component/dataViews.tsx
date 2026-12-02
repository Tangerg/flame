import { DataModel } from "@a2ui/web_core";
import { isJSONNumber } from "@frame/sdk/json";
import { ComparisonCell, ComparisonTable, Metadata } from "@flame/ui";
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

function quantityText(value: unknown): string | undefined {
  const text = valueText(value);
  return text?.trim() ? text : undefined;
}

const decimal = /^-?(?:0|[1-9]\d*)(?:\.\d+)?$/;

function isQuantity(value: unknown): boolean {
  return isJSONNumber(value) || (typeof value === "string" && decimal.test(value));
}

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
  const numericColumns = columns.map(({ kind }, index) => {
    if (kind !== undefined) return kind === "quantity";
    const present = values
      .map((row) => row[index])
      .filter((value) => valueText(value) !== undefined);
    return present.length > 0 && present.every((value) => isJSONNumber(value));
  });

  return (
    <ComparisonTable label={label} style={{ maxHeight: "24rem" }}>
      <thead>
        <tr>
          {columns.map(({ label, kind }, i) => (
            <ComparisonCell
              key={i}
              scope="col"
              numeric={numericColumns[i]}
              leading={kind === "rowHeader" && i === 0}
            >
              {label}
            </ComparisonCell>
          ))}
        </tr>
      </thead>
      <tbody>
        {values.map((row, i) => (
          <tr key={i}>
            {row.map((value, j) => {
              const kind = columns[j]?.kind;
              const rowHeader = kind === "rowHeader";
              const text = kind === "quantity" ? quantityText(value) : valueText(value);
              const numeric = numericColumns[j] && (text === undefined || isQuantity(value));
              return (
                <ComparisonCell
                  key={j}
                  scope={rowHeader ? "row" : undefined}
                  numeric={numeric}
                  leading={rowHeader && j === 0}
                >
                  {text ?? (
                    <>
                      <span aria-hidden="true">—</span>
                      <span className="sr-only">{missing}</span>
                    </>
                  )}
                </ComparisonCell>
              );
            })}
          </tr>
        ))}
      </tbody>
    </ComparisonTable>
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
    const value = quantityText(data.get<unknown>(valueField));
    const magnitude = value === undefined ? NaN : Number(value);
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
