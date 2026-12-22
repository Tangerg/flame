import {
  A2uiExpressionError,
  MAX_DYNAMIC_CHILD_LIST_SIZE,
  createFunctionImplementation,
  type DataContext,
} from "@a2ui/web_core";
import {
  DynamicBooleanSchema,
  DynamicNumberSchema,
  DynamicStringSchema,
  DynamicValueSchema,
} from "@a2ui/web_core/v1_0";
import { equalJSON, isJSONObject } from "@frame/sdk/json";
import { z } from "zod3";
import { fieldPath, isDraftPath, rowFields } from "./surfaceData.ts";
import { groupValidation, hasUnfinishedEdit } from "./validation.ts";
import { validateContentCapacity } from "./capacity.ts";
import { recordKeys } from "./records.ts";
import { compareQuantities, numeric, numericOperator } from "./quantities.ts";

const operand = z.union([DynamicNumberSchema, z.string(), z.null()]);
const pair = z.object({ a: operand, b: operand }).strict();
const bounds = { min: operand.optional(), max: operand.optional() };

function bounded(value: number, min: unknown, max: unknown) {
  const lower = min === undefined ? -Infinity : numeric(min);
  const upper = max === undefined ? Infinity : numeric(max);
  if (lower === undefined || upper === undefined || lower > upper) return null;
  return Math.min(upper, Math.max(lower, value));
}

function arithmetic(name: string, calculate: (a: number, b: number) => number) {
  return createFunctionImplementation(
    {
      name,
      schema: pair,
      returnType: "any",
      description: "A numeric estimate or null when unavailable.",
    },
    ({ a, b }) => {
      const x = numeric(a);
      const y = numeric(b);
      return x === undefined || y === undefined
        ? null
        : (numeric(calculate(x, y)) ?? null);
    },
  );
}

function dateComparison(
  name: string,
  compare: (a: string, b: string) => boolean,
) {
  const schema = z
    .object({ a: DynamicStringSchema, b: DynamicStringSchema })
    .strict();
  function isDate(value: unknown): value is string {
    if (typeof value !== "string" || !/^\d{4}-\d\d-\d\d$/.test(value))
      return false;
    const time = Date.parse(value);
    return (
      Number.isFinite(time) && new Date(time).toISOString().startsWith(value)
    );
  }
  return createFunctionImplementation(
    {
      name,
      schema,
      returnType: "boolean",
      description: "Compare valid ISO calendar dates (YYYY-MM-DD).",
    },
    ({ a, b }) => isDate(a) && isDate(b) && compare(a, b),
  );
}

const aggregate = createFunctionImplementation(
  {
    name: "aggregate",
    returnType: "any",
    description:
      "Reduce items by row-relative field. Count truthy fields or multiply numeric values by weightField. Booleans count as 1 or 0.",
    schema: z
      .object({
        items: DynamicValueSchema,
        op: z.enum(["count", "sum", "avg", "min", "max"]),
        field: fieldPath.optional(),
        weightField: fieldPath.optional(),
      })
      .strict(),
  },
  ({ items, op, field, weightField }) => {
    if (!Array.isArray(items)) return null;
    let result = 0;
    let weights = 0;
    let found = false;
    const read = field || weightField ? rowFields(items) : undefined;
    for (const [index, item] of items.entries()) {
      const value = field ? read?.(index, field) : item;
      const weight = weightField ? read?.(index, weightField) : 1;
      if (op === "count") {
        if ((!field || value) && weight) result++;
        continue;
      }
      const amount =
        typeof value === "boolean" ? Number(value) : numeric(value);
      const factor =
        typeof weight === "boolean" ? Number(weight) : numeric(weight);
      if (amount === undefined || factor === undefined) continue;
      const term = amount * factor;
      if (op === "min") result = found ? Math.min(result, term) : term;
      else if (op === "max") result = found ? Math.max(result, term) : term;
      else result += term;
      found = true;
      weights += factor;
    }
    if (op === "count") return result;
    if (!found) return null;
    return numeric(op === "avg" ? result / weights : result) ?? null;
  },
);

const action = {
  allowedCallers: "rendererOnly",
  requiresUserActivation: true,
  returnType: "void",
} as const;

function target(context: DataContext, path: string) {
  const resolved = context.resolvePath(path);
  if (!isDraftPath(resolved) || !context.isActionExecution)
    throw new A2uiExpressionError("expected a button action below /draft");
  return resolved;
}

export const draftListPath = fieldPath.refine(
  (path) => /^\/draft\/[^/~]+$/.test(path),
  "Use a named list immediately below /draft.",
);

function list(context: DataContext, path: string) {
  const items = context.dataModel.get<unknown>(target(context, path));
  const keys = Array.isArray(items) && recordKeys(items, "id");
  if (!Array.isArray(items) || !keys)
    throw new A2uiExpressionError(
      "expected a draft list with unique string ids",
    );
  return { items, keys };
}

function editPosition(
  context: DataContext,
  path: string,
  id: unknown,
  direction?: "up" | "down",
) {
  const { items, keys } = list(context, path);
  const index = typeof id === "string" ? keys.get(id) : undefined;
  if (index === undefined)
    throw new A2uiExpressionError("the selected list item is unavailable");
  if (hasUnfinishedEdit(context.dataModel, path))
    throw new A2uiExpressionError("finish the pending list edit", undefined, {
      unfinished: true,
    });
  const next = items.slice();
  const [item] = next.splice(index, 1);
  if (direction) {
    const to = index + (direction === "up" ? -1 : 1);
    if (to < 0 || to >= items.length) return;
    next.splice(to, 0, item);
  }
  context.set(path, next);
}

const keyedItem = z
  .object({ path: draftListPath, id: DynamicStringSchema })
  .strict();
export const listActions = [
  createFunctionImplementation(
    {
      ...action,
      name: "append",
      description:
        "Append a record to a draft list. The renderer supplies its stable id.",
      schema: z
        .object({ path: draftListPath, item: z.record(z.unknown()) })
        .strict(),
    },
    ({ path, item }, context) => {
      const { items } = list(context, path);
      if (
        Object.hasOwn(item, "id") ||
        items.length >= MAX_DYNAMIC_CHILD_LIST_SIZE
      )
        throw new A2uiExpressionError("cannot append this list item", "append");
      const next = [...items, { ...item, id: crypto.randomUUID() }];
      const draft = context.dataModel.get<unknown>("/draft");
      if (!isJSONObject(draft)) throw new A2uiExpressionError("missing draft");
      validateContentCapacity({
        ...draft,
        [path.slice("/draft/".length)]: next,
      });
      context.set(path, next);
    },
  ),
  createFunctionImplementation(
    {
      ...action,
      name: "remove",
      description: "Remove the draft item with the given id.",
      schema: keyedItem,
    },
    ({ path, id }, context) => editPosition(context, path, id),
  ),
  createFunctionImplementation(
    {
      ...action,
      name: "move",
      description: "Move a draft item one position by id.",
      schema: keyedItem.extend({ direction: z.enum(["up", "down"]) }),
    },
    ({ path, id, direction }, context) =>
      editPosition(context, path, id, direction),
  ),
];

export const localActions = [
  ...listActions,
  createFunctionImplementation(
    {
      ...action,
      name: "setValue",
      schema: z.object({ path: fieldPath, value: DynamicValueSchema }).strict(),
    },
    ({ path, value }, context) => {
      context.set(target(context, path), value);
    },
  ),
  createFunctionImplementation(
    {
      ...action,
      name: "toggleValue",
      schema: z.object({ path: fieldPath }).strict(),
    },
    ({ path }, context) => {
      const key = target(context, path);
      context.set(key, !context.dataModel.get(key));
    },
  ),
  createFunctionImplementation(
    {
      ...action,
      name: "adjustValue",
      schema: z
        .object({
          path: fieldPath,
          delta: operand,
          ...bounds,
        })
        .strict(),
    },
    ({ path, delta, min, max }, context) => {
      const key = target(context, path);
      const current = context.dataModel.get<unknown>(key);
      const value = numeric(current);
      const step = numeric(delta);
      const next =
        value !== undefined && step !== undefined
          ? numeric(value + step)
          : undefined;
      const result = next === undefined ? null : bounded(next, min, max);
      if (result === null)
        throw new A2uiExpressionError(
          "cannot adjust an unavailable number",
          "adjustValue",
        );
      context.set(key, typeof current === "string" ? String(result) : result);
    },
  ),
];

export const expressions = [
  arithmetic("add", (a, b) => a + b),
  arithmetic("subtract", (a, b) => a - b),
  arithmetic("multiply", (a, b) => a * b),
  arithmetic("divide", (a, b) => a / b),
  createFunctionImplementation(
    {
      name: "round",
      returnType: "any",
      schema: z
        .object({
          value: operand,
          decimals: operand.optional(),
        })
        .strict(),
    },
    ({ value, decimals = 0 }) => {
      const amount = numeric(value);
      const digits = numeric(decimals);
      if (amount === undefined || digits === undefined) return null;
      const factor = 10 ** Math.min(15, Math.max(0, Math.trunc(digits)));
      return numeric(Math.round(amount * factor) / factor) ?? null;
    },
  ),
  createFunctionImplementation(
    {
      name: "clamp",
      returnType: "any",
      schema: z.object({ value: operand, ...bounds }).strict(),
    },
    ({ value, min, max }) => {
      const number = numeric(value);
      return number === undefined ? null : bounded(number, min, max);
    },
  ),
  aggregate,
  createFunctionImplementation(
    {
      name: "compare",
      returnType: "boolean",
      schema: pair.extend({ op: numericOperator }),
    },
    ({ a, b, op }) => compareQuantities(a, b, op),
  ),
  createFunctionImplementation(
    {
      name: "equals",
      returnType: "boolean",
      schema: z
        .object({ a: DynamicValueSchema, b: DynamicValueSchema })
        .strict(),
    },
    ({ a, b }) => equalJSON(a, b),
  ),
  createFunctionImplementation(
    {
      name: "select",
      returnType: "any",
      schema: z
        .object({
          condition: DynamicBooleanSchema,
          then: DynamicValueSchema,
          else: DynamicValueSchema,
        })
        .strict(),
    },
    (args) => (args.condition === true ? args.then : args.else),
  ),
  dateComparison("dateEquals", (a, b) => a === b),
  dateComparison("dateIsBefore", (a, b) => a < b),
  dateComparison("dateIsBeforeOrEqual", (a, b) => a <= b),
  groupValidation,
];
