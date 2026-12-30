import { isJSONObject, stringifyJSON } from "@frame/sdk/json";

export class InvalidInterface extends Error {
  constructor(message: string, cause?: unknown) {
    super(message, { cause });
  }
}

export class InterfaceLimit extends InvalidInterface {}

export const limits = {
  bytes: 512 * 1024,
  columns: 16,
  horizontalSpace: 1024,
  operations: 32,
  jsonNodes: 20_000,
  jsonDepth: 48,
  followupBytes: 16 * 1024,
};

const encoder = new TextEncoder();

export class ExpressSource {
  #text = "";
  #bytes = 0;
  #spacing = 0;

  extend(text: string) {
    const previous = this.#text;
    this.#text = text;
    if (text.length > limits.bytes) {
      throw new InterfaceLimit("interface exceeds content capacity");
    }
    const suffix = text.slice(previous.length);
    this.#bytes += encoder.encode(suffix).byteLength;
    // UTF-8 uses four bytes for a pair but three for each isolated half.
    if (/^[\uDC00-\uDFFF]/.test(suffix) && /[\uD800-\uDBFF]$/.test(previous)) {
      this.#bytes -= 2;
    }
    if (this.#bytes > limits.bytes) {
      throw new InterfaceLimit("interface exceeds content capacity");
    }

    // The SDK scans horizontal gaps even in unwrapped input. Bound the work
    // before each feed without rewriting whitespace in literal strings.
    for (let i = 0; i < suffix.length; i++) {
      this.#spacing =
        suffix[i] === " " || suffix[i] === "\t" ? this.#spacing + 1 : 0;
      if (this.#spacing > limits.horizontalSpace) {
        throw new InterfaceLimit("interface exceeds horizontal spacing limit");
      }
    }
    return suffix;
  }
}

export function validateStructure(value: unknown): void {
  let nodes = 0;
  function visit(item: unknown, depth: number) {
    if (++nodes > limits.jsonNodes || depth > limits.jsonDepth) {
      throw new InterfaceLimit("interface exceeds structural capacity");
    }
    if (Array.isArray(item)) {
      item.forEach((child) => visit(child, depth + 1));
    } else if (isJSONObject(item)) {
      Object.values(item).forEach((child) => visit(child, depth + 1));
    }
  }
  visit(value, 0);
}

export function validateContentCapacity(value: unknown): void {
  validateStructure(value);
  let content: string;
  try {
    content = stringifyJSON(value);
  } catch (cause) {
    if (cause instanceof TypeError || cause instanceof SyntaxError) {
      throw new InvalidInterface("interface requires exact JSON values", cause);
    }
    throw cause;
  }
  if (encoder.encode(content).byteLength > limits.bytes) {
    throw new InterfaceLimit("interface exceeds content capacity");
  }
}
