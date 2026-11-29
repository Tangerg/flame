import {
  copyFile,
  mkdir,
  mkdtemp,
  readFile,
  rename,
  rm,
  unlink,
  writeFile,
} from "node:fs/promises";
import { basename, dirname, extname, join } from "node:path";
import { isDeepStrictEqual } from "node:util";
import profile from "./runtime-profile.generated.json" with { type: "json" };
export const HOST_MODULES = Object.freeze(profile.modules);
export const HOST_MODULE_PROFILE = profile.profile;
export const BROWSER_TARGETS = Object.freeze([...profile.browserTargets]);

export async function buildComponent({
  input,
  output,
  compiler,
  expectedExports,
  check = false,
}) {
  if (typeof compiler !== "function")
    throw new TypeError("component compiler is required");
  if (typeof output !== "string" || extname(output) !== ".js")
    throw new TypeError("component output must name a .js file");
  if (expectedExports !== undefined && !Array.isArray(expectedExports))
    throw new TypeError("expected component exports must be an array");
  const { code, graph } = await compileComponent(
    input,
    basename(output),
    compiler,
  );
  const exports = graph.modules[0].exports;
  if (
    expectedExports !== undefined &&
    !isDeepStrictEqual(exports, [...new Set(expectedExports)].sort())
  )
    throw new Error(
      `component exports must match declared contributions (generated ${exports.join(", ")}, declared ${expectedExports.join(", ")})`,
    );
  const artifacts = new ComponentArtifacts(output, code, graph);
  if (check) await artifacts.verify();
  else await artifacts.publish();
  return { exports, graph };
}

async function compileComponent(input, filename, compiler) {
  const bundle = await compiler({
    input,
    platform: "browser",
    moduleTypes: { ".png": "dataurl" },
    external: (id) => HOST_MODULES.includes(id),
    transform: {
      target: BROWSER_TARGETS,
      jsx: { runtime: "automatic", development: false },
      define: { "process.env.NODE_ENV": JSON.stringify("production") },
    },
    plugins: [
      {
        name: "flame-component-text",
        async resolveId(source, importer) {
          if (!source.endsWith("?raw")) return;
          const resolved = await this.resolve(source.slice(0, -4), importer);
          if (!resolved || resolved.external)
            throw new Error(
              "component text imports must resolve to private files",
            );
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
            if (output.type !== "chunk") continue;
            const edits = [];
            const visit = (node, parent) => {
              if (!node || typeof node !== "object") return;
              if (
                node.type === "TemplateLiteral" &&
                node.expressions.length === 0 &&
                parent?.type !== "TaggedTemplateExpression" &&
                /[ \t]+\r?\n/.test(node.quasis[0].value.raw)
              ) {
                // Literal whitespace is data; escape it without trimming the captured value.
                edits.push({
                  start: node.start,
                  end: node.end,
                  text: JSON.stringify(node.quasis[0].value.cooked),
                });
                return;
              }
              for (const [key, child] of Object.entries(node)) {
                if (["loc", "start", "end"].includes(key)) continue;
                if (Array.isArray(child))
                  child.forEach((value) => visit(value, node));
                else visit(child, node);
              }
            };
            visit(this.parse(output.code));
            for (const edit of edits.toSorted(
              (left, right) => right.start - left.start,
            ))
              output.code =
                output.code.slice(0, edit.start) +
                edit.text +
                output.code.slice(edit.end);
          }
        },
      },
      {
        name: "flame-component-import-graph",
        moduleParsed(info) {
          if (
            info.code === null ||
            info.id.endsWith(".json") ||
            info.id.endsWith(".png")
          )
            return;
          const ast = this.parse(info.code, {
            lang: info.id.endsWith(".tsx")
              ? "tsx"
              : info.id.endsWith(".jsx")
                ? "jsx"
                : /\.[cm]?ts$/.test(info.id)
                  ? "ts"
                  : "js",
          });
          const visit = (node) => {
            if (!node || typeof node !== "object") return;
            if (
              node.type === "ImportExpression" &&
              (node.source.type !== "Literal" ||
                typeof node.source.value !== "string")
            )
              throw new Error(
                "component dynamic imports must name a build-time module",
              );
            if (
              node.type === "CallExpression" &&
              node.callee.type === "Identifier" &&
              node.callee.name === "require" &&
              (node.arguments.length !== 1 ||
                node.arguments[0].type !== "Literal" ||
                typeof node.arguments[0].value !== "string")
            )
              throw new Error(
                "component require must name a build-time module",
              );
            for (const [key, child] of Object.entries(node)) {
              if (["loc", "start", "end"].includes(key)) continue;
              if (Array.isArray(child)) child.forEach(visit);
              else visit(child);
            }
          };
          visit(ast);
        },
      },
    ],
    onwarn(warning, report) {
      if (
        warning.code === "UNRESOLVED_IMPORT" ||
        warning.code === "UNRESOLVED_ENTRY"
      )
        throw new Error(warning.message);
      if (
        warning.code === "MODULE_LEVEL_DIRECTIVE" &&
        warning.message.includes("use client")
      )
        return;
      report(warning);
    },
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
    )
      throw new Error(
        "component compiler must emit the declared entry module only",
      );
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
      if (!HOST_MODULES.includes(dependency))
        throw new Error(
          `component output contains an unpackaged module: ${dependency}`,
        );
    }
    const graph = {
      schemaVersion: profile.moduleGraph.schemaVersion,
      runtimeProfile: HOST_MODULE_PROFILE,
      entry: filename,
      modules: [module],
      sharedSpecifiers,
    };
    return { code: entry.code, graph };
  } finally {
    await bundle.close();
  }
}

class ComponentArtifacts {
  #directory;
  #entry;
  #graph;

  constructor(output, code, graph) {
    this.#directory = dirname(output);
    this.#entry = { path: output, bytes: Buffer.from(code) };
    this.#graph = {
      path: join(this.#directory, profile.moduleGraph.filename),
      bytes: Buffer.from(JSON.stringify(graph, null, 2) + "\n"),
    };
  }

  async verify() {
    for (const { path, bytes } of [this.#entry, this.#graph]) {
      if (!(await readFile(path)).equals(bytes))
        throw new Error(`component output differs, rebuild ${path}`);
    }
  }

  async publish() {
    await mkdir(this.#directory, { recursive: true });
    const stage = await mkdtemp(join(this.#directory, ".flame-component-"));
    const entry = join(stage, "entry");
    const graph = join(stage, "graph");
    const previous = join(stage, "previous");
    let preserveStage = false;
    try {
      await writeFile(entry, this.#entry.bytes);
      await writeFile(graph, this.#graph.bytes);
      let hadEntry = true;
      try {
        await copyFile(this.#entry.path, previous);
      } catch (error) {
        if (error.code !== "ENOENT") throw error;
        hadEntry = false;
      }
      await rename(entry, this.#entry.path);
      try {
        await rename(graph, this.#graph.path);
      } catch (error) {
        try {
          if (hadEntry) await rename(previous, this.#entry.path);
          else await unlink(this.#entry.path);
        } catch (restoreError) {
          preserveStage = true;
          throw new AggregateError(
            [error, restoreError],
            `could not restore the component entry after publication failed, inspect ${stage}`,
          );
        }
        throw error;
      }
    } finally {
      if (!preserveStage) await rm(stage, { recursive: true, force: true });
    }
  }
}
