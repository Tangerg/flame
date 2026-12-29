import assert from "node:assert/strict";
import { mkdtempSync, mkdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { spawnSync } from "node:child_process";
import { fileURLToPath } from "node:url";
import { test } from "node:test";
import { build } from "vite";
import { ARTIFACT_GRAPH, analyzeArtifactGraph, readArtifactGraph } from "../artifactGraph.mjs";
import { artifactDocument, artifactGraph } from "../artifactGraph.vite.mjs";

const script = fileURLToPath(new URL("./check-bundle-artifacts.mjs", import.meta.url));

async function builtFixture(
  t,
  {
    eagerCss = false,
    eagerHelper = false,
    heavyBootstrap = false,
    heavySdk = false,
    cssImport = null,
    cssQuery = null,
    lazyCssImport = false,
  } = {},
) {
  const root = mkdtempSync(join(tmpdir(), "flame artifact graph "));
  t.after(() => rmSync(root, { recursive: true, force: true }));
  const write = (name, source) => {
    const target = join(root, name);
    mkdirSync(dirname(target), { recursive: true });
    writeFileSync(target, source);
  };
  write("package.json", '{"type":"module","name":"artifact-fixture"}');
  write(
    "index.html",
    '<script src="/appearance.generated.js"></script><script type="module" src="/src/bootstrap.js"></script>',
  );
  write("public/appearance.generated.js", 'globalThis.fixtureAppearance = "light";');
  write("public/address-only.js", 'export const unused = "not requested";');
  write(
    "node_modules/react/package.json",
    '{"type":"module","name":"react","exports":"./index.js"}',
  );
  write("node_modules/react/index.js", 'export const shared = { identity: Symbol("shared") };');
  write(
    "node_modules/@flame/component-sdk/package.json",
    '{"type":"module","name":"@flame/component-sdk","exports":{".":"./index.js","./browser-policy":"./browser-policy.js"}}',
  );
  write(
    "node_modules/@flame/component-sdk/browser-policy.js",
    "export const supported = Object.freeze({ compatible: true });",
  );
  write(
    "node_modules/@flame/component-sdk/index.js",
    'export const sdkRoot = { identity: Symbol("sdk root") };',
  );
  write(
    "src/bootstrap.js",
    `import {supported} from "@flame/component-sdk/browser-policy"; globalThis.policy = supported; ${heavyBootstrap ? 'import {shared} from "react"; globalThis.early = shared;' : ""} ${heavySdk ? 'import {sdkRoot} from "@flame/component-sdk"; globalThis.earlySdk = sdkRoot;' : ""} globalThis.application = import(/* @flame-startup */ "./main.js");`,
  );
  write(
    "src/main.js",
    `import {shared} from "react"; ${eagerCss ? 'import "./math.css";' : ""} ${eagerHelper ? 'import {support} from "./support.js";globalThis.earlySupport=support;' : ""}
${cssImport ? 'import "./eager-containing.css";' : ""}
${cssQuery ? `import projection from "./eager-containing.css?${cssQuery}";globalThis.projectedCSS = projection;` : ""}
globalThis.shared = shared;
globalThis.features = [
()=>import(/* @flame-lazy:settings */ "./settings.js"),
()=>import(/* @flame-lazy:workspace */ "./workspace.js"),
()=>import(/* @flame-lazy:diagram-rendering */ "./diagram.js"),
()=>import("./math-owner.js")];`,
  );
  write(
    "src/settings.js",
    'import {shared} from "react"; import /* @flame-lazy:settings */ {support} from "./support.js";export const settings = shared + support;',
  );
  write("src/support.js", 'export const support = { identity: Symbol("captured helper") };');
  for (const name of ["workspace", "diagram"]) {
    write(
      `src/${name}.js`,
      `import {shared} from "react"; ${name === "workspace" && lazyCssImport ? 'import "./lazy-containing.css";' : ""} export const ${name} = shared + ${JSON.stringify(name)};`,
    );
  }
  write(
    "src/math-owner.js",
    'import /* @flame-lazy:math-styles */ "./math.css"; import "./additional.css"; export const math = "retained";',
  );
  write("src/math.css", ".math-proof { color: #123456; }");
  write("src/additional.css", ".additional-proof { color: #654321; }");
  write(
    "src/eager-containing.css",
    `@import "./${cssImport === "nested" ? "intermediate.css" : "math.css"}"; .eager-proof { color: #345678; }`,
  );
  write("src/intermediate.css", '@import "./math.css"; .intermediate-proof { color: #456789; }');
  write("src/lazy-containing.css", '@import "./math.css"; .lazy-proof { color: #567890; }');
  await build({
    root,
    configFile: false,
    logLevel: "silent",
    plugins: [
      artifactGraph(),
      {
        name: "fixture-importmap",
        transformIndexHtml: {
          order: "post",
          handler: () => [
            {
              tag: "script",
              attrs: { type: "importmap" },
              children: '{"imports":{"address-only":"/address-only.js"}}',
              injectTo: "head-prepend",
            },
          ],
        },
      },
    ],
    build: { outDir: "dist", minify: false, target: "esnext" },
  });
  const directory = join(root, "dist");
  const graph = readArtifactGraph(directory);
  return { directory, graph, result: analyzeArtifactGraph(graph) };
}

test("the release command checks lazy sources and HTML hints against Vite output", async (t) => {
  const { directory, graph, result } = await builtFixture(t);
  assert.deepEqual(result.errors, []);
  assert(
    result.bootstrap.js.some((path) => graph.files[path].modules?.includes(graph.browserPolicy)),
  );
  assert(!JSON.stringify(graph).includes(dirname(directory)));
  const declaration = graph.declarations.find((entry) => entry.group === "math-styles");
  assert(graph.cssImporters[declaration.source].includes(declaration.importer));
  const owner = Object.values(graph.files).find((file) =>
    file.modules?.includes(declaration.importer),
  );
  const math = result.features.find((feature) => feature.group === "math-styles");
  assert(owner.css.length > 0);
  assert.deepEqual(math.roots.toSorted(), owner.css.toSorted());
  assert.equal(
    math.used,
    owner.css.reduce((sum, path) => sum + graph.files[path].bytes, 0),
  );
  const stylesheet = owner.css
    .map((path) => readFileSync(join(directory, path), "utf8"))
    .join("\n");
  assert.match(stylesheet, /math-proof/);
  assert.match(stylesheet, /additional-proof/);
  assert(!result.startup.js.includes(graph.document.imports["address-only"]));
  assert(result.features.find((feature) => feature.group === "settings").sharedBytes > 0);

  function refuse(manifest, ...messages) {
    writeFileSync(join(directory, ARTIFACT_GRAPH), JSON.stringify(manifest));
    const check = spawnSync(process.execPath, [script], {
      cwd: dirname(directory),
      encoding: "utf8",
    });
    assert.ifError(check.error);
    assert.equal(check.status, 1, check.stdout + check.stderr);
    for (const message of messages) {
      assert.match(check.stderr, message);
    }
  }

  const root = (group) => result.features.find((feature) => feature.group === group).roots[0];
  const html = readFileSync(join(directory, "index.html"), "utf8");
  const document = artifactDocument(
    html +
      `<link rel="prefetch" href="/${root("math-styles")}">` +
      `<link rel="preload" as="script" href="/${root("settings")}">`,
  );
  refuse(
    { ...graph, document },
    /math stylesheet: index.html references/,
    /settings panes: declared source is on the startup or HTML request path/,
  );

  delete graph.cssImporters[declaration.source];
  owner.css = [];
  graph.declarations.find((entry) => entry.group === "diagram-rendering").source = "src/missing.js";
  refuse(
    graph,
    /no CSS source provenance/,
    /no emitted CSS mapping/,
    /diagram rendering: no chunk found/,
  );
});

test("real Vite eager CSS sharing cannot erase the lazy stylesheet guard", async (t) => {
  const { result } = await builtFixture(t, { eagerCss: true });
  assert(
    result.errors.some(
      (error) =>
        error.includes("math stylesheet:") &&
        (error.includes("startup") || error.includes("no emitted CSS mapping")),
    ),
    result.errors.join("\n"),
  );
});

for (const cssImport of ["direct", "nested"]) {
  test(`real Vite ${cssImport} CSS @import containment rejects an eager owner`, async (t) => {
    const { result } = await builtFixture(t, { cssImport });
    assert(
      result.errors.some(
        (error) =>
          error.includes("math stylesheet:") && error.includes("startup importer src/main.js"),
      ),
      result.errors.join("\n"),
    );
  });
}

test("real Vite CSS @import containment stays valid under another lazy owner", async (t) => {
  const { result } = await builtFixture(t, { lazyCssImport: true });
  assert.deepEqual(result.errors, []);
});

for (const cssQuery of ["raw", "url", "inline"]) {
  test(`real Vite CSS ?${cssQuery} is a JS projection rather than an applied stylesheet owner`, async (t) => {
    const { result } = await builtFixture(t, { cssQuery });
    assert.deepEqual(result.errors, []);
  });
}

test("a source-declared static helper cannot become eager behind a still-lazy entry", async (t) => {
  const { result } = await builtFixture(t, { eagerHelper: true });
  assert(
    result.errors.some(
      (error) => error.includes("settings panes:") && error.includes("src/support.js"),
    ),
    result.errors.join("\n"),
  );
});

test("real chunk membership catches heavy bootstrap sharing", async (t) => {
  const { result } = await builtFixture(t, { heavyBootstrap: true });
  assert(
    result.errors.some((error) => error.includes("bootstrap-only graph contains react")),
    result.errors.join("\n"),
  );
});

test("the pure public browser policy does not exempt other SDK sources", async (t) => {
  const { result } = await builtFixture(t, { heavySdk: true });
  assert(
    result.errors.some(
      (error) =>
        error.includes("bootstrap-only graph contains @flame/component-sdk") &&
        error.includes("index.js"),
    ),
    result.errors.join("\n"),
  );
});
