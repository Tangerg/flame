import { scaleLinear, scaleUtc } from "d3-scale";

export interface PlotSeries {
  kind: "bar" | "line" | "point" | "area" | "range";
  label: string;
}

export interface PlotValue {
  value: number;
  end?: number;
  text: string;
  highlighted?: boolean;
}

export interface PlotRow {
  key: string;
  label: string;
  x?: number;
  values: readonly (PlotValue | undefined)[];
}

export interface PlotData<Row extends PlotRow = PlotRow> {
  rows: readonly Row[];
  series: readonly PlotSeries[];
  axis?: "category" | "number" | "time";
  threshold?: { value: number; label: string };
  band?: { from: number; to: number; label: string };
  isCompact?: boolean;
  locale?: string;
  /** Writes a value on its axis, such as an amount of money. */
  formatTick?: (value: number) => string;
}

export interface PlotTick {
  at: number;
  label: string;
}

const graphemes = new Intl.Segmenter(undefined, { granularity: "grapheme" });

/** A label's graphemes and their estimated widths in ems, before anything is laid out. */
export function* measureLabel(label: string) {
  for (const { segment, index } of graphemes.segment(label)) {
    yield {
      end: index + segment.length,
      width: /[^\x00-\xff]/u.test(segment)
        ? 1
        : /[MWmw%@]/.test(segment)
          ? 0.88
          : /[\s.,:;'!|()Iijlt]/.test(segment)
            ? 0.32
            : 0.62,
    };
  }
}

export function labelWidth(label: string) {
  let total = 0;
  for (const { width } of measureLabel(label)) {
    total += width;
  }
  return total;
}

function numericTicks(
  scale: ReturnType<typeof scaleLinear<number>>,
  count: number,
  locale?: string,
  formatTick?: (value: number) => string,
): PlotTick[] {
  const domain = scale.domain();
  const step = (domain[1]! - domain[0]!) / count;
  // D3 represents fractional steps as reciprocal powers of ten. For
  // subnormal steps that reciprocal can overflow before ticks are allocated.
  const values = step < 1e-308 ? domain : scale.ticks(count);
  const unique = [...new Set(values)];
  const magnitude = Math.max(...unique.map(Math.abs));
  const format = new Intl.NumberFormat(locale, {
    notation:
      magnitude >= 1e15 || (magnitude > 0 && magnitude < 0.001)
        ? "scientific"
        : magnitude >= 100000
          ? "compact"
          : "standard",
    maximumSignificantDigits: 6,
  });
  const labels = unique.map(
    formatTick ?? ((value) => (value === 0 ? "0" : format.format(value))),
  );
  const distinct = new Set(labels).size === labels.length;
  return unique.map((value, index) => ({
    at: scale(value),
    label: distinct ? labels[index]! : String(value),
  }));
}

/** The distance between the closest two of the ascending `values`. */
function closest(values: readonly number[]) {
  let distance = Infinity;
  for (let i = 1; i < values.length; i++) {
    distance = Math.min(distance, values[i]! - values[i - 1]!);
  }
  return distance;
}

function timeTicks(
  scale: ReturnType<typeof scaleLinear<number>>,
  times: readonly number[],
  count: number,
  font: number,
  locale?: string,
): PlotTick[] {
  const [first, last] = scale.domain() as [number, number];
  const day = 86_400_000;
  const ticks = scaleUtc([first, last], [0, 1]).ticks(count).map(Number);
  // Two daily readings are named by their days, not by the hours in between.
  const dates =
    ticks.length < 2
      ? [first, last]
      : closest(times) > closest(ticks)
        ? times
        : ticks;
  const step = closest(dates);
  const hasDate = Math.floor(first / day) !== Math.floor(last / day);
  const hasTime = step < 2 * day && dates.some((date) => date % day !== 0);
  const format = new Intl.DateTimeFormat(locale, {
    timeZone: "UTC",
    ...(hasDate && {
      month: "short",
      day: "numeric",
      year:
        new Date(first).getUTCFullYear() !== new Date(last).getUTCFullYear()
          ? "numeric"
          : undefined,
    }),
    ...(hasTime && {
      hour: "2-digit",
      minute: "2-digit",
      hourCycle: "h23",
      second: step < 60_000 ? "2-digit" : undefined,
      fractionalSecondDigits: step < 1000 ? 3 : undefined,
    }),
  });
  const labels = dates.map((date) => ({
    at: scale(date),
    label: format.format(date),
  }));
  // Labels too many or too wide for their distance leave out every other one, or more.
  // The last one stands wholly before its point, beside half of its neighbor.
  const width = Math.max(...labels.map(({ label }) => labelWidth(label)));
  const stride = Math.ceil(
    Math.max(
      labels.length / (count + 1),
      ((1.5 * width + 0.5) * font) / closest(labels.map(({ at }) => at)),
    ),
  );
  return labels.filter((_, i) => i % stride === 0);
}

/** Between a name and the plot, in ems. */
export const LABEL_GAP = 0.5;

export function plotLayout(
  {
    rows,
    series,
    axis = "category",
    threshold,
    band,
    isCompact,
    locale,
    formatTick,
  }: PlotData,
  width: number,
  font: number,
) {
  const intervals =
    axis === "category" && series.every((s) => s.kind === "range");
  const bars = series.filter((s) => s.kind === "bar" || s.kind === "range");
  const zero = series.some((s) => s.kind === "bar" || s.kind === "area");
  const values = [];
  if (zero) values.push(0);
  if (threshold) values.push(threshold.value);
  if (band) values.push(band.from, band.to);
  for (const row of rows) {
    for (const v of row.values) {
      if (v) values.push(v.value, v.end ?? v.value);
    }
  }
  let min = Math.min(...values);
  let max = Math.max(...values);
  if (min === max) {
    const delta = Math.abs(min) * 0.1 || 1;
    min -= delta;
    max += delta;
  }
  const height = isCompact
    ? 3.5 * font
    : intervals
      ? Math.max(8, Math.min(20, rows.length * 2.6 + 3)) * font
      : 14 * font;
  const nice = intervals ? 6 : 4;
  const names = intervals
    ? rows.map((row) => row.label)
    : numericTicks(
        scaleLinear().domain([min, max]).nice(nice),
        3,
        locale,
        formatTick,
      ).map((tick) => tick.label);
  const labelPadding = intervals ? 2 * LABEL_GAP : LABEL_GAP;
  const left = isCompact
    ? 6
    : Math.min(
        width * 0.32,
        (Math.max(...names.map(labelWidth)) + labelPadding) * font,
      );
  const right = Math.max(left + 1, width - (isCompact ? 6 : 0));
  const count = Math.max(2, Math.floor((right - left) / (font * 6)));
  // Exact labels make a recorded zero distinguishable from a gap. Keep
  // the entire set or none, so density never singles out a subset of bars.
  const columnWidth = (right - left) / rows.length / font;
  const barLabels =
    !isCompact &&
    axis === "category" &&
    !threshold &&
    !band &&
    series.length === 1 &&
    series[0]!.kind === "bar" &&
    columnWidth >= 4 &&
    rows.every(
      ({ values }) => labelWidth(values[0]?.text ?? "—") + 1 <= columnWidth,
    );
  const top = isCompact ? 6 : (barLabels ? 1.75 : 1) * font;
  const bottom =
    height - (isCompact ? 6 : (barLabels && min < 0 ? 3.5 : 2) * font);
  const span = intervals ? bottom - top : right - left;
  const start = intervals ? top : left;
  const y = scaleLinear(
    [min, max],
    intervals ? [left, right] : [bottom, top],
  ).nice(nice);
  const positions = rows.map((row, i) => (axis === "category" ? i : row.x!));
  const first = Math.min(...positions);
  const last = Math.max(...positions);
  const pad = bars.length
    ? span / (2 * rows.length)
    : Math.min(span / 2, font * 0.5);
  const x = scaleLinear([first, last], [start + pad, start + span - pad]);
  const centers = positions.map((position) => x(position));
  let step = span / rows.length;
  for (let i = 1; i < centers.length; i++) {
    const distance = centers[i]! - centers[i - 1]!;
    if (distance > 0) step = Math.min(step, distance);
  }
  const group = Math.min(step * 0.76, font * 3);
  const slot = group / Math.max(1, bars.length);
  const labels: PlotTick[] = [];
  if (axis === "category") {
    const stride = barLabels
      ? 1
      : Math.max(
          1,
          Math.ceil(rows.length / (intervals ? span / (font * 1.6) : count)),
        );
    for (let i = 0; i < rows.length; i += stride) {
      labels.push({ at: centers[i]!, label: rows[i]!.label });
    }
  } else if (first === last) {
    labels.push({ at: x(first), label: rows[0]!.label });
  } else if (axis === "time") {
    labels.push(...timeTicks(x, positions, count, font, locale));
  } else {
    labels.push(...numericTicks(x, count, locale));
  }
  return {
    width,
    height,
    top,
    bottom,
    left,
    right,
    intervals,
    labelCapacity: left / font - labelPadding + 0.01,
    y: (value: number): number => y(value),
    centers,
    step,
    slot,
    group,
    bars,
    barLabels,
    labels,
    ticks: numericTicks(
      y,
      intervals ? Math.max(3, count) : 3,
      locale,
      formatTick,
    ),
  };
}
