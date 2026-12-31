import * as stylex from "@stylexjs/stylex";
import { useLayoutEffect, useRef, useState, type ReactNode } from "react";
import { readingMotion } from "../reading-motion.stylex";
import { useFontSize } from "../basic/font-scale";
import { color, room, weight } from "../tokens.stylex";
import type { Tone } from "../tone";

type Point = { x: number; y: number };
type Outline = {
  stroke?: "thin" | "normal" | "strong";
  lineStyle?: "solid" | "dashed" | "dotted";
};
type Area = {
  stroke?: Outline["stroke"] | "none";
  lineStyle?: Outline["lineStyle"];
  fill?: "none" | "soft" | "solid";
};
type Segment = Point & { x2: number; y2: number };
type Sweep = Point & { start: number; end: number };
type Arc = Sweep & { r: number | Point; marker?: "point" | "arrow" };
type Drawing =
  | (Point & { kind: "point" })
  | (Segment & Outline & { kind: "line" | "arrow" })
  | (Segment & Outline & { kind: "curve"; control: Point; control2?: Point })
  | (Segment & Outline & { kind: "dimension" | "callout"; text: string })
  | (Point & Area & { kind: "rect"; width: number; height: number })
  | (Point & Area & { kind: "circle"; r: number })
  | (Point & Area & { kind: "ellipse"; rx: number; ry: number })
  | (Sweep & Outline & { kind: "angle"; r: number })
  | (Arc & Outline & { kind: "arc" })
  | (Arc & Area & { kind: "sector" })
  | (Outline & { kind: "polyline"; points: readonly Point[] })
  | (Area & { kind: "polygon"; points: readonly Point[] })
  | (Point & {
      kind: "label";
      text: string;
      align?: "start" | "middle" | "end";
    });

export type DiagramShape = {
  tone?: Tone | "muted";
  emphasis?: boolean;
  key?: string;
  label?: string;
} & (
  | Drawing
  | {
      kind: "group";
      shapes: readonly (DiagramShape | null)[];
      translateX?: number;
      translateY?: number;
      rotate?: number;
      scale?: number;
      originX?: number;
      originY?: number;
    }
);

export interface DiagramProps {
  label: string;
  width: number;
  height: number;
  shapes: readonly (DiagramShape | null)[];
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
  muted: color.muted,
  accent: color.accentSoftForeground,
  warning: color.warningSoftForeground,
  danger: color.dangerSoftForeground,
  success: color.successSoftForeground,
} satisfies Record<NonNullable<DiagramShape["tone"]>, string>;

const styles = stylex.create({
  root: { margin: 0, minWidth: 0, overflowWrap: "anywhere" },
  title: { fontWeight: weight.medium },
  canvas: { width: "100%", maxHeight: "24rem", display: "block" },
  handle: {
    "--diagram-focus": { default: 0, ":focus-visible": 1 },
    cursor: { default: "grab", ":active": "grabbing" },
    touchAction: "none",
    color: color.accentSoftForeground,
    outline: "none",
  },
  disabled: { cursor: "default", touchAction: "auto" },
  control: {
    "--diagram-focus": { default: 0, ":focus-visible": 1 },
    cursor: "pointer",
    outline: "none",
  },
  focus: {
    pointerEvents: "none",
    opacity: "var(--diagram-focus)",
    stroke: {
      default: "var(--focus)",
      "@media (forced-colors: active)": "Highlight",
    },
  },
});

function ArrowHead({
  x,
  y,
  dx,
  dy,
  size,
}: Point & { dx: number; dy: number; size: number }) {
  return (
    <path
      strokeDasharray="none"
      transform={`translate(${x} ${y}) rotate(${(Math.atan2(dy, dx) * 180) / Math.PI})`}
      d={`M ${-size} ${-size / 2} L 0 0 L ${-size} ${size / 2}`}
    />
  );
}

function Shape({
  shape,
  unit,
  highlight,
  viewport,
}: {
  shape: Drawing;
  unit: number;
  highlight: boolean;
  viewport?: { width: number; fontSize: number };
}) {
  function area({ fill }: Area) {
    return {
      ...stylex.props(readingMotion.highlight),
      fill: fill === "none" ? "none" : "currentColor",
      fillOpacity: fill === "solid" ? 1 : highlight ? 0.24 : 0.09,
    };
  }
  // At an edge, let an unaligned caption grow into the drawing.
  function anchor(x: number, preferred: "start" | "middle" | "end") {
    if (viewport && x < viewport.fontSize * 2) return "start";
    if (viewport && x > viewport.width - viewport.fontSize * 2) return "end";
    return preferred;
  }
  switch (shape.kind) {
    case "rect":
      return (
        <rect
          x={shape.x}
          y={shape.y}
          width={shape.width}
          height={shape.height}
          {...area(shape)}
        />
      );
    case "circle":
      return <circle cx={shape.x} cy={shape.y} r={shape.r} {...area(shape)} />;
    case "ellipse":
      return (
        <ellipse
          cx={shape.x}
          cy={shape.y}
          rx={shape.rx}
          ry={shape.ry}
          {...area(shape)}
        />
      );
    case "curve": {
      const { x, y, control, control2, x2, y2 } = shape;
      const controls = control2
        ? `C ${control.x} ${control.y} ${control2.x} ${control2.y}`
        : `Q ${control.x} ${control.y}`;
      return <path d={`M ${x} ${y} ${controls} ${x2} ${y2}`} />;
    }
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
          {...area(shape)}
          points={shape.points.map((p) => p.x + "," + p.y).join(" ")}
        />
      );
    case "dimension":
    case "callout": {
      const { x, y, x2, y2, text } = shape;
      if (shape.kind === "callout") {
        return (
          <>
            <circle cx={x} cy={y} r={2.5 * unit} fill="currentColor" />
            <line x1={x} y1={y} x2={x2} y2={y2} />
            <text
              x={x2}
              y={y2}
              dy={
                viewport && y2 < 1.5 * viewport.fontSize ? "1.15em" : "-0.45em"
              }
              textAnchor={anchor(x2, x2 >= x ? "start" : "end")}
              fill="currentColor"
              stroke="none"
            >
              {text}
            </text>
          </>
        );
      }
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
          <line x1={x} y1={y} x2={x2} y2={y2} />
          {shape.kind === "arrow" && length > 0 && (
            <ArrowHead x={x2} y={y2} dx={x2 - x} dy={y2 - y} size={size} />
          )}
        </>
      );
    }
    case "angle":
    case "sector":
    case "arc": {
      const { x, y, r, start, end } = shape;
      const span = end - start;
      const rx = typeof r === "number" ? r : r.x;
      const ry = typeof r === "number" ? r : r.y;
      const a = ((start % 360) * Math.PI) / 180;
      const b = ((end % 360) * Math.PI) / 180;
      const from = `${x + rx * Math.cos(a)} ${y + ry * Math.sin(a)}`;
      const endX = x + rx * Math.cos(b);
      const endY = y + ry * Math.sin(b);
      const sector = shape.kind === "sector";
      const paint = sector ? area(shape) : undefined;
      const arc =
        span === 0 || rx === 0 || ry === 0 ? null : Math.abs(span) === 360 ? (
          rx === ry ? (
            <circle cx={x} cy={y} r={rx} {...paint} />
          ) : (
            <ellipse cx={x} cy={y} rx={rx} ry={ry} {...paint} />
          )
        ) : (
          <path
            d={`M ${from} A ${rx} ${ry} 0 ${Math.abs(span) > 180 ? 1 : 0} ${span > 0 ? 1 : 0} ${endX} ${endY}${sector ? ` L ${x} ${y} Z` : ""}`}
            {...paint}
          />
        );
      if (shape.kind !== "angle") {
        const direction = Math.sign(span);
        return (
          <>
            {arc}
            {shape.marker === "point" && (
              <circle
                cx={endX}
                cy={endY}
                r={unit * 4}
                fill="currentColor"
                stroke="none"
              />
            )}
            {shape.marker === "arrow" && arc && (
              <ArrowHead
                x={endX}
                y={endY}
                dx={-direction * rx * Math.sin(b)}
                dy={direction * ry * Math.cos(b)}
                size={Math.min(8 * unit, rx, ry)}
              />
            )}
          </>
        );
      }
      const mid = (((start % 360) + span / 2) * Math.PI) / 180;
      const distance = shape.r + 14 * unit;
      return (
        <>
          {arc}
          <path d={`M ${from} L ${x} ${y} L ${endX} ${endY}`} />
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
          textAnchor={shape.align ?? anchor(shape.x, "middle")}
          dy={viewport && shape.y < viewport.fontSize / 2 ? "0.88em" : "0.32em"}
          fill="currentColor"
          stroke="none"
          fontWeight={highlight ? 600 : 400}
        >
          {shape.text}
        </text>
      );
    default:
      return shape satisfies never;
  }
}

const strokeWidths = { thin: 1, normal: 1.6, strong: 3, none: 0 };

function Target({
  label,
  selected,
  unit,
  onChange,
  children,
}: {
  label?: string;
  selected: boolean;
  unit: number;
  onChange(): void;
  children: ReactNode;
}) {
  const drawing = useRef<SVGGElement>(null);
  const [focused, setFocused] = useState(false);
  const [box, setBox] = useState<DOMRect>();
  useLayoutEffect(() => {
    if (focused) setBox(drawing.current?.getBBox());
  }, [focused, children]);
  const gap = 4 * unit;
  return (
    <g
      role="button"
      tabIndex={0}
      aria-pressed={selected}
      aria-label={label}
      pointerEvents="all"
      onClick={onChange}
      onFocus={() => setFocused(true)}
      onBlur={() => setFocused(false)}
      onKeyDown={(event) => {
        if (event.key === "Enter" || event.key === " ") {
          event.preventDefault();
          if (!event.repeat) onChange();
        }
      }}
      {...stylex.props(styles.control)}
    >
      <g ref={drawing}>{children}</g>
      {focused && box && (
        <rect
          aria-hidden
          x={box.x - gap}
          y={box.y - gap}
          width={box.width + 2 * gap}
          height={box.height + 2 * gap}
          rx={gap}
          strokeWidth={2 * unit}
          strokeDasharray="none"
          {...stylex.props(styles.focus)}
        />
      )}
    </g>
  );
}

function Marks({
  shapes,
  unit,
  font,
  selectedKey,
  onSelectionChange,
  emphasized,
  viewport,
}: Pick<DiagramProps, "shapes" | "selectedKey" | "onSelectionChange"> & {
  unit: number;
  font: number;
  emphasized?: boolean;
  viewport?: { width: number; fontSize: number };
}) {
  return shapes.map((shape, index) => {
    // An absent layer keeps the next anonymous group's transform on its own node.
    if (shape === null) return null;
    const { key, tone } = shape;
    const interactive = key !== undefined && onSelectionChange !== undefined;
    const selected = interactive && key === selectedKey;
    const highlight =
      selected || shape.emphasis === true || emphasized === true;
    const group = shape.kind === "group" ? shape : undefined;
    const scale = group?.scale ?? 1;
    const originX = group?.originX ?? 0;
    const originY = group?.originY ?? 0;
    const stroke = ("stroke" in shape && shape.stroke) || "normal";
    const line = "lineStyle" in shape && shape.lineStyle;
    const width = strokeWidths[stroke];
    const content = (
      <>
        {shape.label && <title>{shape.label}</title>}
        {shape.kind === "group" ? (
          <Marks
            shapes={shape.shapes}
            unit={unit / scale}
            font={font}
            selectedKey={selectedKey}
            onSelectionChange={onSelectionChange}
            emphasized={highlight}
          />
        ) : (
          <Shape
            shape={shape}
            unit={unit}
            highlight={highlight}
            viewport={viewport}
          />
        )}
      </>
    );
    return (
      <g
        key={key === undefined ? index : "key:" + key}
        transform={
          group &&
          `translate(${group.translateX ?? 0} ${group.translateY ?? 0}) translate(${originX} ${originY}) rotate(${group.rotate ?? 0}) scale(${scale}) translate(${-originX} ${-originY})`
        }
        color={
          tone ? ink[tone] : highlight && !emphasized ? ink.accent : undefined
        }
        fontSize={unit * font}
        strokeWidth={unit * (highlight && width ? width + 1.4 : width)}
        strokeDasharray={
          line === "dashed"
            ? `${5 * unit} ${4 * unit}`
            : line === "dotted"
              ? `0 ${4 * unit}`
              : undefined
        }
        {...stylex.props(
          group && (viewport || key !== undefined)
            ? readingMotion.transform
            : readingMotion.highlight,
        )}
      >
        {interactive ? (
          <Target
            label={shape.label}
            selected={selected}
            unit={unit / scale}
            onChange={() => onSelectionChange(selected ? null : key)}
          >
            {content}
          </Target>
        ) : (
          content
        )}
      </g>
    );
  });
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
    if (!disabled && Number.isFinite(n)) {
      onValueChange(Math.min(max, Math.max(min, n)));
    }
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
      <circle
        aria-hidden
        r={12 * unit}
        strokeWidth={2 * unit}
        {...stylex.props(styles.focus)}
      />
      <circle r={18 * unit} fill="transparent" stroke="none" />
      <circle
        r={6 * unit}
        fill="currentColor"
        stroke={room.ground}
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
      if (entry) {
        setSize({
          width: entry.contentRect.width,
          height: entry.contentRect.height,
        });
      }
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
        <g color={ink.default} pointerEvents="none">
          <Marks
            shapes={shapes}
            unit={unit}
            font={font}
            selectedKey={selectedKey}
            onSelectionChange={onSelectionChange}
            viewport={{ width, fontSize: unit * font }}
          />
        </g>
        {handle && <Handle handle={handle} unit={unit} />}
      </svg>
    </figure>
  );
}
