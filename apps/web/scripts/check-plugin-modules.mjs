import assert from "node:assert/strict";
import { mkdtemp, readFile, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { buildComponent } from "@flame/component-sdk/build";
import { rolldown } from "rolldown";
import { build } from "vite";

const root = fileURLToPath(new URL("../", import.meta.url));
const dist = resolve(root, "dist");
const html = await readFile(resolve(dist, "index.html"), "utf8");
const map = html.match(/<script\b[^>]*type="importmap"[^>]*>([\s\S]*?)<\/script>/);
assert(map, "the production workbench must publish its shared module import map");
const { imports } = JSON.parse(map[1]);

const directory = await mkdtemp(join(tmpdir(), "flame-host-consumer-"));
try {
  const { graph } = await buildComponent({
    input: resolve(root, "scripts/fixtures/host-consumer.mjs"),
    output: join(directory, "component.js"),
    compiler: rolldown,
  });
  for (const specifier of [...graph.sharedSpecifiers, "@flame/runtime-client"])
    assert.equal(
      typeof imports[specifier],
      "string",
      `missing Host import map entry for ${specifier}`,
    );

  const entry = join(directory, "host.mjs");
  await writeFile(
    entry,
    `
    import { inspect } from "./component.js";
    import { MutationLookupError, OperationFailure } from "@flame/runtime-client";
    import { ExactNumber } from "@frame/sdk/json";
    export { createPortal, createRoot, hydrateRoot, jsx, jsxDEV, jsxs, sharedFragment, useEffect, useState } from "./component.js";
    export function inspectHostValues() {
      const { decoded, ...result } = inspect(
        new MutationLookupError(new Error("reply unavailable")),
        new OperationFailure("not_found", "owner refused"),
        new ExactNumber("1.00"),
      );
      return { ...result, decoded: decoded instanceof ExactNumber };
    }
  `,
  );
  const result = await build({
    configFile: false,
    root,
    logLevel: "error",
    resolve: {
      alias: Object.keys(imports)
        .sort((left, right) => right.length - left.length)
        .map((find) => ({ find, replacement: resolve(dist, imports[find].replace(/^\/+/, "")) })),
    },
    build: { write: false, minify: false, lib: { entry, formats: ["es"] } },
  });
  assert(Array.isArray(result), "the linked consumer must return its ESM output");
  const chunk = result[0].output.find((item) => item.type === "chunk" && item.isEntry);
  assert(chunk, "the linked consumer must emit its entry module");
  assert.deepEqual(chunk.imports, [], "the linked consumer must be executable");
  const consumer = await import(
    "data:text/javascript;base64," + Buffer.from(chunk.code).toString("base64")
  );
  assert.deepEqual(Object.keys(consumer).sort(), [
    "createPortal",
    "createRoot",
    "hydrateRoot",
    "inspectHostValues",
    "jsx",
    "jsxDEV",
    "jsxs",
    "sharedFragment",
    "useEffect",
    "useState",
  ]);
  assert.equal(consumer.sharedFragment, true);
  assert.deepEqual(consumer.inspectHostValues(), {
    unknown: true,
    failure: true,
    validTransport: true,
    refusedTransport: true,
    exact: true,
    source: '{"value":1.00}',
    decoded: true,
    sourceFactory: true,
  });
  console.log("[check-plugin-modules] published author ESM shares the production Host modules");
} finally {
  await rm(directory, { recursive: true, force: true });
}
