import assert from "node:assert/strict";
import { mkdir, mkdtemp, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { test } from "node:test";
import { authorDependencies } from "./author-dependencies.mjs";

async function project(files, verify) {
  const source = await mkdtemp(join(tmpdir(), "flame-author-dependencies-"));
  try {
    for (const [path, code] of Object.entries(files)) {
      const target = join(source, path);
      await mkdir(dirname(target), { recursive: true });
      await writeFile(target, code);
    }
    await verify(source);
  } finally {
    await rm(source, { recursive: true, force: true });
  }
}

const lock = {
  packages: Object.fromEntries(
    [
      ["@openuidev/lang-core", "1.0.1"],
      ["@openuidev/react-lang", "1.0.1"],
      ["react", "19.3.1"],
      ["react-dom", "19.3.1"],
      ["motion", "14.6.0"],
      ["marked", "18.1.1"],
      ["@js-temporal/polyfill", "0.5.1"],
      ["@modelcontextprotocol/sdk", "1.32.2"],
      ["happy-dom", "21.0.4"],
      ["jsdom", "1.0.0"],
      ["@edge-runtime/vm", "1.0.0"],
      ["vitest-environment-custom", "1.0.0"],
    ].map(([name, version]) => [`node_modules/${name}`, { version }]),
  ),
};
const manifest = {
  dependencies: {
    "@openuidev/lang-core": "^1.0.0",
    "@openuidev/react-lang": "^1.0.0",
    "@flame/component-sdk": "*",
    react: "^19.3.0",
    marked: "^18.0.0",
    "@js-temporal/polyfill": "^0.5.0",
  },
  devDependencies: { "@modelcontextprotocol/sdk": "1.32.2" },
};

test("author production imports select their locked packages and JSX runtime", () =>
  project(
    {
      "backend/start.ts": 'import { readFile } from "node:fs/promises";',
      "contracts/document.ts":
        'export type Node = import("@openuidev/lang-core").Node;',
      "component/component.tsx":
        'import { Renderer } from "@openuidev/react-lang"; export const View = () => <Renderer/>;',
      "backend/document.test.ts":
        'import "@modelcontextprotocol/sdk/client/index.js";',
      "component/methods.generated.ts": 'import "generated-only-package";',
      "contracts/description.ts":
        'export const example = \'import "example-only-package";\'; // import "comment-only-package";',
    },
    async (source) => {
      const result = await authorDependencies({
        source,
        manifest,
        lock,
        packages: [],
        entries: [],
        required: [],
      });
      assert.equal(result.hasTests, true);
      assert.deepEqual(result.dependencies, {
        "@openuidev/lang-core": "1.0.1",
        "@openuidev/react-lang": "1.0.1",
        react: "19.3.1",
      });
      assert.deepEqual(result.devDependencies, {
        "@modelcontextprotocol/sdk": "1.32.2",
      });
    },
  ));

test("author imports retain declared locked type packages as development dependencies", () =>
  project(
    {
      "backend/start.ts": 'import { PNG } from "pngjs"; void PNG;',
      "backend/image.test.ts": 'import "@vendor/legacy";',
    },
    async (source) => {
      const result = await authorDependencies({
        source,
        manifest: {
          dependencies: { pngjs: "7.0.0" },
          devDependencies: {
            "@types/pngjs": "6.0.5",
            "@vendor/legacy": "1.0.0",
            "@types/vendor__legacy": "2.0.0",
            "@types/unrelated": "3.0.0",
          },
        },
        lock: {
          packages: {
            "node_modules/pngjs": { version: "7.0.0" },
            "node_modules/@types/pngjs": { version: "6.0.5" },
            "node_modules/@vendor/legacy": { version: "1.0.0" },
            "node_modules/@types/vendor__legacy": { version: "2.0.0" },
          },
        },
        packages: [],
        entries: [],
        required: [],
      });
      assert.deepEqual(result.dependencies, { pngjs: "7.0.0" });
      assert.deepEqual(result.devDependencies, {
        "@types/pngjs": "6.0.5",
        "@vendor/legacy": "1.0.0",
        "@types/vendor__legacy": "2.0.0",
      });
    },
  ));

test("author SDK subpath imports include packed dependency and peer closure", () =>
  project(
    {
      "component/component.ts":
        'import type { PluginComponentProps } from "@flame/component-sdk"; export const reference = import("@flame/component-sdk/view-reference");',
    },
    async (source) => {
      const packages = [
        {
          manifest: {
            name: "@flame/component-sdk",
            peerDependencies: {
              "@flame/ui": "*",
              "react-dom": "*",
              "optional-host": "*",
            },
            peerDependenciesMeta: { "optional-host": { optional: true } },
          },
        },
        {
          manifest: {
            name: "@flame/ui",
            dependencies: { "@flame/icons": "*" },
            peerDependencies: { motion: "*" },
          },
        },
        {
          manifest: { name: "@flame/icons", peerDependencies: { react: "*" } },
        },
        { manifest: { name: "@flame/backend-sdk" } },
      ];
      const result = await authorDependencies({
        source,
        manifest,
        lock,
        packages,
        entries: [],
        required: [],
      });
      assert.deepEqual(
        result.packages.map((value) => value.manifest.name),
        ["@flame/icons", "@flame/ui", "@flame/component-sdk"],
      );
      assert.deepEqual(result.dependencies, {
        react: "19.3.1",
        motion: "14.6.0",
        "react-dom": "19.3.1",
      });
    },
  ));

test("author production imports must be declared even when the lock contains them", () =>
  project(
    {
      "contracts/document.ts":
        'export { jsonToOpenUI } from "@openuidev/lang-core";',
    },
    async (source) => {
      await assert.rejects(
        authorDependencies({
          source,
          manifest: {},
          lock,
          packages: [],
          entries: [],
          required: [],
        }),
        /undeclared dependency: @openuidev\/lang-core/,
      );
    },
  ));

test("author imports fail instead of guessing an unselected package version", () =>
  project(
    { "contracts/document.ts": 'import "@openuidev/lang-core";' },
    async (source) => {
      await assert.rejects(
        authorDependencies({
          source,
          manifest,
          lock: { packages: {} },
          packages: [],
          entries: [],
          required: [],
        }),
        /no packaged selection/,
      );
    },
  ));

test("author test dependencies cannot rely on undeclared transitive packages", () =>
  project(
    {
      "backend/backend.test.ts":
        'import "@modelcontextprotocol/sdk/client/index.js";',
    },
    async (source) => {
      await assert.rejects(
        authorDependencies({
          source,
          manifest: { dependencies: manifest.dependencies },
          lock,
          packages: [],
          entries: [],
          required: [],
        }),
        /author test requires undeclared dependency/,
      );
    },
  ));

for (const [description, directive, dependency, version] of [
  ["line comment", "// @vitest-environment happy-dom", "happy-dom", "21.0.4"],
  ["docblock", "/**\n * @vitest-environment jsdom\n */", "jsdom", "1.0.0"],
  ["Jest comment", "// @jest-environment happy-dom", "happy-dom", "21.0.4"],
  [
    "edge provider",
    "// @vitest-environment edge-runtime",
    "@edge-runtime/vm",
    "1.0.0",
  ],
  [
    "custom provider",
    "// @vitest-environment custom",
    "vitest-environment-custom",
    "1.0.0",
  ],
]) {
  test(`author test ${description} selects its declared locked environment`, () =>
    project(
      { "contracts/document.test.ts": `${directive}\nexport {};` },
      async (source) => {
        const result = await authorDependencies({
          source,
          manifest: {
            ...manifest,
            devDependencies: { ...manifest.devDependencies, [dependency]: "*" },
          },
          lock,
          packages: [],
          entries: [],
          required: [],
        });
        assert.deepEqual(result.dependencies, {});
        assert.deepEqual(result.devDependencies, { [dependency]: version });
      },
    ));
}

test("author environments use the first control comment and ignore literal examples and production comments", () =>
  project(
    {
      "contracts/document.ts": "// @vitest-environment happy-dom\nexport {};",
      "contracts/node.test.ts":
        "// @vitest-environment node\n// @vitest-environment happy-dom\nexport {};",
      "contracts/example.test.ts":
        'const example = "@vitest-environment happy-dom";',
      "contracts/options.test.ts":
        '// @vitest-environment-options {"url":"https://example.test"}\nexport {};',
    },
    async (source) => {
      const result = await authorDependencies({
        source,
        manifest,
        lock,
        packages: [],
        entries: [],
        required: [],
      });
      assert.deepEqual(result.dependencies, {});
      assert.deepEqual(result.devDependencies, {});
    },
  ));

test("author environment providers require both an explicit declaration and a locked selection", () =>
  project(
    {
      "contracts/document.test.ts":
        "// @vitest-environment happy-dom\nexport {};",
    },
    async (source) => {
      await assert.rejects(
        authorDependencies({
          source,
          manifest,
          lock,
          packages: [],
          entries: [],
          required: [],
        }),
        /author test requires undeclared dependency: happy-dom/,
      );
      await assert.rejects(
        authorDependencies({
          source,
          manifest: {
            ...manifest,
            devDependencies: { "happy-dom": "^21.0.4" },
          },
          lock: { packages: {} },
          packages: [],
          entries: [],
          required: [],
        }),
        /root lock has no packaged selection for happy-dom/,
      );
    },
  ));

test("testing a release entry keeps its transitive imports in production", () =>
  project(
    {
      "backend/start.ts": 'import "./shared.js";',
      "backend/shared.ts": 'import "marked";',
      "backend/start.test.ts": 'import "./start"; import "./shared";',
    },
    async (source) => {
      const kit = await authorDependencies({
        source,
        entries: [join(source, "backend/start.ts")],
        manifest,
        lock,
        packages: [],
        required: [],
      });
      assert.deepEqual(kit.dependencies, { marked: "18.1.1" });
      assert.deepEqual(kit.devDependencies, {});
    },
  ));

test("a cycle of authored modules cannot drop a package from the kit", () =>
  project(
    {
      "contracts/a.ts": 'import "./b"; import "marked";',
      "contracts/b.ts": 'import "./a";',
    },
    async (source) => {
      const kit = await authorDependencies({
        source,
        entries: [],
        manifest,
        lock,
        packages: [],
        required: [],
      });
      assert.deepEqual(kit.dependencies, { marked: "18.1.1" });
    },
  ));

test("a helper reached only from tests stays a development dependency", () =>
  project(
    {
      "component/component.tsx":
        'import { label } from "./label"; export const View = () => <p>{label}</p>;',
      "component/label.ts": 'export const label = "ready";',
      "component/testing.ts":
        'import { vi } from "@modelcontextprotocol/sdk"; export const fixture = vi;',
      "component/view.test.tsx":
        'import { fixture } from "./testing.js"; import { View } from "./component"; void fixture; void View;',
    },
    async (source) => {
      const result = await authorDependencies({
        source,
        manifest,
        lock,
        packages: [],
        entries: [join(source, "component/component.tsx")],
        required: [],
      });
      assert.deepEqual(result.dependencies, { react: "19.3.1" });
      assert.equal(
        result.devDependencies["@modelcontextprotocol/sdk"],
        "1.32.2",
      );
      assert.equal(result.dependencies["@modelcontextprotocol/sdk"], undefined);
    },
  ));

test("a helper reached from production is a production module even when tests use it", () =>
  project(
    {
      "component/component.tsx":
        'import { fixture } from "./testing"; export const View = () => <p>{String(fixture)}</p>;',
      "component/testing.ts":
        'export { McpServer as fixture } from "@modelcontextprotocol/sdk";',
      "component/view.test.ts":
        'import { fixture } from "./testing"; void fixture;',
    },
    (source) =>
      assert.rejects(
        authorDependencies({
          source,
          manifest,
          lock,
          packages: [],
          entries: [],
          required: [],
        }),
        /author source imports undeclared dependency: @modelcontextprotocol\/sdk/,
      ),
  ));

test("an author kit includes literal dependencies behind type assertions", () =>
  project(
    {
      "backend/start.ts":
        'export const load = () => (require as NodeRequire)("marked");',
    },
    async (source) => {
      const kit = await authorDependencies({
        source,
        manifest,
        lock,
        packages: [],
        entries: [],
        required: [],
      });
      assert.deepEqual(kit.dependencies, { marked: "18.1.1" });
    },
  ));

test("a computed request fails while collecting author dependencies", () =>
  project(
    {
      "backend/start.ts":
        "export const load = (name: string) => require!(name);",
    },
    (source) =>
      assert.rejects(
        authorDependencies({
          source,
          manifest,
          lock,
          packages: [],
          entries: [],
          required: [],
        }),
        /start\.ts: require must name a build-time module/,
      ),
  ));
