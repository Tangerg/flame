import assert from "node:assert/strict";
import {
  mkdir,
  mkdtemp,
  readdir,
  readFile,
  rm,
  writeFile,
} from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { test } from "node:test";
import { fileURLToPath, pathToFileURL } from "node:url";
import { rolldown } from "rolldown";
import { parseSync } from "rolldown/utils";
import { buildComponent } from "./build.mjs";
import profile from "./runtime-profile.generated.json" with { type: "json" };

test("verifies a declared entry before replacing its published files", async () => {
  const directory = await mkdtemp(join(tmpdir(), "flame-component-publish-"));
  try {
    const input = join(directory, "source.js");
    const resources = join(directory, "resources");
    const output = join(resources, "published.js");
    const graph = join(resources, profile.moduleGraph.filename);
    await mkdir(resources);
    const declaration = join(resources, "declaration.json");
    await writeFile(declaration, '{"components":[{"entry":"published.js"}]}');
    const build = {
      input,
      output,
      compiler: rolldown,
      expectedExports: ["component"],
    };
    await writeFile(input, "export const component = 1;");
    await buildComponent(build);
    const previous = await Promise.all([
      readFile(output),
      readFile(graph),
      readFile(declaration),
    ]);
    const descriptor = JSON.parse(previous[1]);
    assert.equal(descriptor.entry, "published.js");
    await buildComponent({ ...build, check: true });

    await writeFile(input, "export const unrelated = 2;");
    await assert.rejects(
      buildComponent(build),
      /exports must match declared contributions/,
    );
    await writeFile(input, "export const component = 2;");
    await assert.rejects(
      buildComponent({ ...build, check: true }),
      /component output differs/,
    );
    assert.deepEqual(
      await Promise.all([
        readFile(output),
        readFile(graph),
        readFile(declaration),
      ]),
      previous,
    );

    await buildComponent(build);
    await buildComponent({ ...build, check: true });
    assert.notDeepEqual(await readFile(output), previous[0]);
    assert.deepEqual(await readFile(declaration), previous[2]);
  } finally {
    await rm(directory, { recursive: true, force: true });
  }
});

test("restores the entry when the graph cannot be published", async () => {
  const directory = await mkdtemp(join(tmpdir(), "flame-component-rollback-"));
  try {
    const input = join(directory, "source.js");
    const resources = join(directory, "resources");
    const output = join(resources, "component.js");
    const graph = join(resources, profile.moduleGraph.filename);
    const build = { input, output, compiler: rolldown };
    await writeFile(input, "export const component = 1;");
    await buildComponent(build);
    const previous = await readFile(output);
    await rm(graph);
    await mkdir(graph);
    await writeFile(join(graph, "owner.txt"), "fixture");

    await writeFile(input, "export const component = 2;");
    await assert.rejects(
      buildComponent(build),
      (error) => error.dest === graph,
    );
    assert.deepEqual(await readFile(output), previous);
    assert.equal(await readFile(join(graph, "owner.txt"), "utf8"), "fixture");
    assert.deepEqual(
      (await readdir(resources)).sort(),
      ["component.js", profile.moduleGraph.filename].sort(),
    );
  } finally {
    await rm(directory, { recursive: true, force: true });
  }
});

test("captures private raw text without evaluating its imports or fetching another module", async () => {
  const directory = await mkdtemp(join(tmpdir(), "flame-component-text-"));
  try {
    const source =
      '\uFEFFthrow new Error("not executable text: 中文🙂");\r\nimport("unavailable");\n';
    await writeFile(join(directory, "private.js"), source);
    const input = join(directory, "entry.js");
    await writeFile(
      input,
      'export { default as source } from "./private.js?raw";',
    );
    const output = join(directory, "output");
    await buildComponent({
      input,
      output: join(output, "component.js"),
      compiler: rolldown,
    });
    const bytes = await readFile(join(output, "component.js"));
    const component = await import(
      `data:text/javascript;base64,${bytes.toString("base64")}`
    );
    assert.equal(component.source, source);
  } finally {
    await rm(directory, { recursive: true, force: true });
  }
});

test("refuses invalid UTF-8 text instead of changing its captured contents", async () => {
  const directory = await mkdtemp(join(tmpdir(), "flame-component-text-"));
  try {
    await writeFile(join(directory, "private.js"), Buffer.from([0xff]));
    const input = join(directory, "entry.js");
    await writeFile(
      input,
      'export { default as source } from "./private.js?raw";',
    );
    await assert.rejects(
      buildComponent({
        input,
        output: join(directory, "output/component.js"),
        compiler: rolldown,
      }),
      /encoded data was not valid|encoding utf-8/i,
    );
  } finally {
    await rm(directory, { recursive: true, force: true });
  }
});

test("builds private resources for the shared Host target and preserves disposal", async () => {
  const directory = await mkdtemp(join(tmpdir(), "flame-component-target-"));
  try {
    await writeFile(join(directory, "package.json"), '{"type":"module"}');
    await writeFile(
      join(directory, "resource.ts"),
      `export function inspect() {
        const events = [];
        {
          using resource = { [Symbol.dispose]() { events.push("released"); } };
          events.push("used");
        }
        return events;
      }`,
    );
    const input = join(directory, "entry.ts");
    await writeFile(
      input,
      'export const inspect = () => import("./resource.ts").then(module => module.inspect());',
    );
    const output = join(directory, "output");
    const targets = [];
    await buildComponent({
      input,
      output: join(output, "component.js"),
      compiler(options) {
        targets.push(options.transform.target);
        return rolldown(options);
      },
    });
    assert.deepEqual(targets, [profile.browserTargets]);
    const emitted = join(output, "component.js");
    const source = await readFile(emitted, "utf8");
    const parsed = parseSync(emitted, source, { lang: "js" });
    assert.deepEqual(parsed.errors, []);
    const component = await import(pathToFileURL(emitted));
    assert.deepEqual(await component.inspect(), ["used", "released"]);
  } finally {
    await rm(directory, { recursive: true, force: true });
  }
});

test("published components preserve the Host's Runtime error and exact JSON instances", async () => {
  const directory = await mkdtemp(join(tmpdir(), "flame-component-runtime-"));
  try {
    await writeFile(join(directory, "package.json"), '{"type":"module"}');
    const runtimeEntry = fileURLToPath(
      import.meta.resolve("@flame/runtime-client"),
    );
    const jsonDirectory = join(directory, "node_modules/@frame/sdk");
    await mkdir(jsonDirectory, { recursive: true });
    await buildComponent({
      input: fileURLToPath(import.meta.resolve("@frame/sdk/json")),
      output: join(jsonDirectory, "component.js"),
      compiler: rolldown,
    });
    await writeFile(
      join(jsonDirectory, "package.json"),
      JSON.stringify({
        type: "module",
        exports: { "./json": "./component.js" },
      }),
    );
    const hostSource = join(directory, "host.ts");
    await writeFile(
      hostSource,
      `export * from ${JSON.stringify(runtimeEntry)};`,
    );
    const hostDirectory = join(directory, "node_modules/@flame/runtime-client");
    await mkdir(hostDirectory, { recursive: true });
    await buildComponent({
      input: hostSource,
      output: join(hostDirectory, "component.js"),
      compiler: rolldown,
    });
    await writeFile(
      join(hostDirectory, "package.json"),
      JSON.stringify({
        type: "module",
        exports: { ".": "./component.js" },
      }),
    );
    const input = join(directory, "entry.ts");
    await writeFile(
      input,
      `
        import { mutationSettlementIsUnknown, OperationFailure } from "@flame/runtime-client";
        import { isJSONNumber, parseJSON, stringifyJSON } from "@frame/sdk/json";
        export function inspect(unknown, failure, value) {
          const source = stringifyJSON({ value });
          return {
            unknown: mutationSettlementIsUnknown(unknown),
            failure: failure instanceof OperationFailure,
            exact: isJSONNumber(value),
            source,
            decoded: parseJSON(source).value,
          };
        }
      `,
    );
    const output = join(directory, "output");
    await buildComponent({
      input,
      output: join(output, "component.js"),
      compiler: rolldown,
    });
    const host = await import(
      pathToFileURL(join(hostDirectory, "component.js"))
    );
    const hostJSON = await import(
      pathToFileURL(join(jsonDirectory, "component.js"))
    );
    const component = await import(pathToFileURL(join(output, "component.js")));
    const result = component.inspect(
      new host.MutationLookupError(new Error("reply unavailable")),
      new host.OperationFailure("not_found", "owner refused"),
      new hostJSON.ExactNumber("1.00"),
    );
    assert.equal(result.unknown, true);
    assert.equal(result.failure, true);
    assert.equal(result.exact, true);
    assert.equal(result.source, '{"value":1.00}');
    assert.equal(result.decoded instanceof hostJSON.ExactNumber, true);
    assert.equal(result.decoded.text, "1.00");
  } finally {
    await rm(directory, { recursive: true, force: true });
  }
});

test("bundles private static and dynamic modules into one captured executable module", async () => {
  const directory = await mkdtemp(join(tmpdir(), "flame-component-graph-"));
  try {
    const input = join(directory, "entry.ts");
    await writeFile(join(directory, "package.json"), '{"type":"module"}');
    await writeFile(join(directory, "value.ts"), "export const value = 7;");
    await writeFile(join(directory, "lazy.ts"), "export const value = 9;");
    await writeFile(
      input,
      'export { value } from "./value.ts"; export const lazy = () => import("./lazy.ts");',
    );
    const output = join(directory, "output");
    const emitted = await buildComponent({
      input,
      output: join(output, "component.js"),
      compiler: rolldown,
    });
    assert.deepEqual([...emitted.exports].sort(), ["lazy", "value"]);
    const graph = JSON.parse(
      await readFile(join(output, profile.moduleGraph.filename), "utf8"),
    );
    assert.deepEqual(graph, emitted.graph);
    assert.equal(graph.schemaVersion, profile.moduleGraph.schemaVersion);
    assert.equal(graph.runtimeProfile, profile.profile);
    assert.equal(graph.entry, "component.js");
    assert.deepEqual(graph.sharedSpecifiers, []);
    assert.equal(graph.modules.length, 1);
    const root = graph.modules.find((module) => module.path === graph.entry);
    assert.deepEqual(root.imports, []);
    assert.deepEqual(root.dynamicImports, []);
    const source = await readFile(join(output, "component.js"));
    const component = await import(
      `data:text/javascript;base64,${source.toString("base64")}`
    );
    assert.equal(component.value, 7);
    assert.equal((await component.lazy()).value, 9);
    assert.doesNotMatch(
      await readFile(join(output, "component.js"), "utf8"),
      /value\.ts|lazy\.ts/,
    );
  } finally {
    await rm(directory, { recursive: true, force: true });
  }
});

test("embeds a PNG as exact bytes without a separate unleased asset request", async () => {
  const directory = await mkdtemp(join(tmpdir(), "flame-component-image-"));
  try {
    const png = Buffer.from(
      "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+/lDQAAAAASUVORK5CYII=",
      "base64",
    );
    await writeFile(join(directory, "pixel.png"), png);
    await writeFile(join(directory, "package.json"), '{"type":"module"}');
    const input = join(directory, "entry.js");
    await writeFile(input, 'export { default as image } from "./pixel.png";');
    const output = join(directory, "output");
    const result = await buildComponent({
      input,
      output: join(output, "component.js"),
      compiler: rolldown,
    });
    const component = await import(pathToFileURL(join(output, "component.js")));
    assert.match(component.image, /^data:image\/png;base64,/);
    assert.deepEqual(
      Buffer.from(await (await fetch(component.image)).arrayBuffer()),
      png,
    );
    assert.equal(result.graph.modules.length, 1);
    assert.deepEqual(result.graph.sharedSpecifiers, []);
  } finally {
    await rm(directory, { recursive: true, force: true });
  }
});

test("refuses a computed dynamic import before publishing an incomplete module graph", async () => {
  const directory = await mkdtemp(join(tmpdir(), "flame-computed-import-"));
  try {
    const input = join(directory, "entry.ts");
    await writeFile(input, "export const load = (name) => import(name);");
    await assert.rejects(
      buildComponent({
        input,
        output: join(directory, "output/component.js"),
        compiler: rolldown,
      }),
      /component dynamic imports must name a build-time module/,
    );
  } finally {
    await rm(directory, { recursive: true, force: true });
  }
});

for (const dependency of ["node:fs", "fs", "missing-author-dependency"]) {
  test(`refuses the unpackaged browser dependency ${dependency}`, async () => {
    const directory = await mkdtemp(join(tmpdir(), "flame-component-refusal-"));
    try {
      const input = join(directory, "entry.ts");
      await writeFile(
        input,
        `import dependency from ${JSON.stringify(dependency)}; export default dependency;`,
      );
      await assert.rejects(
        buildComponent({
          input,
          output: join(directory, "output/component.js"),
          compiler: rolldown,
        }),
        /could not resolve/i,
      );
    } finally {
      await rm(directory, { recursive: true, force: true });
    }
  });
}

test("escapes meaningful literal whitespace in distributed modules without trimming data", async () => {
  const directory = await mkdtemp(
    join(tmpdir(), "flame-component-whitespace-"),
  );
  try {
    const source = "[ \t\n\r\n中文🙂]";
    const input = join(directory, "entry.js");
    await writeFile(input, `export const source = ${JSON.stringify(source)};`);
    const output = join(directory, "output");
    await buildComponent({
      input,
      output: join(output, "component.js"),
      compiler: rolldown,
    });
    const bytes = await readFile(join(output, "component.js"), "utf8");
    assert.doesNotMatch(bytes, /[ \t]+\r?\n/);
    const component = await import(
      `data:text/javascript;base64,${Buffer.from(bytes).toString("base64")}`
    );
    assert.equal(component.source, source);
  } finally {
    await rm(directory, { recursive: true, force: true });
  }
});
