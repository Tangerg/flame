import {
  A2uiExpressionError,
  MAX_DYNAMIC_CHILD_LIST_SIZE,
  createFunctionImplementation,
} from "@a2ui/web_core";
import { DynamicNumberSchema, DynamicValueSchema } from "@a2ui/web_core/v1_0";
import { isJSONObject, isJSONNumber } from "@frame/sdk/json";
import type { Decimal } from "decimal.js";
import { z } from "zod3";
import { limits, validateContentCapacity } from "./capacity.ts";
import {
  Estimate,
  projectEstimate,
  arithmeticOperator,
  calculate,
  decimalScale,
  decimalTick,
  unary,
  unaryOperator,
  numeric,
  operand,
} from "./quantities.ts";
import { fieldPath, rowFields } from "./surfaceData.ts";

// Keep provenance out of JSON, searchable fields, action payloads and model data.
// Only newly created records get an entry. Sorting and filtering keep identity.
const sources = new WeakMap<object, readonly object[]>();

export function sourceRecords(row: object): readonly object[] {
  return sources.get(row) ?? [row];
}

function projected<T extends object>(row: T, inputs: readonly object[]) {
  sources.set(row, inputs.flatMap(sourceRecords));
  return row;
}

const reduction = z
  .object({
    items: DynamicValueSchema.nullable(),
    op: z.enum(["count", "observed", "sum", "avg", "min", "max"]),
    field: fieldPath.optional(),
    weightField: fieldPath.optional(),
  })
  .strict();

function summarize({
  items,
  op,
  field,
  weightField,
}: z.infer<typeof reduction>) {
  if (!Array.isArray(items)) return null;
  let count = 0;
  let total: Decimal | undefined;
  let weights = new Estimate(0);
  const read = field || weightField ? rowFields(items) : undefined;
  for (const [index, item] of items.entries()) {
    const value = field ? read?.(index, field) : item;
    const weight = weightField ? read?.(index, weightField) : 1;
    if (op === "count") {
      if ((!field || value) && weight) count++;
      continue;
    }
    const amount = typeof value === "boolean" ? Number(value) : numeric(value);
    const factor =
      typeof weight === "boolean" ? Number(weight) : numeric(weight);
    if (amount === undefined || factor === undefined) continue;
    if (op === "observed") {
      count++;
      continue;
    }
    const term = Estimate.mul(amount, factor);
    if (!total) {
      total = term;
    } else if (op === "min") {
      total = Estimate.min(total, term);
    } else if (op === "max") {
      total = Estimate.max(total, term);
    } else {
      total = total.plus(term);
    }
    if (op === "avg") weights = weights.plus(factor);
  }
  if (op === "count" || op === "observed") return count;
  if (!total || (op === "avg" && weights.isZero())) return null;
  return projectEstimate(op === "avg" ? total.div(weights) : total);
}

export const aggregate = createFunctionImplementation(
  {
    name: "aggregate",
    returnType: "any",
    description:
      "Count rows or truthy fields with count. Use observed to count usable measures including zeros. Booleans are 1 or 0. weightField multiplies measures.",
    schema: reduction,
  },
  summarize,
);

const rowOperand = z.union([
  z.object({ field: fieldPath }).strict(),
  ...operand.options,
]);

function result<T>(rows: T[]) {
  validateContentCapacity(rows);
  return rows;
}

const fieldName = fieldPath.refine((name) =>
  /^[a-zA-Z_][a-zA-Z_0-9]*$/.test(name),
);
const columns = z
  .array(fieldName)
  .min(1)
  .max(limits.columns)
  .refine(
    (fields) => new Set(fields).size === fields.length,
    "Column names must be unique.",
  );

export const records = createFunctionImplementation(
  {
    name: "records",
    returnType: "any",
    description:
      "Give a rectangular array of scalar rows unique column names. Use null for a missing cell.",
    schema: z
      .object({ items: reduction.shape.items, fields: columns })
      .strict(),
  },
  ({ items, fields }) => {
    if (!Array.isArray(items)) return null;
    return result(
      items.map((row) => {
        if (
          !Array.isArray(row) ||
          row.length !== fields.length ||
          !row.every(
            (cell) =>
              cell === null ||
              typeof cell === "string" ||
              typeof cell === "boolean" ||
              isJSONNumber(cell),
          )
        ) {
          throw new A2uiExpressionError(
            "records requires one scalar cell per column on every row",
            "records",
          );
        }
        return projected(
          Object.fromEntries(fields.map((field, i) => [field, row[i]])),
          [row],
        );
      }),
    );
  },
);

export const derive = createFunctionImplementation(
  {
    name: "derive",
    returnType: "any",
    description:
      'Append a new numeric field per row. Operands are numbers, bindings or {field:"price"}.',
    schema: z
      .object({
        items: reduction.shape.items,
        name: fieldName,
        op: z.enum([...arithmeticOperator.options, ...unaryOperator.options]),
        a: rowOperand,
        b: rowOperand.optional(),
      })
      .strict(),
  },
  ({ items, name, op, a, b }) => {
    if (!Array.isArray(items)) return null;
    const read = rowFields(items);
    const single = unaryOperator.safeParse(op);
    if (single.success !== (b === undefined)) {
      throw new A2uiExpressionError(
        "derive operands must match the operation",
        "derive",
      );
    }
    function value(
      index: number,
      input: z.infer<typeof rowOperand> | undefined,
    ) {
      return input && typeof input === "object" && "field" in input
        ? read(index, input.field)
        : input;
    }
    const operator = single.success
      ? { unary: single.data }
      : { binary: arithmeticOperator.parse(op) };
    function estimate(index: number) {
      const left = value(index, a);
      return operator.unary
        ? unary(operator.unary, left)
        : calculate(operator.binary, left, value(index, b));
    }
    return result(
      items.map((row, i) => {
        if (!isJSONObject(row) || Object.hasOwn(row, name)) {
          throw new A2uiExpressionError(
            "derive requires records and a fresh field name",
            "derive",
          );
        }
        return projected({ ...row, [name]: estimate(i) }, [row]);
      }),
    );
  },
);

export const groupBy = createFunctionImplementation(
  {
    name: "groupBy",
    returnType: "any",
    description:
      "Group by a nonempty text field in first-seen order. Returns key and value per group.",
    schema: z
      .object({
        items: reduction.shape.items,
        by: fieldPath,
        op: reduction.shape.op,
        field: reduction.shape.field,
        weightField: reduction.shape.weightField,
      })
      .strict(),
  },
  ({ items, by, ...options }) => {
    if (!Array.isArray(items)) return null;
    const read = rowFields(items);
    const groups = new Map<string, object[]>();
    for (const [index, row] of items.entries()) {
      const key = read(index, by);
      if (!isJSONObject(row) || typeof key !== "string" || !key.trim()) {
        throw new A2uiExpressionError(
          "groupBy requires a nonempty text key for every record",
          "groupBy",
        );
      }
      const group = groups.get(key);
      if (group) {
        group.push(row);
      } else {
        groups.set(key, [row]);
      }
    }
    return result(
      Array.from(groups, ([key, rows]) =>
        projected({ key, value: summarize({ ...options, items: rows }) }, rows),
      ),
    );
  },
);

function validLength(length: number) {
  return (
    Number.isSafeInteger(length) &&
    length > 0 &&
    length <= MAX_DYNAMIC_CHILD_LIST_SIZE &&
    1 + length * 2 <= limits.jsonNodes
  );
}

export const angles = createFunctionImplementation(
  {
    name: "angles",
    returnType: "any",
    description:
      "Divide one turn into count evenly spaced angles in degrees, starting at offset modulo 360. Each record has value. Excludes the repeated endpoint.",
    schema: z
      .object({
        count: DynamicNumberSchema,
        offset: DynamicNumberSchema.optional(),
      })
      .strict(),
  },
  ({ count, offset = 0 }) => {
    if (
      typeof count !== "number" ||
      !validLength(count) ||
      typeof offset !== "number" ||
      !Number.isFinite(offset)
    ) {
      return null;
    }
    const start = offset % 360;
    return result(
      Array.from({ length: count }, (_, index) => ({
        value: start + (360 * index) / count,
      })),
    );
  },
);

export const sequence = createFunctionImplementation(
  {
    name: "sequence",
    returnType: "any",
    description:
      "Sample a decimal range by a nonzero step, including the end if reached. Returns records with a numeric value.",
    schema: z
      .object({
        start: DynamicNumberSchema,
        end: DynamicNumberSchema,
        step: DynamicNumberSchema.optional(),
      })
      .strict(),
  },
  ({ start, end, step = 1 }) => {
    if (
      typeof start !== "number" ||
      typeof end !== "number" ||
      typeof step !== "number" ||
      !step
    ) {
      return null;
    }
    const unit = decimalScale(start, end, step);
    const first = decimalTick(start, unit);
    const last = decimalTick(end, unit);
    const stride = decimalTick(step, unit);
    if (first === undefined || last === undefined || !stride) return null;
    const distance = last - first;
    const length = Math.floor(distance / stride) + 1;
    if (!Number.isSafeInteger(distance) || !validLength(length)) {
      return null;
    }
    const rows = [];
    for (let index = 0; index < length; index++) {
      const tick = first + index * stride;
      const value = tick / unit;
      if (decimalTick(value, unit) !== tick) return null;
      rows.push({ value });
    }
    return result(rows);
  },
);
