import { isBuiltin } from "node:module";
import { dirname, isAbsolute, relative, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import protocol from "@flame/backend-sdk/protocol" with { type: "json" };
import { compile } from "./compile.mjs";

export async function buildBackend({
  input,
  directory,
  entryFileName = "start.mjs",
}) {
  if (!/^[a-zA-Z0-9._-]+\.mjs$/.test(entryFileName))
    throw new TypeError("backend entry file must be an mjs filename");
  const entry = resolve(input);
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
          if (id.endsWith(".node"))
            throw new Error(
              "portable managed backends cannot contain native addons",
            );
          if (id === bootstrap) return id;
          if (id === "flame:bootstrap-sdk") return sdk;
          if (id === "flame:author-backend") return entry;
        },
        load(id) {
          if (id === bootstrap)
            return `import { startBackend } from "flame:bootstrap-sdk";\nawait startBackend({ load: () => import("flame:author-backend") });\n`;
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
      sourcemap: true,
      sourcemapPathTransform(source) {
        if (source === bootstrap) return "flame-bootstrap.mjs";
        const path = (
          isAbsolute(source) ? source : resolve(directory, source)
        ).replaceAll("\\", "/");
        if (path.includes("/node_modules/"))
          return "dependencies/" + path.split("/node_modules/").at(-1);
        if (path.includes("/packages/"))
          return "packages/" + path.split("/packages/").at(-1);
        return (
          "author/" +
          relative(dirname(entry), path)
            .replaceAll("\\", "/")
            .replaceAll("../", "parent/")
        );
      },
    });
    const files = new Set(result.output.map((output) => output.fileName));
    for (const output of result.output) {
      if (
        output.type === "chunk" &&
        [...output.imports, ...output.dynamicImports].some(
          (id) => !files.has(id) && !isBuiltin(id),
        )
      )
        throw new Error(
          "backend output contains an unpackaged external module",
        );
    }
  } finally {
    await bundle.close();
  }
}
