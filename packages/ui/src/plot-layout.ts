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

export interface PlotData {
  rows: readonly PlotRow[];
  series: readonly PlotSeries[];
  axis?: "category" | "number" | "time";
  threshold?: { value: number; label: string };
  band?: { from: number; to: number; label: string };
  isCompact?: boolean;
  locale?: string;
}

type Tick = { at: number; label: string };

function numericTicks(
  scale: ReturnType<typeof scaleLinear<number>>,
  count: number,
  locale?: string,
): Tick[] {
  const domain = scale.domain();
  const step = (domain[1]! - domain[0]!) / count;
  // D3 represents fractional steps as reciprocal powers of ten. For
  // subnormal steps that reciprocal can overflow before ticks are allocated.
  const values = step < 1e-308 ? domain : scale.ticks(count);
  const unique = [...new Set(values)];
  const magnitude = Math.max(...unique.map(Math.abs));
  const format = new Intl.NumberFormat(locale, {
    notation:
      magnitude >= 100000 || (magnitude > 0 && magnitude < 0.001)
        ? "scientific"
        : "standard",
    maximumSignificantDigits: 6,
  });
  const labels = unique.map((value) =>
    value === 0 ? "0" : format.format(value),
  );
  const distinct = new Set(labels).size === labels.length;
  return unique.map((value, index) => ({
    at: scale(value),
    label: distinct ? labels[index]! : String(value),
  }));
}

function timeTicks(
  first: number,
  last: number,
  start: number,
  end: number,
  count: number,
  locale?: string,
): Tick[] {
  const scale = scaleUtc([first, last], [start, end]);
  const duration = last - first;
  const day = 86_400_000;
  const format = new Intl.DateTimeFormat(locale, {
    timeZone: "UTC",
    ...(Math.floor(first / day) !== Math.floor(last / day)
      ? {
          month: "short",
          day: "numeric",
          year:
            new Date(first).getUTCFullYear() !== new Date(last).getUTCFullYear()
              ? "numeric"
              : undefined,
        }
      : {}),
    ...(duration < day * count
      ? {
          hour: "2-digit",
          minute: "2-digit",
          hourCycle: "h23",
          second: duration < 60000 * count ? "2-digit" : undefined,
          fractionalSecondDigits: duration < 1000 * count ? 3 : undefined,
        }
      : {}),
  });
  const ticks = scale.ticks(count);
  const dates = ticks.length >= 2 ? ticks : scale.domain();
  return dates.map((date) => ({ at: scale(date), label: format.format(date) }));
}

export function plotLayout(
  {
    rows,
    series,
    axis = "category",
    threshold,
    band,
    isCompact,
    locale,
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
  for (const row of rows)
    for (const v of row.values) {
      if (v) values.push(v.value, v.end ?? v.value);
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
  const left = isCompact
    ? 6
    : Math.min(width * 0.32, (intervals ? 7 : 5.5) * font);
  const right = Math.max(left + 1, width - (isCompact ? 6 : font));
  const top = isCompact ? 6 : font;
  const bottom = height - (isCompact ? 6 : 2 * font);
  const span = intervals ? bottom - top : right - left;
  const start = intervals ? top : left;
  const count = Math.max(
    2,
    Math.floor((right - left) / (font * (axis === "time" ? 10 : 6))),
  );
  const y = scaleLinear(
    [min, max],
    intervals ? [left, right] : [bottom, top],
  ).nice(intervals ? 6 : 4);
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
  const labels: Tick[] = [];
  if (axis === "category") {
    const stride = Math.max(
      1,
      Math.ceil(rows.length / (intervals ? span / (font * 1.6) : count)),
    );
    for (let i = 0; i < rows.length; i += stride) {
      labels.push({ at: centers[i]!, label: rows[i]!.label });
    }
  } else if (first === last) {
    labels.push({ at: x(first), label: rows[0]!.label });
  } else if (axis === "time") {
    labels.push(...timeTicks(first, last, x(first), x(last), count, locale));
  } else labels.push(...numericTicks(x, count, locale));
  return {
    width,
    height,
    top,
    bottom,
    left,
    right,
    intervals,
    y,
    centers,
    slot,
    group,
    bars,
    labels,
    ticks: numericTicks(y, intervals ? Math.max(3, count) : 4, locale),
  };
}
