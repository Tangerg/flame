import { area, line } from "d3-shape";
import * as stylex from "@stylexjs/stylex";
import {
  type ReactNode,
  useId,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type MouseEvent,
} from "react";
import { readingMotion } from "../reading-motion.stylex";
import { useFontSize } from "../basic/font-scale";
import {
  color,
  fontSize,
  radius,
  room,
  space,
  surface,
  weight,
} from "../tokens.stylex";
import {
  LABEL_GAP,
  labelWidth,
  measureLabel,
  plotLayout,
  type PlotData,
  type PlotRow,
  type PlotTick,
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
  title: { fontWeight: weight.medium, marginBlockEnd: space.s2 },
  selected: { color: color.foreground, fontWeight: weight.medium },
  key: {
    marginBlockStart: space.s2,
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
    touchAction: "pan-y pinch-zoom",
    // Browsers outline a focused SVG after a click as well.
    outline: { default: "none", ":focus-visible": "var(--focus-ring)" },
    outlineOffset: space.s1,
    borderRadius: radius.xs,
  },
  selectable: { cursor: "pointer" },
  scrub: { cursor: "ew-resize" },
});

interface PlotLabels {
  missing: string;
  navigate: string;
}

export type PlotProps<Row extends PlotRow = PlotRow> = PlotData<Row> & {
  label: string;
} & (
    | {
        reference: { key: string; label: string };
        selectedKey?: never;
        onSelectionChange?: never;
      }
    | {
        reference?: never;
        selectedKey?: string;
        onSelectionChange?: (key: string | null) => void;
      }
  ) &
  (
    | {
        labels: PlotLabels & { preview: string; selected: string };
        readout?: undefined;
      }
    | {
        labels: PlotLabels;
        readout(row: Row | undefined): ReactNode;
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

/**
 * Names stand under their ticks and meet halfway. The outer two stay inside the plot,
 * beside what their neighbor leaves.
 */
function placeTicks(ticks: readonly PlotTick[], width: number, font: number) {
  const placed = ticks.map(({ at, label }, i) => {
    const before = i ? (at - ticks[i - 1]!.at) / 2 : at;
    const after =
      i < ticks.length - 1 ? (ticks[i + 1]!.at - at) / 2 : width - at;
    const anchor: "start" | "end" | "middle" =
      before < after / 2 ? "start" : after < before / 2 ? "end" : "middle";
    return { at, label, anchor, side: Math.min(before, after) };
  });
  return placed.map(({ at, label, anchor, side }, i) => {
    const next = placed[anchor === "end" ? i - 1 : i + 1];
    let room = 2 * side;
    if (anchor !== "middle" && next) {
      const distance = Math.abs(at - next.at);
      const taken = labelWidth(next.label) * font;
      room = Math.max(
        distance / 2,
        distance - (next.anchor === "middle" ? taken / 2 : taken),
      );
    } else if (anchor !== "middle") {
      room = anchor === "end" ? at : width - at;
    }
    return { at, label, anchor, text: shorten(label, room / font - 0.4) };
  });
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
          {shorten(label, l.labelCapacity)}
        </text>
      ))}
      {placeTicks(xTicks, l.width, font).map(
        ({ at, label, anchor, text }, i) => (
          <text key={i} x={at} y={l.height - font * 0.55} textAnchor={anchor}>
            <title>{label}</title>
            {text}
          </text>
        ),
      )}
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
      {l.barLabels && (
        <text
          aria-hidden="true"
          x={at}
          y={y(row.values[0]?.value ?? 0)}
          dy={(row.values[0]?.value ?? 0) < 0 ? "1.25em" : "-0.5em"}
          fill={color.foreground}
          fontSize={font}
          textAnchor="middle"
        >
          {row.values[0]?.text ?? "—"}
        </text>
      )}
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
          if (s.kind === "bar") {
            return (
              <path
                key={j}
                d={barPath(pos, q, p > q ? q + size : q - size, breadth)}
                {...paint}
              />
            );
          }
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
                    ? room.ground
                    : "none"
            }
            strokeWidth={2}
          />
        );
      })}
    </>
  );
}

export function Plot<Row extends PlotRow>(props: PlotProps<Row>) {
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
    reference,
    selectedKey,
    onSelectionChange,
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
  // Keyboard navigation and tapping a read-only chart preview a point.
  // Activating an editable point commits the choice instead.
  const [showCursor, setShowCursor] = useState(false);
  const [hover, setHover] = useState<string>();
  const current = rows.findIndex((row) => row.key === cursor);
  const pinned = rows.findIndex(
    (row) => row.key === (reference?.key ?? selectedKey),
  );
  const focused = current >= 0 ? current : Math.max(0, pinned);
  const preview =
    rows.find((row) => row.key === hover) ??
    (showCursor && cursor !== undefined ? rows[focused] : undefined);
  const chosen = rows[pinned];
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
    if (selectable(row)) {
      onSelectionChange?.(row.key === selectedKey ? null : row.key);
    }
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
      for (const v of rows[i]!.values) {
        if (v) {
          dy = Math.min(
            dy,
            Math.abs(layout.y(v.value) - (layout.intervals ? x : y)),
          );
        }
      }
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
      {props.readout ? (
        <figcaption>{props.readout(active)}</figcaption>
      ) : (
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
          setShowCursor(false);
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
          } else if (event.pointerType !== "touch") {
            setHover(nearest(event)?.key);
          }
        }}
        onPointerLeave={() => setHover(undefined)}
        onPointerCancel={() => {
          press.current = undefined;
          setHover(undefined);
        }}
        onFocus={(event) => {
          setCursor(rows[focused]?.key);
          setShowCursor(event.currentTarget.matches(":focus-visible"));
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
            setShowCursor(!onSelectionChange);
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
          setShowCursor(true);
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
                aria-selected={!reference && i === pinned}
                aria-disabled={!selectable(row) || undefined}
                aria-label={[
                  reference && i === pinned
                    ? reference.label + " · " + row.label
                    : row.label,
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
                  selected={i === pinned}
                  active={row === active}
                  recedes={!!chosen && i !== pinned}
                />
              </g>
            ))}
          </>
        )}
      </svg>
      {!props.readout && (
        <div {...stylex.props(styles.key)} data-copyable="">
          {chosen && (
            <span {...stylex.props(styles.selected)}>
              {reference?.label ?? props.labels.selected} ·{" "}
              <bdi>{chosen.label}</bdi>
            </span>
          )}
          {readout && readout !== chosen && (
            <strong>
              {preview &&
                (onSelectionChange || reference) &&
                props.labels.preview + " · "}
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
