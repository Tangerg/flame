import { DynamicNumberSchema } from "@a2ui/web_core/v1_0";
import {
  compareJSONNumbers,
  ExactNumber,
  isJSONNumber,
  projectNumber,
  type JSONNumber,
} from "@frame/sdk/json";
import { Decimal } from "decimal.js";
import { z } from "zod3";

// Two finite JS operands can contribute 17 significant digits each. Keep
// decimal intermediates local to GenUI, including sums of priced rows.
export const Estimate = Decimal.clone({
  precision: 34,
  modulo: Decimal.EUCLID,
});

export function projectEstimate(value: Decimal): number | null {
  const projected = value.toNumber();
  if (projected === 0 && !value.isZero()) return null;
  return numeric(projected) ?? null;
}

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

/** Refuse estimates that would silently erase precision in a source decimal. */
export function numeric(value: unknown): number | undefined {
  const exact = quantity(value);
  if (exact === undefined) return;
  try {
    return projectNumber(exact);
  } catch (error) {
    if (!(error instanceof RangeError)) throw error;
  }
}

function decimals(n: number) {
  const [digits, exponent] = String(n).split("e");
  return Math.max(
    0,
    (digits!.split(".")[1]?.length ?? 0) - Number(exponent ?? 0),
  );
}

export function decimalScale(...values: number[]) {
  return 10 ** Math.max(...values.map(decimals));
}

/** Recover a tick only when the decimal grid represents the input exactly. */
export function decimalTick(value: number, scale: number) {
  const tick = Math.round(value * scale);
  if (Number.isSafeInteger(tick) && tick / scale === value) return tick;
}

export const operand = z.union([DynamicNumberSchema, z.string(), z.null()]);

export const arithmeticOperator = z.enum([
  "add",
  "subtract",
  "multiply",
  "divide",
  "power",
  "min",
  "max",
  "mod",
  "atan2Deg",
]);

export const unaryOperator = z.enum([
  "abs",
  "floor",
  "ceil",
  "sqrt",
  "sinDeg",
  "cosDeg",
]);

export function unary(
  operation: z.infer<typeof unaryOperator>,
  value: unknown,
): number | null {
  const n = numeric(value);
  if (n === undefined) return null;
  switch (operation) {
    case "abs":
      return Math.abs(n);
    case "floor":
      return Math.floor(n);
    case "ceil":
      return Math.ceil(n);
    case "sqrt":
      return n < 0 ? null : Math.sqrt(n);
    case "sinDeg":
    case "cosDeg": {
      const degrees = n % 360;
      const radians = (degrees * Math.PI) / 180;
      if (operation === "sinDeg") {
        return degrees % 180 === 0 ? 0 : Math.sin(radians);
      }
      return Math.abs(degrees % 180) === 90 ? 0 : Math.cos(radians);
    }
  }
}

export function calculate(
  operation: z.infer<typeof arithmeticOperator>,
  left: unknown,
  right: unknown,
): number | null {
  const a = numeric(left);
  const b = numeric(right);
  if (a === undefined || b === undefined) return null;
  switch (operation) {
    case "add":
      return projectEstimate(Estimate.add(a, b));
    case "subtract":
      return projectEstimate(Estimate.sub(a, b));
    case "multiply":
      return projectEstimate(Estimate.mul(a, b));
    case "divide":
      return b === 0 ? null : projectEstimate(Estimate.div(a, b));
    case "min":
      return Math.min(a, b);
    case "max":
      return Math.max(a, b);
    case "mod":
      return b <= 0 ? null : projectEstimate(Estimate.mod(a, b));
    case "atan2Deg":
      if (a === 0 && b === 0) return null;
      return (Math.atan2(a, b) * 180) / Math.PI;
    case "power":
      if (Number.isInteger(b)) return projectEstimate(Estimate.pow(a, b));
      return numeric(a ** b) ?? null;
  }
}
