import type { SQLOutputValue } from "node:sqlite";
import { canonicalJSON, isJSONObject, parseJSON } from "@frame/sdk/json";
import { digestJSON } from "@frame/sdk/node";

const FORM: ReadonlySet<string> = new Set([
  "$ref",
  "type",
  "const",
  "enum",
  "required",
  "items",
  "prefixItems",
  "additionalProperties",
  "allOf",
  "anyOf",
  "oneOf",
]);

// What a schema says about the form of a document. Limits and descriptions do
// not change how a stored document reads.
function formOf(schema: unknown): unknown {
  if (Array.isArray(schema)) return schema.map(formOf);
  if (!isJSONObject(schema)) return schema;
  return Object.fromEntries(
    Object.entries(schema).flatMap(([keyword, value]) => {
      if (keyword === "properties" || keyword === "$defs") {
        return [[keyword, membersOf(value)]];
      }
      return FORM.has(keyword) ? [[keyword, formOf(value)]] : [];
    }),
  );
}

function membersOf(schemas: unknown): unknown {
  return Object.fromEntries(
    Object.entries(schemas as object).map(([name, schema]) => [
      name,
      formOf(schema),
    ]),
  );
}

/**
 * A column that keeps a T as one JSON document. The form that its schema gives
 * to the documents is part of the table's definition, so a database whose
 * documents have another one is refused when it is opened, not when one of them
 * is read.
 */
export class JSONColumn<T> {
  readonly name: string;
  readonly definition: string;

  // The constraint is named after the form, because a comment would not be part
  // of the schema's identity.
  constructor(name: string, schema: unknown) {
    this.name = name;
    this.definition = `${name} TEXT NOT NULL CONSTRAINT "${name} ${digestJSON(formOf(schema))}" CHECK(json_valid(${name}))`;
  }

  /**
   * The type of a column that repeats a text member of the document, for keys
   * and searches.
   */
  member(name: keyof T & string): string {
    return `TEXT GENERATED ALWAYS AS (json_extract(${this.name},'$.${name}')) STORED`;
  }

  /** The argument that stores a value. */
  of(value: T): string {
    return canonicalJSON(value);
  }

  /** The value of a stored document. */
  from(document: SQLOutputValue | undefined): T {
    if (typeof document !== "string") {
      throw new Error("plugin: the column does not hold a document");
    }
    return parseJSON(document) as T;
  }
}
