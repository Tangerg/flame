import { area, line } from "d3-shape";
import * as stylex from "@stylexjs/stylex";
import {
  useEffect,
  useEffectEvent,
  useId,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type MouseEvent,
} from "react";
import { readingMotion } from "./reading-motion.stylex";
import { useFontSize } from "./font-scale";
import {
  color,
  fontSize,
  radius,
  space,
  surface,
  weight,
} from "./tokens.stylex";
import {
  LABEL_GAP,
  measureLabel,
  plotLayout,
  type PlotData,
  type PlotRow,
} from "./plot-layout";

const inks = [
  color.accentSoftForeground,
  color.successSoftForeground,
  color.warningSoftForeground,
  color.dangerSoftForeground,
  color.foreground,
];
const patterns = ["", "6 3", "2 3", "8 3 2 3", "10 3"];

const styles = stylex.create({
  root: {
    margin: 0,
    minWidth: 0,
    fontVariantNumeric: "tabular-nums",
    overflowWrap: "anywhere",
  },
  title: { fontWeight: weight.medium, marginBlockEnd: space.s1 },
  selected: { color: color.foreground, fontWeight: weight.medium },
  key: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "baseline",
    columnGap: space.s3,
    rowGap: space.s1,
    fontSize: fontSize.uiXs,
    color: color.foregroundSoft,
  },
  marker: {
    display: "inline-block",
    verticalAlign: "middle",
    marginInlineEnd: space.s1,
  },
  canvas: {
    display: "block",
    width: "100%",
    overflow: "visible",
    touchAction: "pan-y",
    // Browsers outline a focused SVG after a click as well.
    outline: { default: "none", ":focus-visible": "var(--focus-ring)" },
    outlineOffset: space.s1,
    borderRadius: radius.xs,
  },
  selectable: { cursor: "pointer" },
  scrub: { touchAction: "pan-y pinch-zoom", cursor: "ew-resize" },
});

interface PlotLabels {
  missing: string;
  navigate: string;
}

export type PlotProps = PlotData & {
  label: string;
  selectedKey?: string;
  onSelectionChange?: (key: string | null) => void;
} & (
    | {
        isBare?: false;
        labels: PlotLabels & { preview: string; selected: string };
        onPreviewChange?: undefined;
      }
    | {
        /** Shows only the plot. What surrounds it names it and reads out the previewed row. */
        isBare: true;
        labels: PlotLabels;
        onPreviewChange: (key: string | null) => void;
      }
  );

type Layout = ReturnType<typeof plotLayout>;

function shorten(label: string, capacity: number) {
  let length = 0;
  let fits = 0;
  for (const { end, width } of measureLabel(label)) {
    length += width;
    if (length <= capacity - 1) fits = end;
    if (length > capacity) return label.slice(0, fits) + "…";
  }
  return label;
}

/** Rounded where the value is, square on the baseline it grows from. */
function barPath(x: number, base: number, end: number, breadth: number) {
  const corner = Math.min(4, breadth / 2, Math.abs(base - end));
  const turn = end < base ? corner : -corner;
  const right = x + breadth;
  return `M${x},${base}V${end + turn}Q${x},${end} ${x + corner},${end}H${right - corner}Q${right},${end} ${right},${end + turn}V${base}Z`;
}

function Axes({ layout: l, font }: { layout: Layout; font: number }) {
  const { intervals, left, right, top, bottom } = l;
  const xTicks = intervals ? l.ticks : l.labels;
  const yTicks = intervals ? l.labels : l.ticks;
  return (
    <g fontSize={font} fill={color.foregroundSoft} aria-hidden="true">
      {l.ticks.map(({ at }, i) => (
        <line
          key={i}
          stroke={surface.separator}
          x1={intervals ? at : left}
          x2={intervals ? at : right}
          y1={intervals ? top : at}
          y2={intervals ? bottom : at}
        />
      ))}
      {yTicks.map(({ at, label }, i) => (
        <text
          key={i}
          x={left - LABEL_GAP * font}
          y={at}
          textAnchor="end"
          dy="0.32em"
        >
          <title>{label}</title>
          {shorten(label, left / font - LABEL_GAP + 0.01)}
        </text>
      ))}
      {xTicks.map(({ at, label }, i) => {
        // Bound every label by the midpoints to its neighbors, including
        // irregular time ticks and a single centered observation.
        const previous = xTicks[i - 1];
        const next = xTicks[i + 1];
        // Only the row of labels itself is this low, so the outer two may use its whole width.
        const before = previous ? (at - previous.at) / 2 : at;
        const after = next ? (next.at - at) / 2 : l.width - at;
        const anchor =
          before < after / 2 ? "start" : after < before / 2 ? "end" : "middle";
        const width =
          anchor === "middle"
            ? 2 * Math.min(before, after)
            : Math.max(before, after);
        return (
          <text key={i} x={at} y={bottom + font * 1.45} textAnchor={anchor}>
            <title>{label}</title>
            {shorten(label, width / font - 0.4)}
          </text>
        );
      })}
    </g>
  );
}

function Marks({ data, layout: l }: { data: PlotData; layout: Layout }) {
  const { rows, series, band, threshold } = data;
  const { y, intervals, left, right, top, bottom, centers } = l;
  return (
    <g aria-hidden="true">
      {band && (
        <rect
          x={intervals ? y(band.from) : left}
          y={intervals ? top : y(band.to)}
          width={intervals ? y(band.to) - y(band.from) : right - left}
          height={intervals ? bottom - top : y(band.from) - y(band.to)}
          fill={color.accentSoftForeground}
          fillOpacity={0.11}
        />
      )}
      {threshold && (
        <line
          x1={intervals ? y(threshold.value) : left}
          x2={intervals ? y(threshold.value) : right}
          y1={intervals ? top : y(threshold.value)}
          y2={intervals ? bottom : y(threshold.value)}
          stroke={color.warningSoftForeground}
          strokeWidth={1.5}
          strokeDasharray="5 4"
        />
      )}
      {series.map((s, j) => {
        if (s.kind !== "line" && s.kind !== "area") return null;
        const defined = (row: PlotRow) => row.values[j] !== undefined;
        const x = (_: PlotRow, i: number) => centers[i]!;
        const value = (row: PlotRow) => y(row.values[j]!.value);
        const ink = inks[j % inks.length];
        return (
          <g key={j}>
            {s.kind === "area" && (
              <path
                fill={ink}
                fillOpacity={0.13}
                d={
                  area<PlotRow>().defined(defined).x(x).y0(y(0)).y1(value)(
                    rows,
                  ) ?? undefined
                }
              />
            )}
            <path
              d={
                line<PlotRow>().defined(defined).x(x).y(value)(rows) ??
                undefined
              }
              fill="none"
              stroke={ink}
              strokeWidth={2}
              strokeLinejoin="round"
              strokeDasharray={patterns[j % patterns.length] || undefined}
            />
          </g>
        );
      })}
    </g>
  );
}

function Datum({
  rows,
  i,
  layout: l,
  font,
  series,
  active,
  selected,
  recedes,
}: {
  rows: readonly PlotRow[];
  i: number;
  layout: Layout;
  font: number;
  series: PlotData["series"];
  active: boolean;
  selected: boolean;
  /** Another row is selected. */
  recedes: boolean;
}) {
  const { intervals, y, centers, slot, group, step } = l;
  const row = rows[i]!;
  const at = centers[i]!;
  return (
    <>
      {(active || selected) &&
        (l.bars.length > 0 ? (
          <rect
            x={intervals ? l.left : at - step / 2}
            y={intervals ? at - step / 2 : l.top}
            width={intervals ? l.right - l.left : step}
            height={intervals ? step : l.bottom - l.top}
            rx={2}
            fill={surface.hover}
          />
        ) : (
          <line
            x1={at}
            x2={at}
            y1={l.top}
            y2={l.bottom}
            stroke={color.foreground}
            strokeOpacity={selected ? 0.55 : 0.3}
            strokeDasharray={selected ? undefined : "3 3"}
          />
        ))}
      {series.map((s, j) => {
        const v = row.values[j];
        if (!v) return null;
        const ink = inks[j % inks.length];
        const p = y(v.value);
        if (s.kind === "bar" || s.kind === "range") {
          const q = y(v.end ?? 0);
          const pos = at - group / 2 + slot * (l.bars.indexOf(s) + 0.06);
          const size = Math.max(1, Math.abs(p - q));
          const breadth = Math.max(1, slot * 0.88);
          const paint = {
            ...stylex.props(readingMotion.sample),
            fill: ink,
            fillOpacity: selected || active ? 1 : recedes ? 0.4 : 0.85,
            stroke: v.highlighted ? color.warningSoftForeground : "none",
            strokeWidth: 1.5,
          };
          if (s.kind === "bar")
            return (
              <path
                key={j}
                d={barPath(pos, q, p > q ? q + size : q - size, breadth)}
                {...paint}
              />
            );
          const start = Math.min(p, q);
          return (
            <rect
              key={j}
              x={intervals ? start : pos}
              y={intervals ? pos : start}
              width={intervals ? size : breadth}
              height={intervals ? breadth : size}
              rx={Math.min(4, breadth / 2, size / 2)}
              {...paint}
            />
          );
        }
        const marked = s.kind === "point" || v.highlighted;
        // Dots on every reading of a dense line would hide it. One without neighbors has no line.
        const seen =
          step >= font || (!rows[i - 1]?.values[j] && !rows[i + 1]?.values[j]);
        if (!active && !selected && !marked && !seen) return null;
        return (
          <circle
            key={j}
            {...stylex.props(readingMotion.sample)}
            cx={at}
            cy={p}
            r={active || selected ? 4.5 : marked ? 3.5 : 2}
            fill={ink}
            stroke={
              selected
                ? color.foreground
                : v.highlighted
                  ? color.warningSoftForeground
                  : active
                    ? surface.canvas
                    : "none"
            }
            strokeWidth={2}
          />
        );
      })}
    </>
  );
}

export function Plot(props: PlotProps) {
  const {
    rows,
    series,
    label,
    labels,
    axis,
    band,
    threshold,
    isCompact,
    locale,
    formatTick,
    selectedKey,
    onSelectionChange,
    onPreviewChange,
  } = props;
  const id = useId();
  const canvas = useRef<SVGSVGElement>(null);
  const [width, setWidth] = useState(0);
  const font = useFontSize() - 2;
  useLayoutEffect(() => {
    const target = canvas.current!;
    const observer = new ResizeObserver(([entry]) => {
      if (entry) setWidth(entry.contentRect.width);
    });
    observer.observe(target);
    return () => observer.disconnect();
  }, []);
  const layout = useMemo(
    () =>
      plotLayout(
        { rows, series, axis, band, threshold, isCompact, locale, formatTick },
        width,
        font,
      ),
    [
      rows,
      series,
      axis,
      band,
      threshold,
      isCompact,
      locale,
      formatTick,
      width,
      font,
    ],
  );
  const [cursor, setCursor] = useState<string>();
  // A click leaves the cursor where the arrow keys will continue, which is not a preview yet.
  const [keyboard, setKeyboard] = useState(false);
  const [hover, setHover] = useState<string>();
  const current = rows.findIndex((row) => row.key === cursor);
  const selected = rows.findIndex((row) => row.key === selectedKey);
  const focused = current >= 0 ? current : Math.max(0, selected);
  const preview =
    rows.find((row) => row.key === hover) ??
    (keyboard && cursor !== undefined ? rows[focused] : undefined);
  const publishPreview = useEffectEvent((key: string | null) =>
    onPreviewChange?.(key),
  );
  const previewKey = preview?.key ?? null;
  useEffect(() => publishPreview(previewKey), [previewKey]);
  const chosen = rows[selected];
  const active = preview ?? chosen;
  const readout = active ?? (isCompact ? rows.at(-1) : undefined);
  const scrub =
    !!onSelectionChange &&
    (axis === "number" || axis === "time") &&
    !layout.intervals;
  const press = useRef<{ id: number; x: number; dragged: boolean } | undefined>(
    undefined,
  );
  function selectable(row: PlotRow) {
    return !scrub || row.values.some((value) => value !== undefined);
  }
  function select(row: PlotRow) {
    if (selectable(row))
      onSelectionChange?.(row.key === selectedKey ? null : row.key);
  }
  function nearest(event: MouseEvent<SVGSVGElement>, skipGaps = false) {
    const bounds = event.currentTarget.getBoundingClientRect();
    const x = event.clientX - bounds.left;
    const y = event.clientY - bounds.top;
    let best = -1;
    let distance = Infinity;
    let cross = Infinity;
    layout.centers.forEach((center, i) => {
      const d = Math.abs(center - (layout.intervals ? y : x));
      if (d > distance) return;
      let dy = Infinity;
      for (const v of rows[i]!.values)
        if (v)
          dy = Math.min(
            dy,
            Math.abs(layout.y(v.value) - (layout.intervals ? x : y)),
          );
      if (skipGaps && !Number.isFinite(dy)) return;
      if (d < distance || dy < cross) {
        distance = d;
        cross = dy;
        best = i;
      }
    });
    return rows[best];
  }
  return (
    <figure {...stylex.props(styles.root)} data-slot="plot">
      {!props.isBare && (
        <figcaption {...stylex.props(styles.title)}>{label}</figcaption>
      )}
      <svg
        ref={canvas}
        role="listbox"
        aria-label={label}
        aria-readonly={!onSelectionChange}
        aria-orientation={layout.intervals ? "vertical" : "horizontal"}
        aria-description={onSelectionChange ? labels.navigate : undefined}
        aria-activedescendant={
          cursor !== undefined ? id + "-" + focused : undefined
        }
        tabIndex={0}
        height={layout.height}
        {...stylex.props(
          styles.canvas,
          !!onSelectionChange && styles.selectable,
          scrub && styles.scrub,
        )}
        onPointerDown={(event) => {
          if (!event.isPrimary || event.button !== 0) return;
          setKeyboard(false);
          press.current = undefined;
          if (!scrub) return;
          press.current = {
            id: event.pointerId,
            x: event.clientX,
            dragged: false,
          };
          event.currentTarget.setPointerCapture(event.pointerId);
        }}
        onPointerMove={(event) => {
          const drag = press.current;
          if (
            scrub &&
            drag?.id === event.pointerId &&
            event.currentTarget.hasPointerCapture(event.pointerId)
          ) {
            if (!drag.dragged && Math.abs(event.clientX - drag.x) < 4) return;
            drag.dragged = true;
            setHover(undefined);
            const row = nearest(event, true);
            if (row) {
              setCursor(row.key);
              if (row.key !== selectedKey) onSelectionChange?.(row.key);
            }
          } else if (event.pointerType !== "touch")
            setHover(nearest(event)?.key);
        }}
        onPointerLeave={() => setHover(undefined)}
        onPointerCancel={() => {
          press.current = undefined;
          setHover(undefined);
        }}
        onFocus={(event) => {
          setCursor(rows[focused]?.key);
          setKeyboard(event.currentTarget.matches(":focus-visible"));
        }}
        onBlur={() => setCursor(undefined)}
        onClick={(event) => {
          // The click synthesized after a scrub must not toggle the final sample off.
          if (event.detail !== 0 && press.current?.dragged) {
            press.current = undefined;
            return;
          }
          const row = event.detail === 0 ? rows[focused] : nearest(event);
          if (row) {
            setHover(undefined);
            setCursor(row.key);
            select(row);
          }
        }}
        onKeyDown={(event) => {
          let next = focused;
          switch (event.key) {
            case "Home":
              next = 0;
              break;
            case "End":
              next = rows.length - 1;
              break;
            case "ArrowLeft":
            case "ArrowUp":
              next--;
              break;
            case "ArrowRight":
            case "ArrowDown":
              next++;
              break;
            case "Enter":
            case " ":
              if (!event.repeat && rows[focused]) select(rows[focused]);
              break;
            default:
              return;
          }
          event.preventDefault();
          setHover(undefined);
          setKeyboard(true);
          setCursor(rows[Math.min(rows.length - 1, Math.max(0, next))]?.key);
        }}
      >
        {width > 0 && (
          <>
            {!isCompact && <Axes layout={layout} font={font} />}
            <Marks layout={layout} data={props} />
            {rows.map((row, i) => (
              <g
                key={row.key}
                id={id + "-" + i}
                role="option"
                aria-selected={i === selected}
                aria-disabled={!selectable(row) || undefined}
                aria-label={[
                  row.label,
                  ...series.map((s, j) => {
                    const value = row.values[j];
                    const rule =
                      value?.highlighted && threshold
                        ? " ≥ " + threshold.label
                        : "";
                    return (
                      s.label + " " + (value?.text ?? labels.missing) + rule
                    );
                  }),
                ].join(", ")}
              >
                <Datum
                  rows={rows}
                  i={i}
                  layout={layout}
                  font={font}
                  series={series}
                  selected={i === selected}
                  active={row === active}
                  recedes={!!chosen && i !== selected}
                />
              </g>
            ))}
          </>
        )}
      </svg>
      {!props.isBare && (
        <div {...stylex.props(styles.key)} data-copyable="">
          {chosen && (
            <span {...stylex.props(styles.selected)}>
              {props.labels.selected} · <bdi>{chosen.label}</bdi>
            </span>
          )}
          {readout && readout !== chosen && (
            <strong>
              {preview && onSelectionChange && props.labels.preview + " · "}
              <bdi>{readout.label}</bdi>
            </strong>
          )}
          {series.map((s, j) => (
            <span key={j}>
              {!isCompact && (
                <svg
                  width="20"
                  height="8"
                  aria-hidden="true"
                  {...stylex.props(styles.marker)}
                >
                  {s.kind === "point" ? (
                    <circle
                      cx={10}
                      cy={4}
                      r={3.5}
                      fill={inks[j % inks.length]}
                    />
                  ) : s.kind === "bar" || s.kind === "range" ? (
                    <rect
                      x={3}
                      y={0}
                      width={14}
                      height={8}
                      rx={2}
                      fill={inks[j % inks.length]}
                    />
                  ) : (
                    <line
                      x1="0"
                      x2="20"
                      y1="4"
                      y2="4"
                      stroke={inks[j % inks.length]}
                      strokeWidth={3}
                      strokeDasharray={
                        patterns[j % patterns.length] || undefined
                      }
                    />
                  )}
                </svg>
              )}
              {!isCompact && s.label}
              {readout &&
                (readout.values[j]?.highlighted ? (
                  <strong>{" " + readout.values[j].text}</strong>
                ) : (
                  " " + (readout.values[j]?.text ?? labels.missing)
                ))}
            </span>
          ))}
          {threshold && <span>≥ {threshold.label}</span>}
          {band && <span>{band.label}</span>}
        </div>
      )}
    </figure>
  );
}
