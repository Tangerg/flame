import { readFileSync } from "node:fs";
import { realpath } from "node:fs/promises";
import { findPackageJSON, isBuiltin } from "node:module";
import { dirname, isAbsolute, relative, resolve, sep } from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";
import protocol from "@flame/backend-sdk/protocol" with { type: "json" };
import { compile } from "./compile.mjs";

export async function buildBackend({
  project,
  input,
  directory,
  entryFileName = "start.mjs",
}) {
  if (!/^[a-zA-Z0-9._-]+\.mjs$/.test(entryFileName)) {
    throw new TypeError("backend entry file must be an mjs filename");
  }
  const root = await realpath(project);
  const entry = resolve(root, input);
  const bootstrap = "\0flame:backend-bootstrap";
  const sdk = fileURLToPath(import.meta.resolve("@flame/backend-sdk/start"));
  const bundle = await compile({
    input: bootstrap,
    platform: "node",
    // Machine-relative module comments change chunk hashes and disclose checkout paths.
    experimental: { attachDebugInfo: "none" },
    resolve: { mainFields: ["module", "main"] },
    transform: { target: protocol.constants.nodeTarget },
    external: (id) => isBuiltin(id),
    plugins: [
      {
        name: "flame-backend-bootstrap",
        resolveId(id) {
          if (id.endsWith(".node")) {
            throw new Error(
              "portable managed backends cannot contain native addons",
            );
          }
          if (id === bootstrap) return id;
          if (id === "flame:bootstrap-sdk") return sdk;
          if (id === "flame:author-backend") return entry;
        },
        load(id) {
          if (id === bootstrap) {
            return `import { startBackend } from "flame:bootstrap-sdk";\nawait startBackend({ load: () => import("flame:author-backend") });\n`;
          }
        },
      },
    ],
  });
  try {
    const result = await bundle.write({
      dir: directory,
      format: "esm",
      entryFileNames: entryFileName,
      chunkFileNames: "[name]-[hash].mjs",
      assetFileNames: "[name]-[hash][extname]",
      ...sourceMap(root),
    });
    const files = new Set(result.output.map((output) => output.fileName));
    for (const output of result.output) {
      if (
        output.type === "chunk" &&
        [...output.imports, ...output.dynamicImports].some(
          (id) => !files.has(id) && !isBuiltin(id),
        )
      ) {
        throw new Error(
          "backend output contains an unpackaged external module",
        );
      }
    }
  } finally {
    await bundle.close();
  }
}

function sourceMap(project) {
  const packageNames = new Map();

  function locate(source, map) {
    const file = resolve(dirname(map), source);
    const path = relative(project, file);
    const parts = path.split(sep);
    const dependency = parts.indexOf("node_modules");
    if (dependency >= 0) {
      return {
        name: "dependencies/" + parts.slice(dependency + 1).join("/"),
        ignored: true,
      };
    }

    if (!isAbsolute(path) && parts[0] !== "..") {
      return { name: "author/" + parts.join("/"), ignored: false };
    }

    // The compiler follows workspace links. Use the owning package name
    // without changing module resolution or exposing the checkout path.
    const manifest = findPackageJSON(pathToFileURL(file));
    if (!manifest) throw new Error(`backend source has no package: ${file}`);
    if (!packageNames.has(manifest)) {
      const { name } = JSON.parse(readFileSync(manifest, "utf8"));
      if (!name) {
        throw new Error(`backend source package has no name: ${manifest}`);
      }
      packageNames.set(manifest, name);
    }
    const tail = relative(dirname(manifest), file).split(sep).join("/");
    return {
      name: `dependencies/${packageNames.get(manifest)}/${tail}`,
      ignored: true,
    };
  }

  return {
    sourcemap: true,
    sourcemapPathTransform: (source, map) => locate(source, map).name,
    sourcemapIgnoreList: (source, map) => locate(source, map).ignored,
  };
}
