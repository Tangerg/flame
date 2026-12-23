import * as stylex from "@stylexjs/stylex";
import { useLayoutEffect, useRef, useState } from "react";
import { useFontSize } from "./font-scale";
import { color, weight } from "./tokens.stylex";
import type { Tone } from "./tone";

type Point = { x: number; y: number };
export type DiagramShape = {
  tone?: Tone;
  emphasis?: boolean;
  key?: string;
  label?: string;
} & (
  | (Point & { kind: "point" })
  | (Point & { kind: "line" | "arrow"; x2: number; y2: number })
  | (Point & { kind: "rect"; width: number; height: number })
  | (Point & { kind: "circle"; r: number })
  | (Point & { kind: "arc"; r: number; start: number; end: number })
  | { kind: "polyline"; points: readonly Point[] }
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
            <path
              transform={`translate(${x2} ${y2}) rotate(${(Math.atan2(y2 - y, x2 - x) * 180) / Math.PI})`}
              d={`M ${-size} ${-size / 2} L 0 0 L ${-size} ${size / 2}`}
            />
          )}
        </>
      );
    }
    case "arc": {
      const { x, y, r, start, end } = shape;
      const span = end - start;
      if (Math.abs(span) === 360) return <circle cx={x} cy={y} r={r} />;
      function at(deg: number) {
        const angle = ((deg % 360) * Math.PI) / 180;
        return `${x + r * Math.cos(angle)} ${y + r * Math.sin(angle)}`;
      }
      return (
        <path
          d={`M ${at(start)} A ${r} ${r} 0 ${Math.abs(span) > 180 ? 1 : 0} ${span > 0 ? 1 : 0} ${at(end)}`}
        />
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

export function Diagram({
  label,
  width,
  height,
  shapes,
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
  const unit =
    size.width && size.height
      ? Math.max(width / size.width, height / size.height)
      : width / 480;
  return (
    <figure {...stylex.props(styles.root)} data-slot="diagram">
      <figcaption {...stylex.props(styles.title)}>{label}</figcaption>
      <svg
        ref={ref}
        role={onSelectionChange ? "group" : "img"}
        aria-label={label}
        {...stylex.props(styles.canvas)}
        viewBox={`0 0 ${width} ${height}`}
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
      </svg>
    </figure>
  );
}
