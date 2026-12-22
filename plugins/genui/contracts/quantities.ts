import {
  ExactNumber,
  isJSONNumber,
  projectNumber,
  type JSONNumber,
} from "@frame/sdk/json";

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
