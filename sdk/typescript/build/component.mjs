import { mkdir, readFile, writeFile } from "node:fs/promises";
import { isBuiltin } from "node:module";
import { basename, dirname, extname, join } from "node:path";
import { isDeepStrictEqual } from "node:util";
import { Visitor } from "rolldown/utils";
import profile from "@flame/component-sdk/profile" with { type: "json" };
import { compile } from "./compile.mjs";
import { compileReact } from "./react.mjs";

const trailingSpace = /[ \t]+\r?\n/;

export async function buildComponent({ input, output, expectedExports }) {
  if (typeof output !== "string" || extname(output) !== ".js") {
    throw new TypeError("component output must name a .js file");
  }
  if (expectedExports !== undefined && !Array.isArray(expectedExports)) {
    throw new TypeError("expected component exports must be an array");
  }
  const { code, graph } = await compileComponent(input, basename(output));
  const exports = graph.modules[0].exports;
  if (
    expectedExports !== undefined &&
    !isDeepStrictEqual(exports, [...new Set(expectedExports)].sort())
  ) {
    throw new Error(
      `component exports must match declared contributions (generated ${exports.join(", ")}, declared ${expectedExports.join(", ")})`,
    );
  }
  const directory = dirname(output);
  await mkdir(directory, { recursive: true });
  await writeFile(output, code);
  await writeFile(
    join(directory, profile.moduleGraph.filename),
    JSON.stringify(graph, null, 2) + "\n",
  );
  return { exports, graph };
}

async function compileComponent(input, filename) {
  const bundle = await compile({
    input,
    platform: "browser",
    moduleTypes: { ".png": "dataurl" },
    external: (id) => profile.modules.includes(id),
    transform: {
      target: profile.browserTargets,
      jsx: { runtime: "automatic", development: false },
      define: { "process.env.NODE_ENV": JSON.stringify("production") },
    },
    plugins: [
      compileReact(),
      {
        name: "flame-component-text",
        async resolveId(source, importer) {
          if (!source.endsWith("?raw")) return;
          const resolved = await this.resolve(source.slice(0, -4), importer);
          if (!resolved || resolved.external) {
            throw new Error(
              "component text imports must resolve to private files",
            );
          }
          return `${resolved.id}?raw`;
        },
        async load(id) {
          if (!id.endsWith("?raw")) return;
          const source = new TextDecoder("utf-8", {
            fatal: true,
            ignoreBOM: true,
          }).decode(await readFile(id.slice(0, -4)));
          return `export default ${JSON.stringify(source)};`;
        },
      },
      {
        name: "flame-component-literal-whitespace",
        generateBundle(_options, outputs) {
          for (const output of Object.values(outputs)) {
            if (output.type !== "chunk" || !trailingSpace.test(output.code)) {
              continue;
            }
            const edits = [];
            // Tags observe the raw text. Escape only ordinary string data.
            const tagged = new Set();
            new Visitor({
              TaggedTemplateExpression({ quasi }) {
                tagged.add(quasi);
              },
              TemplateLiteral(node) {
                if (node.expressions.length || tagged.has(node)) return;
                const { raw, cooked } = node.quasis[0].value;
                if (trailingSpace.test(raw)) {
                  edits.push({
                    start: node.start,
                    end: node.end,
                    text: JSON.stringify(cooked),
                  });
                }
              },
            }).visit(this.parse(output.code));
            for (const edit of edits.toSorted(
              (left, right) => right.start - left.start,
            )) {
              output.code =
                output.code.slice(0, edit.start) +
                edit.text +
                output.code.slice(edit.end);
            }
          }
        },
      },
      {
        name: "flame-component-import-graph",
        // Mixed browser and Node packages can re-export server modules.
        // Let tree shaking remove unused branches. Every surviving import
        // still has to be supplied by the Host in the emitted graph.
        resolveId(id, _importer, { kind }) {
          if (kind === "import-statement" && isBuiltin(id)) {
            return { id, external: true };
          }
        },
      },
    ],
  });
  try {
    const { output } = await bundle.generate({
      format: "esm",
      codeSplitting: false,
      entryFileNames: filename,
      minify: true,
    });
    const [entry] = output;
    if (
      output.length !== 1 ||
      entry.type !== "chunk" ||
      !entry.isEntry ||
      entry.fileName !== filename
    ) {
      throw new Error(
        "component compiler must emit the declared entry module only",
      );
    }
    const module = {
      path: filename,
      imports: entry.imports.toSorted(),
      dynamicImports: entry.dynamicImports.toSorted(),
      exports: entry.exports.toSorted(),
    };
    const sharedSpecifiers = [
      ...new Set([...module.imports, ...module.dynamicImports]),
    ].sort();
    for (const dependency of sharedSpecifiers) {
      if (!profile.modules.includes(dependency)) {
        throw new Error(
          `could not resolve ${dependency} for browser component output`,
        );
      }
    }
    const graph = {
      schemaVersion: profile.moduleGraph.schemaVersion,
      runtimeProfile: profile.profile,
      entry: filename,
      modules: [module],
      sharedSpecifiers,
    };
    return { code: entry.code, graph };
  } finally {
    await bundle.close();
  }
}
