import { createContext, use } from "react";
import {
  Diagram,
  Metadata,
  type DiagramProps,
  type DiagramShape,
} from "@flame/ui";
import { limits } from "../contracts/capacity";
import { numeric } from "../contracts/quantities";
import { rowFields } from "../contracts/surfaceData";
import { text, useDisplay, type Renderers } from "./display";

export const DiagramHandle = createContext<DiagramProps["handle"]>(undefined);

type Shape = Parameters<Renderers["diagram"]>[0]["props"]["shapes"][number];

// Binding results may be absent or outside the range of SVG's float coordinates.
function coordinate(value: unknown) {
  return typeof value === "number" && Number.isFinite(Math.fround(value));
}

function point({ x, y }: { x?: unknown; y?: unknown }) {
  return coordinate(x) && coordinate(y);
}

function resolved(shape: Shape): shape is Shape & DiagramShape {
  if (shape.key && (typeof shape.label !== "string" || !shape.label.trim()))
    return false;
  if (shape.kind === "polyline" || shape.kind === "polygon")
    return shape.points.every(point);
  if (shape.kind === "trace" || !point(shape)) return false;
  switch (shape.kind) {
    case "point":
      return true;
    case "dimension":
    case "callout":
      return (
        typeof shape.text === "string" &&
        coordinate(shape.x2) &&
        coordinate(shape.y2)
      );
    case "line":
    case "arrow":
      return coordinate(shape.x2) && coordinate(shape.y2);
    case "rect":
      return (
        coordinate(shape.width) &&
        coordinate(shape.height) &&
        shape.width >= 0 &&
        shape.height >= 0
      );
    case "circle":
      return coordinate(shape.r) && shape.r >= 0;
    case "angle":
    case "arc":
      return (
        coordinate(shape.r) &&
        shape.r >= 0 &&
        coordinate(shape.start) &&
        coordinate(shape.end) &&
        Math.abs(shape.end - shape.start) <= 360
      );
    case "label":
      return typeof shape.text === "string";
  }
}

function geometry(shapes: readonly Shape[]) {
  const output: DiagramShape[] = [];
  let remaining = limits.jsonNodes;
  for (const shape of shapes) {
    if (shape.kind !== "trace") {
      if (!resolved(shape)) return;
      output.push(shape);
      continue;
    }
    const { rows, xField, yField, ...mark } = shape;
    if (
      !Array.isArray(rows) ||
      rows.length < 2 ||
      rows.length > remaining ||
      (shape.key && (typeof shape.label !== "string" || !shape.label.trim()))
    )
      return;
    remaining -= rows.length;
    const read = rowFields(rows);
    const points = [];
    for (let i = 0; i < rows.length; i++) {
      const x = numeric(read(i, xField)),
        y = numeric(read(i, yField));
      if (x === undefined || y === undefined || !point({ x, y })) return;
      points.push({ x, y });
    }
    output.push({ ...mark, kind: "polyline", points });
  }
  return output;
}

export const diagram: Renderers["diagram"] = ({ props }) => {
  const { t } = useDisplay();
  const handle = use(DiagramHandle);
  const { width, height, shapes, selection } = props;
  const drawing = geometry(shapes);
  if (
    !coordinate(width) ||
    !coordinate(height) ||
    !Math.fround(width) ||
    !Math.fround(height) ||
    !drawing
  )
    return (
      <Metadata>
        {text(props.label)} · {t("diagram.unavailable")}
      </Metadata>
    );
  return (
    <Diagram
      label={text(props.label)}
      width={width}
      height={height}
      shapes={drawing}
      handle={handle}
      selectedKey={selection?.value}
      onSelectionChange={selection && ((key) => selection.setValue(key ?? ""))}
    />
  );
};
