import { glob, readFile } from "node:fs/promises";
import { dirname, join } from "node:path";
import {
  pluginManifestName,
  readDeclaration,
  readPackageManifest,
  writeDeclaration,
} from "./plugins/build.mjs";

export async function projectDeclarationProtocols(repository) {
  const projection = join(
    repository,
    "sdk/typescript/backend/src/protocol.generated.json",
  );
  const protocol = JSON.parse(await readFile(projection, "utf8"))?.constants
    ?.contractProtocol;
  if (typeof protocol !== "string" || protocol === "") {
    throw new Error(`Missing compiled plugin protocol in ${projection}`);
  }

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
      const declaration = await readDeclaration(declarationPath);
      if (declaration.protocol === protocol) continue;
      declaration.protocol = protocol;
      await writeDeclaration(declarationPath, declaration);
    }
  }
}
