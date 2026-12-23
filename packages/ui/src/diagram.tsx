import * as stylex from "@stylexjs/stylex";
import { useLayoutEffect, useRef, useState } from "react";
import { useFontSize } from "./font-scale";
import { color, surface, weight } from "./tokens.stylex";
import type { Tone } from "./tone";

type Point = { x: number; y: number };
export type DiagramShape = {
  tone?: Tone;
  emphasis?: boolean;
  key?: string;
  label?: string;
} & (
  | (Point & { kind: "point" })
  | (Point & {
      kind: "line" | "arrow";
      x2: number;
      y2: number;
      dashed?: boolean;
    })
  | (Point & {
      kind: "dimension" | "callout";
      x2: number;
      y2: number;
      text: string;
    })
  | (Point & { kind: "rect"; width: number; height: number })
  | (Point & { kind: "circle"; r: number })
  | (Point & { kind: "arc" | "angle"; r: number; start: number; end: number })
  | { kind: "polyline" | "polygon"; points: readonly Point[] }
  | (Point & {
      kind: "label";
      text: string;
      align?: "start" | "middle" | "end";
    })
);

export interface DiagramProps {
  label: string;
  width: number;
  height: number;
  shapes: readonly DiagramShape[];
  handle?: ({ axis: "x" | "y" } | { axis: "radius"; center: number }) & {
    start: number;
    end: number;
    cross: number;
    min: number;
    max: number;
    value: number;
    step: number;
    label: string;
    disabled?: boolean;
    onValueChange(value: number): void;
  };
  selectedKey?: string;
  onSelectionChange?: (key: string | null) => void;
}

const ink = {
  default: color.foregroundSoft,
  accent: color.accentSoftForeground,
  warning: color.warningSoftForeground,
  danger: color.dangerSoftForeground,
  success: color.successSoftForeground,
} satisfies Record<Tone, string>;

const styles = stylex.create({
  root: { margin: 0, minWidth: 0, overflowWrap: "anywhere" },
  title: { fontWeight: weight.medium },
  canvas: { width: "100%", maxHeight: "24rem", display: "block" },
  handle: {
    cursor: { default: "grab", ":active": "grabbing" },
    touchAction: "none",
    color: color.accentSoftForeground,
    outlineOffset: 2,
    outlineStyle: { default: "none", ":focus-visible": "auto" },
  },
  disabled: { cursor: "default", touchAction: "auto" },
  control: { cursor: "pointer", outlineOffset: 3 },
});

function Shape({
  shape,
  unit,
  highlight,
}: {
  shape: DiagramShape;
  unit: number;
  highlight: boolean;
}) {
  const fillOpacity = highlight ? 0.24 : 0.09;
  switch (shape.kind) {
    case "rect":
      return (
        <rect
          x={shape.x}
          y={shape.y}
          width={shape.width}
          height={shape.height}
          fill="currentColor"
          fillOpacity={fillOpacity}
        />
      );
    case "circle":
      return (
        <circle
          cx={shape.x}
          cy={shape.y}
          r={shape.r}
          fill="currentColor"
          fillOpacity={fillOpacity}
        />
      );
    case "point":
      return (
        <circle
          cx={shape.x}
          cy={shape.y}
          r={unit * (highlight ? 5 : 3)}
          fill="currentColor"
        />
      );
    case "polygon":
      return (
        <polygon
          fill="currentColor"
          fillOpacity={fillOpacity}
          points={shape.points.map((p) => p.x + "," + p.y).join(" ")}
        />
      );
    case "dimension":
    case "callout": {
      const { x, y, x2, y2, text } = shape;
      if (shape.kind === "callout")
        return (
          <>
            <circle cx={x} cy={y} r={2.5 * unit} fill="currentColor" />
            <line x1={x} y1={y} x2={x2} y2={y2} />
            <text
              x={x2}
              y={y2}
              dy="-0.45em"
              textAnchor={x2 >= x ? "start" : "end"}
              fill="currentColor"
              stroke="none"
            >
              {text}
            </text>
          </>
        );
      const dx = x2 - x,
        dy = y2 - y;
      const angle = (Math.atan2(dy, dx) * 180) / Math.PI;
      const half = Math.hypot(dx, dy) / 2;
      const tick = 5 * unit;
      return (
        <g
          transform={`translate(${x + dx / 2} ${y + dy / 2}) rotate(${dx < 0 ? angle + 180 : angle})`}
        >
          <path
            d={`M ${-half} 0 H ${half} M ${-half} ${-tick} V ${tick} M ${half} ${-tick} V ${tick}`}
          />
          <text
            textAnchor="middle"
            dy="-0.5em"
            fill="currentColor"
            stroke="none"
          >
            {text}
          </text>
        </g>
      );
    }
    case "polyline":
      return (
        <polyline points={shape.points.map((p) => p.x + "," + p.y).join(" ")} />
      );
    case "arrow":
    case "line": {
      const { x, y, x2, y2 } = shape;
      const length = Math.hypot(x2 - x, y2 - y);
      const size = Math.min(8 * unit, length / 2);
      return (
        <>
          <line
            x1={x}
            y1={y}
            x2={x2}
            y2={y2}
            strokeDasharray={
              shape.dashed ? `${5 * unit} ${4 * unit}` : undefined
            }
          />
          {shape.kind === "arrow" && length > 0 && (
            <path
              transform={`translate(${x2} ${y2}) rotate(${(Math.atan2(y2 - y, x2 - x) * 180) / Math.PI})`}
              d={`M ${-size} ${-size / 2} L 0 0 L ${-size} ${size / 2}`}
            />
          )}
        </>
      );
    }
    case "angle":
    case "arc": {
      const { x, y, r, start, end } = shape;
      const span = end - start;
      function at(deg: number) {
        const angle = ((deg % 360) * Math.PI) / 180;
        return `${x + r * Math.cos(angle)} ${y + r * Math.sin(angle)}`;
      }
      const arc =
        Math.abs(span) === 360 ? (
          <circle cx={x} cy={y} r={r} />
        ) : (
          <path
            d={`M ${at(start)} A ${r} ${r} 0 ${Math.abs(span) > 180 ? 1 : 0} ${span > 0 ? 1 : 0} ${at(end)}`}
          />
        );
      if (shape.kind === "arc") return arc;
      const mid = (((start % 360) + span / 2) * Math.PI) / 180;
      const distance = r + 14 * unit;
      return (
        <>
          {arc}
          <path d={`M ${at(start)} L ${x} ${y} L ${at(end)}`} />
          <text
            x={x + distance * Math.cos(mid)}
            y={y + distance * Math.sin(mid)}
            dy="0.32em"
            textAnchor="middle"
            stroke="none"
            fill="currentColor"
          >
            {Number(Math.abs(span).toFixed(2))}°
          </text>
        </>
      );
    }
    case "label":
      return (
        <text
          x={shape.x}
          y={shape.y}
          textAnchor={shape.align ?? "middle"}
          dy="0.32em"
          fill="currentColor"
          stroke="none"
          fontWeight={highlight ? 600 : 400}
        >
          {shape.text}
        </text>
      );
  }
}

function Handle({
  handle,
  unit,
}: {
  handle: NonNullable<DiagramProps["handle"]>;
  unit: number;
}) {
  const {
    axis,
    start,
    end,
    cross,
    min,
    max,
    value,
    step,
    disabled,
    label,
    onValueChange,
  } = handle;
  const vertical = axis === "y";
  const position = start + ((value - min) / (max - min)) * (end - start);
  const pointX = vertical ? cross : position;
  const pointY = vertical ? position : cross;
  function change(n: number) {
    if (!disabled && Number.isFinite(n))
      onValueChange(Math.min(max, Math.max(min, n)));
  }
  return (
    <g
      transform={`translate(${pointX} ${pointY})`}
      role="slider"
      aria-label={label}
      aria-valuenow={value}
      aria-valuemin={min}
      aria-valuemax={max}
      aria-orientation={vertical ? "vertical" : "horizontal"}
      aria-disabled={disabled}
      tabIndex={disabled ? -1 : 0}
      {...stylex.props(styles.handle, disabled && styles.disabled)}
      onPointerDown={(event) => {
        if (disabled || !event.isPrimary || event.button !== 0) return;
        event.currentTarget.focus({ preventScroll: true });
        event.currentTarget.setPointerCapture(event.pointerId);
      }}
      onPointerMove={(event) => {
        const element = event.currentTarget;
        if (!element.hasPointerCapture(event.pointerId)) return;
        // The SVG can be letterboxed by max-height, so CSS pixels aren't view-box units.
        const matrix = element.ownerSVGElement?.getScreenCTM();
        if (!matrix) return;
        const p = new DOMPoint(event.clientX, event.clientY).matrixTransform(
          matrix.inverse(),
        );
        const coordinate =
          handle.axis === "radius"
            ? handle.center + Math.hypot(p.x - handle.center, p.y - cross)
            : vertical
              ? p.y
              : p.x;
        const fraction = Math.max(
          0,
          Math.min(1, (coordinate - start) / (end - start)),
        );
        change(fraction === 1 ? max : min + fraction * (max - min));
      }}
      onKeyDown={(event) => {
        switch (event.key) {
          case "ArrowUp":
          case "ArrowRight":
            change(value + step);
            break;
          case "ArrowDown":
          case "ArrowLeft":
            change(value - step);
            break;
          case "Home":
            change(min);
            break;
          case "End":
            change(max);
            break;
          default:
            return;
        }
        event.preventDefault();
      }}
    >
      <circle r={18 * unit} fill="transparent" stroke="none" />
      <circle
        r={6 * unit}
        fill="currentColor"
        stroke={surface.canvas}
        strokeWidth={2 * unit}
      />
    </g>
  );
}

export function Diagram({
  label,
  width,
  height,
  shapes,
  handle,
  selectedKey,
  onSelectionChange,
}: DiagramProps) {
  const ref = useRef<SVGSVGElement>(null);
  const font = useFontSize();
  const [size, setSize] = useState({ width: 0, height: 0 });
  useLayoutEffect(() => {
    const observer = new ResizeObserver(([entry]) => {
      if (entry)
        setSize({
          width: entry.contentRect.width,
          height: entry.contentRect.height,
        });
    });
    observer.observe(ref.current!);
    return () => observer.disconnect();
  }, []);
  const measured = size.width > 0 && size.height > 0;
  let unit = measured
    ? Math.max(width / size.width, height / size.height)
    : width / 480;
  if (handle && measured) {
    // The centered view must fit the focus ring at both endpoints. Shrink only
    // when the track itself reaches an edge, especially on shallow number lines.
    const inset = Math.min(22, size.width / 4, size.height / 4);
    const vertical = handle.axis === "y";
    const center = vertical ? height / 2 : width / 2;
    const extent = Math.max(
      Math.abs(handle.start - center),
      Math.abs(handle.end - center),
    );
    const x = vertical ? Math.abs(handle.cross - width / 2) : extent;
    const y = vertical ? extent : Math.abs(handle.cross - height / 2);
    unit = Math.max(
      unit,
      x / (size.width / 2 - inset),
      y / (size.height / 2 - inset),
    );
  }
  const viewWidth = measured ? size.width * unit : width;
  const viewHeight = measured ? size.height * unit : height;
  return (
    <figure {...stylex.props(styles.root)} data-slot="diagram">
      <figcaption {...stylex.props(styles.title)}>{label}</figcaption>
      <svg
        ref={ref}
        role={onSelectionChange || handle ? "group" : "img"}
        aria-label={label}
        {...stylex.props(styles.canvas)}
        style={{ aspectRatio: `${width} / ${height}` }}
        viewBox={`${(width - viewWidth) / 2} ${(height - viewHeight) / 2} ${viewWidth} ${viewHeight}`}
        fontSize={unit * font}
        strokeLinecap="round"
        strokeLinejoin="round"
        fill="none"
        stroke="currentColor"
      >
        {shapes.map((shape, i) => {
          const key = shape.key;
          const interactive =
            key !== undefined && onSelectionChange !== undefined;
          const selected = interactive && key === selectedKey;
          const highlight = selected || shape.emphasis === true;
          const change = () => {
            if (interactive) onSelectionChange(selected ? null : key);
          };
          return (
            <g
              key={key === undefined ? i : "key:" + key}
              pointerEvents={interactive ? "all" : "none"}
              color={ink[shape.tone ?? (highlight ? "accent" : "default")]}
              strokeWidth={unit * (highlight ? 3 : 1.6)}
              {...(interactive && {
                ...stylex.props(styles.control),
                role: "button",
                tabIndex: 0,
                "aria-pressed": selected,
                "aria-label": shape.label,
                onClick: change,
                onKeyDown: (event: React.KeyboardEvent) => {
                  if (event.key === "Enter" || event.key === " ") {
                    event.preventDefault();
                    if (!event.repeat) change();
                  }
                },
              })}
            >
              {shape.label && <title>{shape.label}</title>}
              <Shape shape={shape} unit={unit} highlight={highlight} />
            </g>
          );
        })}
        {handle && <Handle handle={handle} unit={unit} />}
      </svg>
    </figure>
  );
}
