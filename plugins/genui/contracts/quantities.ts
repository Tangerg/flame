import { DynamicNumberSchema } from "@a2ui/web_core/v1_0";
import {
  compareJSONNumbers,
  ExactNumber,
  isJSONNumber,
  projectNumber,
  type JSONNumber,
} from "@frame/sdk/json";
import { z } from "zod3";

export const numericOperator = z.enum(["gt", "gte", "lt", "lte", "eq", "neq"]);

export function compareQuantities(
  a: unknown,
  b: unknown,
  op: z.infer<typeof numericOperator>,
) {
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
}

// TextField keeps its spelling while editing. Normalize only the comparison
// operand, including forms such as .5 which are valid input but not JSON.
const decimal = /^([+-]?)(?:(\d+)(?:\.(\d*))?|\.(\d+))([eE][+-]?\d+)?$/;

export function quantity(value: unknown): JSONNumber | undefined {
  if (isJSONNumber(value)) return value;
  if (typeof value !== "string") return;
  const match = decimal.exec(value.trim());
  if (!match) return;
  const [, sign, integer = "0", tail, leadingFraction, exponent = ""] = match;
  const fraction = tail ?? leadingFraction;
  return new ExactNumber(
    (sign === "-" ? "-" : "") +
      integer.replace(/^0+(?=\d)/, "") +
      (fraction ? "." + fraction : "") +
      exponent,
  );
}

// Refuse estimates that would silently erase precision in a source decimal.
export function numeric(value: unknown): number | undefined {
  const exact = quantity(value);
  if (exact === undefined) return;
  try {
    return projectNumber(exact);
  } catch (error) {
    if (!(error instanceof RangeError)) throw error;
  }
}

export const operand = z.union([DynamicNumberSchema, z.string(), z.null()]);

export const arithmeticOperator = z.enum([
  "add",
  "subtract",
  "multiply",
  "divide",
  "power",
]);

export function calculate(
  operation: z.infer<typeof arithmeticOperator>,
  left: unknown,
  right: unknown,
): number | null {
  const a = numeric(left);
  const b = numeric(right);
  if (a === undefined || b === undefined) return null;
  let result: number;
  switch (operation) {
    case "add":
      result = a + b;
      break;
    case "subtract":
      result = a - b;
      break;
    case "multiply":
      result = a * b;
      break;
    case "divide":
      result = a / b;
      break;
    case "power":
      result = a ** b;
      break;
  }
  return numeric(result) ?? null;
}
