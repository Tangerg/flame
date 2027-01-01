import assert from "node:assert/strict";
import { mkdir, mkdtemp, readFile, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { test } from "node:test";
import { pathToFileURL } from "node:url";
import { parseSync } from "rolldown/utils";
import { buildComponent } from "./component.mjs";
import profile from "@flame/component-sdk/profile" with { type: "json" };

async function build(t, entry, files, shared = []) {
  const directory = await mkdtemp(join(tmpdir(), "flame-component-"));
  t.after(() => rm(directory, { recursive: true, force: true }));
  await writeFile(join(directory, "package.json"), '{"type":"module"}');
  for (const [name, content] of Object.entries(files)) {
    await mkdir(dirname(join(directory, name)), { recursive: true });
    await writeFile(join(directory, name), content);
  }
  const output = join(directory, "output", "component.js");
  const emitted = await buildComponent({
    input: join(directory, entry),
    output,
  });
  const graph = JSON.parse(
    await readFile(
      join(directory, "output", profile.moduleGraph.filename),
      "utf8",
    ),
  );
  assert.deepEqual(graph, emitted.graph);
  assert.equal(graph.schemaVersion, profile.moduleGraph.schemaVersion);
  assert.equal(graph.runtimeProfile, profile.profile);
  assert.equal(graph.entry, "component.js");
  assert.deepEqual(graph.sharedSpecifiers, shared);
  assert.equal(graph.modules.length, 1);
  const [root] = graph.modules;
  assert.equal(root.path, graph.entry);
  assert.deepEqual(root.imports, shared);
  assert.deepEqual(root.dynamicImports, []);
  return {
    output,
    code: await readFile(output, "utf8"),
    exports: emitted.exports,
  };
}

test("embeds exact PNG, literal and raw text bytes without executing the raw source", async (t) => {
  const raw =
    '\uFEFFthrow new Error("not executable text: 中文🙂");\r\nimport("unavailable");\n';
  const literal = "[ \t\n\r\n中文🙂]";
  const png = Buffer.from(
    "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+/lDQAAAAASUVORK5CYII=",
    "base64",
  );
  const { code } = await build(t, "entry.js", {
    "entry.js": [
      'export { default as image } from "./pixel.png";',
      'export { default as raw } from "./private.js?raw";',
      "export const literal = " + JSON.stringify(literal) + ";",
    ].join("\n"),
    "private.js": raw,
    "pixel.png": png,
  });
  assert.doesNotMatch(code, /[ \t]+\r?\n/);
  const component = await import(
    "data:text/javascript;base64," + Buffer.from(code).toString("base64")
  );
  assert.equal(component.raw, raw);
  assert.equal(component.literal, literal);
  assert.match(component.image, /^data:image\/png;base64,/);
  assert.deepEqual(
    Buffer.from(await (await fetch(component.image)).arrayBuffer()),
    png,
  );
});

test("bundles private imports for the Host target and preserves resource disposal", async (t) => {
  const { code, output, exports } = await build(t, "entry.ts", {
    "entry.ts":
      'export { value } from "./value.ts"; export const lazy = () => import("./lazy.ts");',
    "value.ts": "export const value = 7;",
    "lazy.ts": `export const value = 9;
        export function inspect() {
          const events = [];
          {
            using resource = { [Symbol.dispose]() { events.push("released"); } };
            events.push("used");
          }
          return events;
        }`,
  });
  assert.deepEqual([...exports].sort(), ["lazy", "value"]);
  assert.match(code, /\busing /);
  assert.doesNotMatch(code, /value\.ts|lazy\.ts/);
  assert.deepEqual(parseSync(output, code, { lang: "js" }).errors, []);
  const component = await import(pathToFileURL(output));
  assert.equal(component.value, 7);
  const lazy = await component.lazy();
  assert.equal(lazy.value, 9);
  assert.deepEqual(lazy.inspect(), ["used", "released"]);
});

test("refuses invalid UTF-8 in captured text", async (t) => {
  await assert.rejects(
    build(t, "entry.js", {
      "entry.js": 'export { default as source } from "./private.js?raw";',
      "private.js": Buffer.from([0xff]),
    }),
    /encoded data was not valid|encoding utf-8/i,
  );
});

for (const [name, expression, problem] of [
  ["dynamic import", "import(name)", /dynamic imports/],
  ["source import", "import.source(name)", /dynamic imports/],
  ["commented import", "import /* lazy */ (name)", /dynamic imports/],
  ["typed require", "(require as NodeRequire)(name)", /require/],
  ["escaped require", "re\\u0071uire(name)", /require/],
]) {
  test(`refuses a computed ${name} even in unused code`, async (t) => {
    await assert.rejects(
      build(t, "entry.ts", {
        "entry.ts": `export const value = 1; function open(name: string) { return ${expression}; }`,
      }),
      (error) => {
        assert.match(
          error.message,
          /entry\.ts: .*must name a build-time module/,
        );
        assert.match(error.message, problem);
        return true;
      },
    );
  });
}

test("bundles typed literal requests and leaves raw template data intact", async (t) => {
  const { output } = await build(t, "entry.ts", {
    "entry.ts": [
      'export const load = () => require!(("./value.cjs" as const));',
      "export const lazy = () => import(`./lazy.ts`);",
      "export const raw = String.raw`first \\n \t  \nlast`;",
      'export const text = "plain \\nline";',
    ].join("\n"),
    "value.cjs": "module.exports = 42;",
    "lazy.ts": "export const value = 7;",
  });
  const entry = await import(pathToFileURL(output));
  assert.equal(entry.load(), 42);
  assert.equal((await entry.lazy()).value, 7);
  assert.equal(entry.raw, "first \\n \t  \nlast");
  assert.equal(entry.text, "plain \nline");
});

test("keeps the value a property had before it was increased", async (t) => {
  const { output } = await build(t, "entry.js", {
    "entry.js": `function useNothing() {}
    export function useTwoNumbers() {
      useNothing();
      const box = { next: 1 };
      const take = () => box.next++;
      return take() * 10 + take();
    }`,
  });
  const { useTwoNumbers } = await import(pathToFileURL(output));
  assert.equal(useTwoNumbers(), 12);
});

test("leaves an asserted read to the function that makes it", async (t) => {
  const { output } = await build(
    t,
    "entry.ts",
    {
      "entry.ts": `function useNothing(_read: () => string) {}
      export function useDigest(waiting?: { digest: string }) {
        const read = () => waiting!.digest;
        useNothing(read);
        return read;
      }`,
      "node_modules/react/package.json":
        '{"type":"module","exports":{"./compiler-runtime":"./first-render.js"}}',
      "node_modules/react/first-render.js":
        'export const c = (size) => Array(size).fill(Symbol.for("react.memo_cache_sentinel"));',
    },
    ["react/compiler-runtime"],
  );
  const { useDigest } = await import(pathToFileURL(output));
  assert.throws(useDigest(), TypeError);
  assert.equal(useDigest({ digest: "a" })(), "a");
});

for (const dependency of ["node:fs", "fs", "missing-author-dependency"]) {
  test(`refuses the unpackaged browser dependency ${dependency}`, async (t) => {
    await assert.rejects(
      build(t, "entry.ts", {
        "entry.ts": `import dependency from ${JSON.stringify(dependency)}; export default dependency;`,
      }),
      /could not resolve/i,
    );
  });
}
