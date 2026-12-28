import { useState } from "react";
import {
  Button,
  Form,
  FormActions,
  MetricTrend,
  NumberMatrix,
  Plot,
  useNumberMatrix,
  type PlotRow,
} from "@flame/ui";
import { foundationMessages } from "./foundationMessages";
import { foundationViews as views } from "./foundationVariants";
import type { LabExampleProps } from "./story";

const trips = [
  { passengers: 124, bikes: 24 },
  { passengers: 190, bikes: 20 },
  { passengers: 172, bikes: 0 },
  { passengers: 84, bikes: 7 },
  { passengers: 143, bikes: 21 },
  { passengers: 252, bikes: 36 },
  { passengers: 210, bikes: 43 },
];
type Measure = keyof (typeof trips)[number] | "luggage";

function dateFormat(locale: string) {
  return new Intl.DateTimeFormat(locale, { month: "short", day: "numeric", timeZone: "UTC" });
}

function dates(locale: string) {
  const date = dateFormat(locale);
  return trips.map((_, index) => {
    const x = Date.UTC(2026, 4, 4 + index);
    return { key: String(x), x, label: date.format(x) };
  });
}

export function NumberMatrixExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [saved, setSaved] = useState(false);
  const named = variant !== views.unnamed.id;
  const wide = variant === views.scrolling.id;
  const days = dates(locale);
  const matrix = useNumberMatrix(
    wide
      ? {
          rows: [copy.passengers, copy.bikes, copy.luggage],
          columns: days.map(({ label }, index) => ({
            name: label,
            values: [trips[index]!.passengers, trips[index]!.bikes, null],
          })),
        }
      : {
          rows: days.slice(0, 4).map(({ label }, index) => (named || index !== 2 ? label : "")),
          columns: [
            { name: copy.passengers, values: trips.slice(0, 4).map((trip) => trip.passengers) },
            { name: named ? copy.bikes : "", values: [24, null, 0, 7] },
          ],
        },
  );
  const readOnly = variant === views.readOnly.id;
  return (
    <Form
      onChange={() => setSaved(false)}
      onSubmit={(event) => {
        event.preventDefault();
        const data = matrix.read();
        setSaved(!!data);
        if (!data) return observe("validation");
        const values = data.columns.flatMap((column) => column.values);
        observe("submit.blanks", values.filter((value) => value === null).length);
        observe("submit.zeros", values.filter((value) => value === 0).length);
      }}
    >
      <NumberMatrix
        field={matrix}
        label={copy.ferryMeasures}
        labels={{
          corner: wide ? copy.matrixMeasure : copy.editDay,
          column: (n) => copy.matrixColumn.replace("{n}", String(n)),
          row: (n) => copy.matrixRow.replace("{n}", String(n)),
          invalid: copy.matrixError,
        }}
        maxLength={{ column: 48, row: 48 }}
        readOnly={readOnly}
      />
      {!readOnly && (
        <FormActions
          label={copy.formActions}
          feedback={saved && <span role="status">{copy.saved}</span>}
        >
          <Button type="submit" variant="primary">
            {copy.saveText}
          </Button>
        </FormActions>
      )}
    </Form>
  );
}

export function MetricTrendExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [value, setValue] = useState<Measure>("passengers");
  const days = dates(locale).slice(0, variant === views.singlePoint.id ? 1 : trips.length);
  const [key, setKey] = useState(variant === views.pinnedPoint.id ? days[2]?.key : undefined);
  const rows = days.map((day, i) => {
    const trip = trips[i]!;
    const count = value === "luggage" ? undefined : trip[value];
    return {
      ...day,
      trip,
      values: [count === undefined ? undefined : { value: count, text: String(count) }],
    };
  });
  const measures = ["passengers", "bikes", "luggage"] as const;
  return (
    <MetricTrend
      label={copy.ferryTraffic}
      labels={{
        metrics: copy.ferryMeasures,
        plot: copy[value],
        missing: copy.noReading,
        navigate: copy.readPoints,
        clear: copy.showAllDates,
      }}
      plot={{ rows, series: [{ kind: "bar", label: copy[value] }], axis: "time", locale }}
      value={value}
      onValueChange={(next) => {
        setValue(next);
        observe("metric", next);
      }}
      selectedKey={key}
      onSelectionChange={(next) => {
        setKey(next ?? undefined);
        observe("date", next ?? "all");
      }}
      readout={(row) => ({
        summary: row?.label ?? dateFormat(locale).formatRange(rows[0]!.x, rows.at(-1)!.x),
        metrics: measures.map((field) => ({
          value: field,
          label: copy[field],
          disabled: field === "luggage",
          figure:
            field === "luggage"
              ? undefined
              : (row?.trip[field] ?? rows.reduce((sum, point) => sum + point.trip[field], 0)),
        })),
      })}
    />
  );
}

export function PlotExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [key, setKey] = useState<string>();
  const intervals = variant === views.intervals.id;
  const compact = variant === views.compact.id;
  const east = [11, 14, 15, undefined, 20, 14, 17];
  const west = [16, 18, 13, undefined, 9, 17, 21];
  const rows = dates(locale).map((date, i): PlotRow => {
    if (intervals) {
      const low = [12, 11, 13, 9, 14, 10, 15][i]!;
      const high = [16, 20, 18, 15, 22, 14, 19][i]!;
      return { ...date, values: [{ value: low, end: high, text: low + "–" + high }] };
    }
    const counts = compact ? [east[i]] : [east[i], west[i]];
    return {
      ...date,
      values: counts.map((value) =>
        value === undefined ? undefined : { value, text: String(value) },
      ),
    };
  });
  return (
    <Plot
      label={intervals ? copy.crossingTimes : copy.ferryStops}
      labels={{
        missing: copy.noReading,
        preview: copy.previewValue,
        selected: copy.selectionValue,
        navigate: copy.readPoints,
      }}
      rows={rows}
      series={
        intervals
          ? [{ kind: "range", label: copy.travelMinutes }]
          : compact
            ? [{ kind: "area", label: copy.eastChannel }]
            : [
                { kind: "line", label: copy.eastChannel },
                { kind: "line", label: copy.westChannel },
              ]
      }
      axis={intervals ? "category" : "time"}
      isCompact={compact}
      locale={locale}
      selectedKey={key}
      onSelectionChange={(next) => {
        setKey(next ?? undefined);
        observe("select", next ?? "none");
      }}
    />
  );
}
