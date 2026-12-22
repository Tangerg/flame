import {
  A2uiExpressionError,
  createFunctionImplementation,
  type DataContext,
} from "@a2ui/web_core";
import {
  DynamicBooleanSchema,
  DynamicNumberSchema,
  DynamicStringSchema,
  DynamicValueSchema,
} from "@a2ui/web_core/v1_0";
import { compareJSONNumbers, equalJSON } from "@frame/sdk/json";
import { z } from "zod3";
import { fieldPath, isDraftPath, rowFields } from "./surfaceData.ts";
import { groupValidation } from "./validation.ts";
import { numeric, quantity } from "./quantities.ts";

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

export const localActions = [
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
      schema: pair.extend({
        op: z.enum(["gt", "gte", "lt", "lte", "eq", "neq"]),
      }),
    },
    ({ a, b, op }) => {
      const x = quantity(a);
      const y = quantity(b);
      if (x === undefined || y === undefined) return false;
      const order = compareJSONNumbers(x, y);
      return {
        gt: order > 0,
        gte: order >= 0,
        lt: order < 0,
        lte: order <= 0,
        eq: order === 0,
        neq: order !== 0,
      }[op];
    },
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
