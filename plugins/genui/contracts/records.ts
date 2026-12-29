import {
  A2uiExpressionError,
  createFunctionImplementation,
} from "@a2ui/web_core";
import {
  DynamicNumberSchema,
  DynamicStringSchema,
  DynamicValueSchema,
} from "@a2ui/web_core/v1_0";
import {
  compareJSONNumbers,
  equalJSON,
  isJSONObject,
  isJSONNumber,
} from "@frame/sdk/json";
import { z } from "zod3";
import { limits } from "./capacity.ts";
import {
  aggregate,
  angles,
  derive,
  groupBy,
  records,
  sequence,
} from "./projections.ts";
import { compareQuantities, numericOperator, quantity } from "./quantities.ts";
import { fieldPath, jsonResult, rowFields } from "./surfaceData.ts";

export const selectionSchema = z
  .object({
    field: fieldPath.describe(
      "Unique keys matching the selection type. Use nonempty text for IDs or safe integers for samples.",
    ),
    value: DynamicStringSchema.or(DynamicNumberSchema).describe(
      "Bind below /draft. Empty text clears a text key. A numeric key stays selected.",
    ),
  })
  .strict();

export function valueText(value: unknown): string | undefined {
  if (
    isJSONNumber(value) ||
    typeof value === "string" ||
    typeof value === "boolean"
  ) {
    return String(value);
  }
}

export function compareCells(
  a: unknown,
  b: unknown,
  numeric: boolean,
  descending: boolean,
) {
  const left = numeric ? quantity(a) : valueText(a);
  const right = numeric ? quantity(b) : valueText(b);
  if (left === undefined || right === undefined) {
    return Number(left === undefined) - Number(right === undefined);
  }
  const order =
    typeof left === "string" || typeof right === "string"
      ? String(left).localeCompare(String(right))
      : compareJSONNumbers(left, right);
  return descending ? -order : order;
}

export function recordKeys(
  items: readonly unknown[],
  { field, value }: { field: string; value?: string | number },
  read = rowFields(items),
) {
  const keys = new Map<string | number, number>();
  const numeric = typeof value === "number";
  for (const [index, item] of items.entries()) {
    if (!isJSONObject(item)) return;
    const key = read(index, field);
    if (typeof key === "number") {
      if (!numeric || !Number.isSafeInteger(key)) return;
    } else if (numeric || typeof key !== "string" || !key.trim()) {
      return;
    }
    if (keys.has(key)) return;
    keys.set(key, index);
  }
  return keys;
}

function matches(value: unknown, search: string): boolean {
  if (Array.isArray(value)) {
    return value.some((child) => matches(child, search));
  }
  if (isJSONObject(value)) {
    return Object.values(value).some((child) => matches(child, search));
  }
  return !!valueText(value)?.toLocaleLowerCase().includes(search);
}

function contains(items: unknown, value: unknown) {
  return Array.isArray(items) && items.some((item) => equalJSON(item, value));
}

const items = DynamicValueSchema.nullable();
const filterOperator = numericOperator.or(z.enum(["is", "in"]));

// All projections take the source rows as items, including many-to-one groups.
const projections = [
  records,
  derive,
  groupBy,
  createFunctionImplementation(
    {
      name: "search",
      returnType: "any",
      description:
        "Match text in the named fields or the whole row, ignoring case. An empty query keeps every row.",
      schema: z
        .object({
          items,
          query: DynamicStringSchema,
          fields: z.array(fieldPath).min(1).max(limits.columns).optional(),
        })
        .strict(),
    },
    ({ items, query, fields }) => {
      if (!Array.isArray(items) || typeof query !== "string") return null;
      const term = query.trim().toLocaleLowerCase();
      if (!term) return items;
      if (!fields) return items.filter((row) => matches(row, term));
      const read = rowFields(items);
      return items.filter((_, index) =>
        fields.some((field) => matches(read(index, field), term)),
      );
    },
  ),
  createFunctionImplementation(
    {
      name: "filter",
      returnType: "any",
      description:
        "Match a field by exact value (is), choice membership (in), or numeric comparison.",
      schema: z
        .object({
          items,
          field: fieldPath,
          op: filterOperator,
          value: DynamicValueSchema,
        })
        .strict(),
    },
    ({ items, field, op, value }) => {
      if (!Array.isArray(items)) return null;
      const read = rowFields(items);
      return items.filter((_, index) => {
        const cell = read(index, field);
        if (cell === undefined) return false;
        if (op === "is") return equalJSON(cell, value);
        if (op === "in") return contains(value, cell);
        return compareQuantities(cell, value, op);
      });
    },
  ),
  createFunctionImplementation(
    {
      name: "sort",
      returnType: "any",
      description:
        "Stable order. Use quantity for numbers or exact decimals. Missing values sort last.",
      schema: z
        .object({
          items,
          field: fieldPath,
          direction: z.enum(["asc", "desc"]),
          kind: z.enum(["text", "quantity"]),
        })
        .strict(),
    },
    ({ items, field, direction, kind }) => {
      if (!Array.isArray(items)) return null;
      const read = rowFields(items);
      return items
        .map((item, index) => ({ item, value: read(index, field) }))
        .sort((a, b) =>
          compareCells(
            a.value,
            b.value,
            kind === "quantity",
            direction === "desc",
          ),
        )
        .map(({ item }) => item);
    },
  ),
  createFunctionImplementation(
    {
      name: "slice",
      returnType: "any",
      description:
        "Zero-based nonnegative start, exclusive end. Slice after sorting for top results.",
      schema: z
        .object({
          items,
          start: DynamicNumberSchema,
          end: DynamicNumberSchema.optional(),
        })
        .strict(),
    },
    ({ items, start, end }) => {
      if (
        !Array.isArray(items) ||
        typeof start !== "number" ||
        !Number.isSafeInteger(start) ||
        start < 0 ||
        (end !== undefined &&
          (typeof end !== "number" || !Number.isSafeInteger(end) || end < 0))
      ) {
        return null;
      }
      return items.slice(start, end);
    },
  ),
];

const projectionNames = new Set(projections.map(({ name }) => name));

export function sourcePath(rows: unknown): string | undefined {
  if (!isJSONObject(rows)) return;
  const call = rows["@call"];
  const path = rows["@path"];
  if (typeof path === "string") return path;
  if (
    typeof call === "string" &&
    projectionNames.has(call) &&
    isJSONObject(rows.args)
  ) {
    return sourcePath(rows.args.items);
  }
}

export const recordFunctions = [
  ...projections,
  aggregate,
  angles,
  sequence,
  createFunctionImplementation(
    {
      name: "lookup",
      returnType: "any",
      description:
        "Resolve the unique selected record within these rows. Missing selections block actions using them.",
      schema: z.object({ items, selection: selectionSchema }).strict(),
    },
    ({ items, selection }, context) => {
      if (
        Array.isArray(items) &&
        (typeof selection.value === "string" ||
          typeof selection.value === "number")
      ) {
        // A nested edit can mutate the source record in place. Publish the
        // same snapshot used to check its key so dependent signals update.
        const read = rowFields(items);
        const index = recordKeys(items, selection, read)?.get(selection.value);
        if (index !== undefined) return jsonResult(read(index));
      }
      if (context.isActionExecution) {
        throw new A2uiExpressionError(
          "the selected record is unavailable",
          "lookup",
        );
      }
      return null;
    },
  ),
  createFunctionImplementation(
    {
      name: "get",
      returnType: "any",
      description:
        "Read a row-relative field, or null if the record or field is missing.",
      schema: z
        .object({ record: z.record(z.unknown()).nullable(), field: fieldPath })
        .strict(),
    },
    ({ record, field }) =>
      record ? jsonResult(rowFields([record])(0, field) ?? null) : null,
  ),
  createFunctionImplementation(
    {
      name: "contains",
      returnType: "boolean",
      description: "Check whether the array contains the exact value.",
      schema: z.object({ items, value: DynamicValueSchema }).strict(),
    },
    ({ items, value }) => contains(items, value),
  ),
];
