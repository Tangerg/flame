import { readFileSync } from "node:fs";
import { join } from "node:path";
import Ajv2020 from "ajv/dist/2020";
import { expect, it } from "vitest";
import { WIRE_SAMPLES } from "@flame/runtime-client/testing";

const contract = join(import.meta.dirname, "../../../../runtime/contract");

function read(path: string): unknown {
  return JSON.parse(readFileSync(join(contract, path), "utf8")) as unknown;
}

const ajv = new Ajv2020({ strict: false, allErrors: true });
const bundle = read("schema.json") as { $defs: Record<string, unknown> };
const openrpc = read("openrpc.json") as { methods: { params: unknown[] }[] };
ajv.addSchema(bundle, "schema.json");
ajv.addSchema(openrpc, "openrpc.json");

function schema(ref: string) {
  const validate = ajv.getSchema(ref);
  if (!validate) throw new Error(`Missing published schema ${ref}`);
  return validate;
}

it("compiles every published request and by-name parameter", () => {
  expect(openrpc.methods.length).toBeGreaterThan(0);
  for (const [index, method] of openrpc.methods.entries()) {
    const ref = `openrpc.json#/methods/${index}`;
    schema(`${ref}/x-flame-requestFrame`);
    for (const param of method.params.keys()) {
      schema(`${ref}/params/${param}/schema`);
    }
  }
});

it("compiles every definition in the published bundle", () => {
  const names = Object.keys(bundle.$defs);
  expect(names.length).toBeGreaterThan(0);
  for (const name of names) {
    schema(`schema.json#/$defs/${name}`);
  }
});

it("allows text counts only for non-binary workspace files", () => {
  const validate = schema("schema.json#/$defs/FileChange");
  const change = {
    id: "test",
    path: "tracked.txt",
    kind: "modified",
    staged: true,
    unstaged: false,
    nonUtf8: false,
    addedLines: 1,
    deletedLines: 0,
  };
  expect(validate({ ...change, binary: false })).toBe(true);
  expect(validate({ ...change, binary: true })).toBe(false);
});

it.each(WIRE_SAMPLES)("accepts $file as $shape", ({ file, shape }) => {
  const validate = schema(`schema.json#/$defs/${shape}`);
  expect(validate(read(join("samples", file))), ajv.errorsText(validate.errors)).toBe(true);
});
