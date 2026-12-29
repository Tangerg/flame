import {
  DynamicBooleanSchema,
  DynamicNumberSchema as number,
  DynamicStringSchema as text,
  DynamicValueSchema,
} from "@a2ui/web_core/v1_0";
import { z } from "zod3";
import { fieldPath } from "./surfaceData.ts";

const point = z.object({ x: number, y: number }).strict();
const end = { x2: number, y2: number };
const visible = DynamicBooleanSchema.optional();
const appearance = {
  visible,
  tone: z
    .enum(["default", "muted", "accent", "success", "warning", "danger"])
    .optional(),
  emphasis: DynamicBooleanSchema.optional(),
};
const target = {
  key: z.string().trim().min(1).optional(),
  label: text.optional(),
};
const mark = z.object({ ...appearance, ...target }).strict();
const outline = {
  stroke: z.enum(["thin", "normal", "strong"]).optional(),
  lineStyle: z.enum(["solid", "dashed", "dotted"]).optional(),
};
const area = {
  ...outline,
  stroke: outline.stroke.unwrap().or(z.literal("none")).optional(),
  fill: z.enum(["none", "soft", "solid"]).optional(),
};
const at = mark.extend(point.shape);
const sweep = { start: number, end: number };
const arc = {
  ...sweep,
  r: number
    .or(point)
    .describe("A circle radius or the x and y radii of an ellipse."),
  marker: z.enum(["point", "arrow"]).optional(),
};
const caption = at.extend({
  kind: z.literal("label"),
  align: z.enum(["start", "middle", "end"]).optional(),
});
const rowLabel = caption.extend({ textField: fieldPath });
const primitive = z.discriminatedUnion("kind", [
  at.extend({ kind: z.literal("point") }),
  at.extend({ kind: z.enum(["line", "arrow"]), ...end, ...outline }),
  at.extend({
    kind: z.literal("curve"),
    ...end,
    control: point,
    control2: point.optional(),
    ...outline,
  }),
  at.extend({
    kind: z.enum(["dimension", "callout"]),
    ...end,
    ...outline,
    text,
  }),
  at.extend({
    kind: z.literal("rect"),
    width: number,
    height: number,
    ...area,
  }),
  at.extend({ kind: z.literal("circle"), r: number, ...area }),
  at.extend({ kind: z.literal("ellipse"), rx: number, ry: number, ...area }),
  at.extend({ kind: z.literal("arc"), ...arc, ...outline }),
  at.extend({ kind: z.literal("angle"), r: number, ...sweep, ...outline }),
  at.extend({ kind: z.literal("sector"), ...arc, ...area }),
  mark.extend({
    kind: z.literal("polygon"),
    points: z.array(point).min(3),
    ...area,
  }),
  mark.extend({
    kind: z.literal("polyline"),
    points: z.array(point).min(2),
    ...outline,
  }),
  caption.extend({ text }),
]);
const rows = DynamicValueSchema.describe("Records or a binding to records.");
const trace = mark.extend({
  kind: z.literal("trace"),
  rows,
  xField: fieldPath,
  yField: fieldPath,
  ...outline,
});

// Only records supply instance transforms. A template cannot itself
// multiply a collection, introduce actions, or change the data context.
const repeat = z
  .object({
    kind: z.literal("repeat"),
    visible,
    rows,
    shapes: z.array(primitive.or(rowLabel)).min(1),
    xField: fieldPath.optional(),
    yField: fieldPath.optional(),
    rotateField: fieldPath.optional(),
    scaleField: fieldPath.optional(),
    keyField: fieldPath.optional(),
    labelField: fieldPath.optional(),
  })
  .strict();
const members = [...primitive.options, trace, repeat] as const;
const group = mark.extend({
  kind: z.literal("group"),
  shapes: z.array(z.discriminatedUnion("kind", members)).min(1),
  translateX: number.optional(),
  translateY: number.optional(),
  rotate: number.optional(),
  scale: number.optional(),
  originX: number.optional(),
  originY: number.optional(),
});
const shape = z.discriminatedUnion("kind", [...members, group]);

export const diagramSchema = z
  .object({
    label: text,
    width: z.number().positive().finite(),
    height: z.number().positive().finite(),
    shapes: z
      .array(shape)
      .min(1)
      .describe(
        "Logical coordinates. Y increases down. Use clockwise degrees. Scale and rotate about the origin, then translate.",
      ),
    selection: z.object({ value: text }).strict().optional(),
  })
  .strict();

export type ShapeDefinition = z.infer<typeof shape> | z.infer<typeof rowLabel>;

/**
 * Count the expanded drawing before allocating any instances or vertices.
 * At admission only literal rows are known. Recheck resolved rows on every edit.
 */
export function drawingSize(
  shapes: readonly ShapeDefinition[],
  rowCount: (rows: unknown) => number,
): number {
  let size = 0;
  for (const item of shapes) {
    switch (item.kind) {
      case "group":
        size += 1 + drawingSize(item.shapes, rowCount);
        break;
      case "repeat":
        size += rowCount(item.rows) * (1 + drawingSize(item.shapes, rowCount));
        break;
      case "trace":
        size += 1 + rowCount(item.rows);
        break;
      case "polygon":
      case "polyline":
        size += 1 + item.points.length;
        break;
      default:
        size++;
    }
  }
  return size;
}

export function* drawingMembers(
  shapes: readonly ShapeDefinition[],
  keyedParent = false,
): Generator<{ shape: ShapeDefinition; keyedParent: boolean }> {
  for (const shape of shapes) {
    yield { shape, keyedParent };
    if (shape.kind === "group") {
      yield* drawingMembers(shape.shapes, shape.key !== undefined);
    }
    if (shape.kind === "repeat") yield* drawingMembers(shape.shapes, true);
  }
}
