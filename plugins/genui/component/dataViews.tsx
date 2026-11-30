import type { CSSProperties } from "react";
import { DataModel } from "@a2ui/web_core";
import { isJSONNumber } from "@frame/sdk/json";
import { Metadata } from "@flame/ui";
import * as token from "@flame/ui/tokens.stylex";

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
  whiteSpace: "nowrap",
  fontVariantNumeric: "tabular-nums",
};

export function DataTable({
  label,
  columns,
  rows,
  empty,
}: {
  label: string;
  columns: ReadonlyArray<{ field: string; label: string }>;
  rows: Array<Record<string, unknown>>;
  empty: string;
}) {
  return (
    <div
      role="region"
      aria-label={label}
      tabIndex={0}
      style={{ overflow: "auto", maxHeight: "24rem" }}
    >
      <table style={{ width: "100%", borderCollapse: "collapse" }}>
        <thead style={{ borderBlockEnd: `1px solid ${token.surface.divider}` }}>
          <tr>
            {columns.map(({ field, label }, i) => (
              <th key={i} scope="col" style={cell} title={field}>
                {label}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {rows.map((row, i) => {
            const data = new DataModel(row);
            return (
              <tr key={i}>
                {columns.map(({ field }, j) => (
                  <td key={j} style={cell}>
                    {valueText(data.get<unknown>(field)) ?? "—"}
                  </td>
                ))}
              </tr>
            );
          })}
        </tbody>
      </table>
      {rows.length === 0 && <Metadata>{empty}</Metadata>}
    </div>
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
