import { createContext, use } from "react";
import { isJSONObject } from "@frame/sdk/json";
import {
  Diagram,
  Metadata,
  type DiagramProps,
  type DiagramShape,
} from "@flame/ui";
import { limits } from "../contracts/capacity";
import { drawingSize, type ShapeDefinition } from "../contracts/diagram";
import { valueText } from "../contracts/records";
import { numeric } from "../contracts/quantities";
import { rowFields } from "../contracts/surfaceData";
import { text, useDisplay, type Renderers } from "./display";

export const DiagramHandle = createContext<DiagramProps["handle"]>(undefined);

type Shape = Parameters<Renderers["diagram"]>[0]["props"]["shapes"][number];
type Primitive = Exclude<Shape, { kind: "trace" | "repeat" | "group" }>;

// Bindings can be absent, even when the corresponding literal was required.
// SVG also has a smaller numeric range than JavaScript.
function coordinate(value: unknown, scale = 1): value is number {
  return (
    typeof value === "number" &&
    Number.isFinite(Math.fround(value)) &&
    Number.isFinite(Math.fround(value * scale))
  );
}

function positive(value: number) {
  return coordinate(value) && Math.fround(value) > 0;
}

function resolved(
  shape: Primitive,
  scale: number,
): shape is Primitive & DiagramShape {
  const valid = (n: unknown) => coordinate(n, scale);
  const point = ({ x, y }: { x?: unknown; y?: unknown }) =>
    valid(x) && valid(y);
  if (shape.kind === "polyline" || shape.kind === "polygon") {
    return shape.points.every(point);
  }
  if (!point(shape)) return false;
  switch (shape.kind) {
    case "point":
      return true;
    case "dimension":
    case "callout":
      return (
        typeof shape.text === "string" && valid(shape.x2) && valid(shape.y2)
      );
    case "line":
    case "arrow":
      return valid(shape.x2) && valid(shape.y2);
    case "curve":
      return (
        valid(shape.x2) &&
        valid(shape.y2) &&
        point(shape.control) &&
        (!shape.control2 || point(shape.control2))
      );
    case "rect":
      return (
        valid(shape.width) &&
        valid(shape.height) &&
        shape.width >= 0 &&
        shape.height >= 0
      );
    case "ellipse":
      return (
        valid(shape.rx) && valid(shape.ry) && shape.rx >= 0 && shape.ry >= 0
      );
    case "circle":
      return valid(shape.r) && shape.r >= 0;
    case "sector":
    case "angle":
    case "arc":
      return (
        (typeof shape.r === "number"
          ? valid(shape.r) && shape.r >= 0
          : shape.r != null &&
            point(shape.r) &&
            shape.r.x > 0 &&
            shape.r.y > 0) &&
        coordinate(shape.start) &&
        coordinate(shape.end) &&
        Math.abs(shape.end - shape.start) <= 360
      );
    case "label":
      return typeof shape.text === "string";
  }
}

// The SDK may resolve an absent binding and an omitted option to the same
// undefined slot. Only an omitted condition means always visible.
function hidden(source: ShapeDefinition, value: { visible?: unknown }) {
  return source.visible !== undefined && value.visible !== true;
}

function geometry(
  shapes: readonly Shape[],
  definitions: readonly ShapeDefinition[],
) {
  if (
    drawingSize(shapes, (rows) => (Array.isArray(rows) ? rows.length : 0)) >
    limits.jsonNodes
  ) {
    return "diagram.capacity";
  }

  const keys = new Set<string>();
  let remaining = limits.bytes;
  const encoder = new TextEncoder();
  function fits(shape: { label?: unknown; text?: unknown }) {
    if (typeof shape.label === "string") {
      remaining -= encoder.encode(shape.label).length;
    }
    if ("text" in shape && typeof shape.text === "string") {
      remaining -= encoder.encode(shape.text).length;
    }
    return remaining >= 0;
  }
  function target(key: unknown, label: unknown) {
    if (
      typeof key !== "string" ||
      !key.trim() ||
      keys.has(key) ||
      typeof label !== "string" ||
      !label.trim()
    ) {
      return false;
    }
    keys.add(key);
    return true;
  }

  function project(
    items: readonly Shape[],
    sources: readonly ShapeDefinition[],
    scale: number,
  ):
    | (DiagramShape | null)[]
    | "diagram.capacity"
    | "diagram.targets"
    | undefined {
    const output: (DiagramShape | null)[] = [];
    for (const [index, shape] of items.entries()) {
      const authored = sources[index]!;
      if (hidden(authored, shape)) {
        output.push(null);
        continue;
      }
      if (shape.kind === "repeat") {
        const {
          rows,
          shapes: template,
          xField,
          yField,
          rotateField,
          scaleField,
          keyField,
          labelField,
        } = shape;
        if (authored.kind !== "repeat" || !Array.isArray(rows)) return;
        const layers = template.map((mark, position) =>
          hidden(authored.shapes[position]!, mark) ? null : mark,
        );
        if (!layers.some(Boolean) || !rows.length) {
          output.push(null);
          continue;
        }
        const read = rowFields(rows);
        const instances: DiagramShape[] = [];
        for (let i = 0; i < rows.length; i++) {
          if (!isJSONObject(rows[i])) return;
          const translateX = xField ? numeric(read(i, xField)) : 0;
          const translateY = yField ? numeric(read(i, yField)) : 0;
          const rotate = rotateField ? numeric(read(i, rotateField)) : 0;
          const factor = scaleField ? numeric(read(i, scaleField)) : 1;
          if (
            !coordinate(translateX, scale) ||
            !coordinate(translateY, scale) ||
            !coordinate(rotate) ||
            factor === undefined ||
            !positive(factor) ||
            !positive(scale * factor)
          ) {
            return;
          }
          const key = keyField ? read(i, keyField) : undefined;
          const label = labelField ? read(i, labelField) : undefined;
          if (keyField && !target(key, label)) return "diagram.targets";
          const marks: (DiagramShape | null)[] = [];
          for (const mark of layers) {
            if (mark === null) {
              marks.push(null);
              continue;
            }
            let item: DiagramShape;
            if ("textField" in mark) {
              const { textField, x, y, align, tone, emphasis } = mark;
              const text = valueText(read(i, textField));
              if (
                text === undefined ||
                !coordinate(x, scale * factor) ||
                !coordinate(y, scale * factor)
              ) {
                return;
              }
              item = { kind: "label", x, y, text, align, tone, emphasis };
            } else {
              if (!resolved(mark, scale * factor)) return;
              item = mark;
            }
            if (!fits(item)) return "diagram.capacity";
            marks.push(item);
          }
          const instance: DiagramShape = {
            kind: "group",
            translateX,
            translateY,
            rotate,
            scale: factor,
            shapes: marks,
            key: typeof key === "string" ? key : undefined,
            label: typeof label === "string" ? label : undefined,
          };
          if (!fits(instance)) return "diagram.capacity";
          instances.push(instance);
        }
        // Keep following siblings at stable positions as rows come and go.
        output.push({ kind: "group", shapes: instances });
        continue;
      }
      if (shape.key !== undefined && !target(shape.key, shape.label)) {
        return "diagram.targets";
      }
      if (!fits(shape)) return "diagram.capacity";
      if (shape.kind === "group") {
        if (authored.kind !== "group") return;
        const factor = "scale" in authored ? shape.scale : 1;
        if (
          factor === undefined ||
          !positive(factor) ||
          !positive(scale * factor) ||
          ("rotate" in authored && !coordinate(shape.rotate)) ||
          ("originX" in authored &&
            !coordinate(shape.originX, scale * factor)) ||
          ("originY" in authored &&
            !coordinate(shape.originY, scale * factor)) ||
          ("translateX" in authored && !coordinate(shape.translateX, scale)) ||
          ("translateY" in authored && !coordinate(shape.translateY, scale))
        ) {
          return;
        }
        const children = project(shape.shapes, authored.shapes, scale * factor);
        if (!Array.isArray(children)) return children;
        output.push(
          children.some(Boolean) ? { ...shape, shapes: children } : null,
        );
        continue;
      }
      if (shape.kind !== "trace") {
        if (!resolved(shape, scale)) return;
        output.push(shape);
        continue;
      }
      const { rows, xField, yField, ...mark } = shape;
      if (!Array.isArray(rows) || rows.length === 0) return;
      const read = rowFields(rows);
      const points = [];
      for (let i = 0; i < rows.length; i++) {
        const x = numeric(read(i, xField));
        const y = numeric(read(i, yField));
        if (!coordinate(x, scale) || !coordinate(y, scale)) return;
        points.push({ x, y });
      }
      // A sweep at its initial sample has a position but no invented segment.
      output.push(
        points.length === 1
          ? { ...mark, kind: "point", ...points[0]! }
          : { ...mark, kind: "polyline", points },
      );
    }
    return output;
  }
  return project(shapes, definitions, 1) ?? "diagram.unavailable";
}

export const diagram: Renderers["diagram"] = ({ props, context }) => {
  const { t, readOnly, edit } = useDisplay();
  const handle = use(DiagramHandle);
  const { width, height, shapes, selection } = props;
  const drawing =
    positive(width) && positive(height)
      ? geometry(shapes, context.componentModel.properties.shapes)
      : "diagram.unavailable";
  if (typeof drawing === "string") {
    return (
      <Metadata>
        {text(props.label)} · {t(drawing)}
      </Metadata>
    );
  }
  return (
    <Diagram
      label={text(props.label)}
      width={width}
      height={height}
      shapes={drawing}
      handle={readOnly ? undefined : handle}
      selectedKey={selection?.value}
      onSelectionChange={
        !readOnly && selection
          ? (key) => {
              if (edit(context)) selection.setValue(key ?? "");
            }
          : undefined
      }
    />
  );
};
