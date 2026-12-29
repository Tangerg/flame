import {
  A2uiExpressionError,
  MAX_DYNAMIC_CHILD_LIST_SIZE,
  createFunctionImplementation,
  type DataContext,
} from "@a2ui/web_core";
import {
  DynamicBooleanSchema,
  DynamicStringSchema,
  DynamicValueSchema,
} from "@a2ui/web_core/v1_0";
import { equalJSON, isJSONObject } from "@frame/sdk/json";
import { z } from "zod3";
import { fieldPath, isDraftPath, jsonResult } from "./surfaceData.ts";
import { groupValidation, hasUnfinishedEdit, restoreDraft } from "./form.ts";
import { validateContentCapacity } from "./capacity.ts";
import { recordKeys } from "./records.ts";
import {
  Estimate,
  projectEstimate,
  arithmeticOperator,
  calculate,
  unary,
  unaryOperator,
  compareQuantities,
  numeric,
  numericOperator,
  operand,
} from "./quantities.ts";

const pair = z.object({ a: operand, b: operand }).strict();
const bounds = { min: operand.optional(), max: operand.optional() };

function bounded(value: number, min: unknown, max: unknown) {
  const lower = min === undefined ? -Infinity : numeric(min);
  const upper = max === undefined ? Infinity : numeric(max);
  if (lower === undefined || upper === undefined || lower > upper) return null;
  return Math.min(upper, Math.max(lower, value));
}

function calendarDay(value: unknown) {
  if (typeof value !== "string" || !/^\d{4}-\d\d-\d\d$/.test(value)) return;
  const time = Date.parse(value);
  if (Number.isFinite(time) && new Date(time).toISOString().startsWith(value)) {
    return time;
  }
}

const dayMs = 86_400_000;

function dateComparison(
  name: string,
  compare: (a: number, b: number) => boolean,
) {
  return createFunctionImplementation(
    {
      name,
      schema: dates,
      returnType: "boolean",
      description: "Compare ISO calendar dates (YYYY-MM-DD).",
    },
    ({ a, b }) => {
      const start = calendarDay(a);
      const end = calendarDay(b);
      return start !== undefined && end !== undefined && compare(start, end);
    },
  );
}

const dates = z
  .object({ a: DynamicStringSchema, b: DynamicStringSchema })
  .strict();

const action = {
  allowedCallers: "rendererOnly",
  requiresUserActivation: true,
  returnType: "void",
} as const;

function target(context: DataContext, path: string) {
  const resolved = context.resolvePath(path);
  if (!isDraftPath(resolved) || !context.isActionExecution) {
    throw new A2uiExpressionError("expected a button action below /draft");
  }
  return resolved;
}

export const draftListPath = fieldPath.refine(
  (path) => /^\/draft\/[^/~]+$/.test(path),
  "Use a named list immediately below /draft.",
);

function list(context: DataContext, path: string) {
  const items = context.dataModel.get<unknown>(target(context, path));
  const keys = Array.isArray(items) && recordKeys(items, { field: "id" });
  if (!Array.isArray(items) || !keys) {
    throw new A2uiExpressionError(
      "expected a draft list with unique string ids",
    );
  }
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
  if (index === undefined) {
    throw new A2uiExpressionError("the selected list item is unavailable");
  }
  if (hasUnfinishedEdit(context.dataModel, path)) {
    throw new A2uiExpressionError("finish the pending list edit", undefined, {
      unfinishedList: path,
    });
  }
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
      ) {
        throw new A2uiExpressionError("cannot append this list item", "append");
      }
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

export const resetDraft = createFunctionImplementation(
  {
    ...action,
    name: "resetDraft",
    description:
      "Restore this form's final default values and discard unfinished edits.",
    schema: z.object({}).strict(),
  },
  (_, context) => {
    if (!context.isActionExecution) {
      throw new A2uiExpressionError("reset requires a button action");
    }
    restoreDraft(context.dataModel);
  },
);

export const localActions = [
  resetDraft,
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
      const next = calculate("add", current, delta);
      const result = next === null ? null : bounded(next, min, max);
      if (result === null) {
        throw new A2uiExpressionError(
          "cannot adjust an unavailable number",
          "adjustValue",
        );
      }
      context.set(key, typeof current === "string" ? String(result) : result);
    },
  ),
];

export const expressions = [
  ...arithmeticOperator.options.map((name) =>
    createFunctionImplementation(
      {
        name,
        schema: pair,
        returnType: "any",
        description: "A numeric estimate or null when unavailable.",
      },
      ({ a, b }) => calculate(name, a, b),
    ),
  ),
  ...unaryOperator.options.map((name) =>
    createFunctionImplementation(
      {
        name,
        returnType: "any",
        schema: z.object({ value: operand }).strict(),
      },
      ({ value }) => unary(name, value),
    ),
  ),
  createFunctionImplementation(
    {
      name: "lerp",
      returnType: "any",
      schema: pair.extend({ t: operand }),
    },
    ({ a, b, t }) => {
      const x = numeric(a),
        y = numeric(b),
        f = numeric(t);
      if (
        x === undefined ||
        y === undefined ||
        f === undefined ||
        f < 0 ||
        f > 1
      ) {
        return null;
      }
      return projectEstimate(
        Estimate.sub(1, f).times(x).plus(Estimate.mul(f, y)),
      );
    },
  ),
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
      const places = Math.min(15, Math.max(0, Math.trunc(digits)));
      return projectEstimate(
        new Estimate(amount).toDecimalPlaces(places, Estimate.ROUND_HALF_CEIL),
      );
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
      // The SDK resolves both branches before calling us. A missing field in
      // the unselected branch must not invalidate the selected value.
      schema: z
        .object({
          condition: DynamicBooleanSchema,
          then: DynamicValueSchema.nullable(),
          else: DynamicValueSchema.nullable(),
        })
        .strict(),
    },
    (args) => jsonResult(args.condition === true ? args.then : args.else),
  ),
  dateComparison("dateEquals", (a, b) => a === b),
  dateComparison("dateIsBefore", (a, b) => a < b),
  dateComparison("dateIsBeforeOrEqual", (a, b) => a <= b),
  createFunctionImplementation(
    {
      name: "daysBetween",
      returnType: "any",
      description:
        "Signed calendar days from a to b, or null for invalid dates.",
      schema: dates,
    },
    ({ a, b }) => {
      const start = calendarDay(a);
      const end = calendarDay(b);
      return start === undefined || end === undefined
        ? null
        : (end - start) / dayMs;
    },
  ),
  createFunctionImplementation(
    {
      name: "addDays",
      returnType: "any",
      description: "Shift an ISO calendar date by a whole number of days.",
      schema: z.object({ date: DynamicStringSchema, days: operand }).strict(),
    },
    ({ date, days }) => {
      const start = calendarDay(date);
      const offset = numeric(days);
      if (
        start === undefined ||
        offset === undefined ||
        !Number.isSafeInteger(offset)
      ) {
        return null;
      }
      const result = new Date(start + offset * dayMs);
      const year = result.getUTCFullYear();
      return year >= 0 && year <= 9999
        ? result.toISOString().slice(0, 10)
        : null;
    },
  ),
  groupValidation,
];
