import { equalJSON } from "@frame/sdk/json";
import { z } from "zod3";
import {
  Disclosure,
  Metadata,
  Plot,
  type PlotRow,
  type PlotSeries,
} from "@flame/ui";
import { limits } from "../contracts/capacity";
import { compareQuantities, quantity } from "../contracts/quantities";
import { valueText } from "../contracts/records";
import { DataTable, EmptyRows, type RowView } from "./dataViews";
import { useDisplay, usePreference } from "./display";
import { readingText } from "./readings";

const instant = z.union([
  z.string().date(),
  z.string().datetime({ offset: true }),
]);

function magnitude(value: unknown) {
  const exact = quantity(value);
  const n = Number(exact);
  if (
    !Number.isFinite(n) ||
    Math.abs(n) > Number.MAX_VALUE / 4 ||
    (n === 0 && !compareQuantities(exact, 0, "eq"))
  ) {
    return;
  }
  return n;
}

type Axis = "category" | "number" | "time";

type Series = PlotSeries & { field: string; endField?: string };

function position(axis: Axis, value: unknown) {
  if (axis === "number") return magnitude(value);
  if (axis === "time") {
    const date = instant.safeParse(value);
    if (date.success) return Date.parse(date.data);
  }
}

function plotRows(
  records: RowView["rows"],
  {
    xField,
    axis,
    series,
    referenceX,
    threshold,
  }: {
    xField: string;
    axis: Axis;
    series: readonly Series[];
    referenceX?: string | number;
    threshold?: unknown;
  },
  missing: string,
  textOf: (value: unknown) => string,
) {
  let invalid = false;
  let hasValue = false;
  /** The records that stand at `referenceX`. */
  const references: string[] = [];
  const rows = records.map(({ get, id, index }): PlotRow => {
    const raw = get(xField);
    const key = id ?? String(index);
    if (referenceX !== undefined && equalJSON(raw, referenceX)) {
      references.push(key);
    }
    const x = position(axis, raw);
    if (axis !== "category" && !Number.isFinite(x)) invalid = true;
    const values = series.map(({ field, endField }) => {
      const first = get(field);
      const last = endField ? get(endField) : undefined;
      const value = magnitude(first);
      const end = magnitude(last);
      if (value === undefined || (endField && end === undefined)) return;
      if (endField && compareQuantities(first, last, "gt")) invalid = true;
      hasValue = true;
      return {
        value,
        end,
        highlighted:
          threshold !== undefined && compareQuantities(first, threshold, "gte"),
        text: endField ? textOf(first) + " – " + textOf(last) : textOf(first),
      };
    });
    return { key, label: valueText(raw) ?? missing, x, values };
  });
  if (!invalid && axis !== "category") rows.sort((a, b) => a.x! - b.x!);
  return { rows, references, invalid, hasValue };
}

export function RecordPlot({
  label,
  xField,
  xLabel,
  tableLabel,
  referenceX,
  series,
  axis = "category",
  threshold,
  band,
  compact,
  ...view
}: RowView & {
  label: string;
  xField: string;
  xLabel?: string;
  tableLabel?: string;
  referenceX?: string | number;
  series: readonly Series[];
  axis?: Axis;
  threshold?: unknown;
  band?: { from: unknown; to: unknown; label: string };
  compact?: boolean;
}) {
  const { t, locale } = useDisplay();
  const [expanded, change] = usePreference(view.context, "expanded", false);
  const missing = t("data.missing");
  const pointLabel = (value: unknown) => readingText(value, locale) ?? missing;
  const { onSelect } = view;
  if (!view.rows.length) return <EmptyRows label={label} />;
  if (view.rows.length * series.length > limits.jsonNodes) {
    return <Metadata>{t("plot.capacity")}</Metadata>;
  }
  const rule = magnitude(threshold);
  const from = magnitude(band?.from);
  const to = magnitude(band?.to);
  const points = plotRows(
    view.rows,
    {
      xField,
      axis,
      series,
      referenceX,
      threshold: rule === undefined ? undefined : threshold,
    },
    missing,
    pointLabel,
  );
  const { rows, references, hasValue } = points;
  const invalid =
    points.invalid ||
    (threshold !== undefined && rule === undefined) ||
    (band !== undefined &&
      (from === undefined ||
        to === undefined ||
        compareQuantities(band.from, band.to, "gt")));
  const columns = [
    {
      field: xField,
      label: xLabel?.trim() || xField,
      isRowHeader: true,
      numeric: axis === "number",
    },
    ...series.flatMap(({ field, label, endField }) => [
      {
        field,
        label: endField ? label + " · " + field : label,
        numeric: true,
      },
      ...(endField
        ? [
            {
              field: endField,
              label: label + " · " + endField,
              numeric: true,
            },
          ]
        : []),
    ]),
  ];
  const title = tableLabel?.trim();
  const table = (
    <DataTable {...view} label={title || label} columns={columns} />
  );
  const reference =
    references.length === 1
      ? { key: references[0]!, label: t("plot.reference") }
      : undefined;
  return (
    <>
      {invalid || !hasValue ? (
        <Metadata>
          {label} · {t(invalid ? "plot.invalid" : "plot.noMeasures")}
        </Metadata>
      ) : (
        <Plot
          label={label}
          labels={{
            missing,
            preview: t("plot.preview"),
            selected: t("plot.selected"),
            navigate: t("plot.navigate"),
          }}
          rows={rows}
          series={series}
          axis={axis}
          isCompact={compact}
          locale={locale}
          {...(reference
            ? { reference }
            : {
                selectedKey: view.selected,
                onSelectionChange:
                  onSelect && ((key: string | null) => onSelect(key ?? "")),
              })}
          threshold={
            rule !== undefined
              ? { value: rule, label: pointLabel(threshold) }
              : undefined
          }
          band={
            band && from !== undefined && to !== undefined
              ? {
                  from,
                  to,
                  label:
                    band.label +
                    " · " +
                    pointLabel(band.from) +
                    " – " +
                    pointLabel(band.to),
                }
              : undefined
          }
        />
      )}
      {!invalid && hasValue && referenceX !== undefined && !reference && (
        <Metadata>{t("plot.unmatched")}</Metadata>
      )}
      {invalid || !hasValue || title ? (
        table
      ) : (
        <Disclosure
          summary={t("plot.data")}
          open={expanded}
          onOpenChange={change}
        >
          {table}
        </Disclosure>
      )}
    </>
  );
}
