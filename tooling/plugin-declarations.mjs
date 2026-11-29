import { glob, readFile, writeFile } from "node:fs/promises";
import { dirname, join } from "node:path";
import {
  pluginManifestName,
  readPackageManifest,
} from "../plugins/scripts/build.mjs";

export async function projectDeclarationProtocols(repository) {
  const projection = join(
    repository,
    "packages/backend-sdk/src/mcp/protocol.generated.json",
  );
  const protocol = JSON.parse(await readFile(projection, "utf8"))?.constants
    ?.protocol;
  if (typeof protocol !== "string" || protocol === "")
    throw new Error(`Missing compiled plugin protocol in ${projection}`);

  for (const base of ["plugins", "examples/plugins"]) {
    const cwd = join(repository, base);
    for await (const manifest of glob(`**/package/${pluginManifestName}`, {
      cwd,
      exclude: ["**/node_modules/**"],
    })) {
      const { declarationPath } = await readPackageManifest(
        dirname(join(cwd, manifest)),
      );
      if (!declarationPath) continue;
      // Point values may carry exact numbers JavaScript would round.
      const declaration = JSON.parse(
        await readFile(declarationPath, "utf8"),
        (_, value, context) =>
          typeof value === "number" ? JSON.rawJSON(context.source) : value,
      );
      if (
        declaration === null ||
        typeof declaration !== "object" ||
        Array.isArray(declaration) ||
        JSON.isRawJSON(declaration)
      )
        throw new Error(`Expected a JSON object in ${declarationPath}`);
      if (declaration.protocol === protocol) continue;
      declaration.protocol = protocol;
      await writeFile(
        declarationPath,
        JSON.stringify(declaration, null, 2) + "\n",
      );
    }
  }
}
