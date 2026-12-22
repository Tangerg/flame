import {
  A2uiExpressionError,
  computed,
  createFunctionImplementation,
  DataModel,
  getValue,
  type DataContext,
  type Signal,
} from "@a2ui/web_core";
import {
  DynamicBooleanSchema,
  DynamicNumberSchema,
  DynamicStringSchema,
  DynamicValueSchema,
} from "@a2ui/web_core/v1_0";
import { equalJSON, isJSONObject } from "@frame/sdk/json";
import { z } from "zod3";
import { fieldPath, isDraftPath } from "./surfaceData.ts";

// A number TextField edits a string, including an empty string while typing.
const decimal = /^[+-]?(?:\d+(?:\.\d*)?|\.\d+)(?:[Ee][+-]?\d+)?$/;
const operand = z.union([DynamicNumberSchema, z.string()]);
const pair = z.object({ a: operand, b: operand }).strict();
const bounds = { min: operand.optional(), max: operand.optional() };

function bounded(value: number, min: unknown, max: unknown) {
  return Math.min(
    numeric(max) ?? Infinity,
    Math.max(numeric(min) ?? -Infinity, value),
  );
}

function numeric(value: unknown) {
  if (typeof value === "string" && decimal.test(value.trim()))
    value = Number(value);
  if (typeof value === "boolean") return Number(value);
  return typeof value === "number" && Number.isFinite(value)
    ? value
    : undefined;
}

function arithmetic(name: string, calculate: (a: number, b: number) => number) {
  return createFunctionImplementation(
    { name, schema: pair, returnType: "number" },
    ({ a, b }) => calculate(numeric(a) ?? 0, numeric(b) ?? 0),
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
    returnType: "number",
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
    if (!Array.isArray(items)) return 0;
    let result = 0;
    let weights = 0;
    let found = false;
    for (const item of items) {
      const row = isJSONObject(item) ? new DataModel(item) : undefined;
      const value = field ? row?.get<unknown>(field) : item;
      const weight = weightField ? row?.get<unknown>(weightField) : 1;
      if (op === "count") {
        if ((!field || value) && weight) result++;
        continue;
      }
      const amount = numeric(value);
      const factor = numeric(weight);
      if (amount === undefined || !factor) continue;
      const term = amount * factor;
      if (op === "min") result = found ? Math.min(result, term) : term;
      else if (op === "max") result = found ? Math.max(result, term) : term;
      else result += term;
      found = true;
      weights += factor;
    }
    return op === "avg" ? (weights ? result / weights : 0) : result;
  },
);

const groupValidation = createFunctionImplementation(
  {
    name: "areComponentsValid",
    returnType: "boolean",
    description:
      "Check the named inputs in the current data scope. Use their IDs as strings.",
    schema: z.object({ componentIds: z.array(z.string()).min(1) }).strict(),
  },
  ({ componentIds }, context) => {
    const fields = componentIds.map((id) =>
      context.surface?.componentsModel.get(id),
    );
    if (fields.some((field) => !field)) return false;
    const rules: Signal<unknown>[] = [];
    for (const field of fields) {
      const checks = field?.properties["@checks"];
      if (!Array.isArray(checks)) continue;
      for (const check of checks)
        rules.push(context.resolveSignal(check.condition));
    }
    const result = computed(() =>
      rules.every((rule) => {
        const value = getValue(rule);
        return value === true || (isJSONObject(value) && value.valid === true);
      }),
    );
    result.unsubscribe = () => rules.forEach((rule) => rule.unsubscribe?.());
    return result;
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
      // Never share a mutable reference with a read-only source or operation result.
      context.set(target(context, path), structuredClone(value));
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
      const next =
        (typeof current === "number" && Number.isFinite(current)
          ? current
          : 0) + (numeric(delta) ?? 0);
      context.set(key, bounded(next, min, max));
    },
  ),
];

export const expressions = [
  arithmetic("add", (a, b) => a + b),
  arithmetic("subtract", (a, b) => a - b),
  arithmetic("multiply", (a, b) => a * b),
  arithmetic("divide", (a, b) => (b === 0 ? 0 : a / b)),
  createFunctionImplementation(
    {
      name: "round",
      returnType: "number",
      schema: z
        .object({
          value: operand,
          decimals: operand.optional(),
        })
        .strict(),
    },
    ({ value, decimals = 0 }) => {
      const factor = 10 ** bounded(Math.trunc(numeric(decimals) ?? 0), 0, 15);
      return Math.round((numeric(value) ?? 0) * factor) / factor;
    },
  ),
  createFunctionImplementation(
    {
      name: "clamp",
      returnType: "number",
      schema: z.object({ value: operand, ...bounds }).strict(),
    },
    ({ value, min, max }) => {
      const number = numeric(value);
      return number === undefined ? 0 : bounded(number, min, max);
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
      const x = numeric(a),
        y = numeric(b);
      if (x === undefined || y === undefined) return false;
      return {
        gt: x > y,
        gte: x >= y,
        lt: x < y,
        lte: x <= y,
        eq: x === y,
        neq: x !== y,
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
