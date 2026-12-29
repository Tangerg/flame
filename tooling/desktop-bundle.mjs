import { copyFile, mkdir } from "node:fs/promises";
import { extname, join, resolve } from "node:path";
import { parseArgs } from "node:util";
import product from "../apps/desktop/build/product.generated.json" with { type: "json" };
import { publishDirectory } from "./publish-directory.mjs";
import { root, run } from "./repository.mjs";

const { values } = parseArgs({
  options: {
    output: { type: "string" },
    binary: { type: "string" },
    plist: { type: "string" },
  },
});
const { output, binary, plist } = values;
if (process.platform !== "darwin") {
  throw new Error("Desktop packaging requires macOS");
}
if (!output || extname(output) !== ".app" || !binary || !plist) {
  throw new Error("Desktop packaging requires a .app output, binary and plist");
}

const assets = join(root, "apps/desktop/build/darwin");
await publishDirectory(resolve(output), {
  prepare: async (candidate) => {
    const contents = join(candidate, "Contents");
    const executables = join(contents, "MacOS");
    const resources = join(contents, "Resources");
    await mkdir(executables, { recursive: true });
    await mkdir(resources);
    await copyFile(binary, join(executables, product.slug));
    await copyFile(plist, join(contents, "Info.plist"));
    await copyFile(join(assets, "icons.icns"), join(resources, "icons.icns"));
    try {
      await copyFile(join(assets, "Assets.car"), join(resources, "Assets.car"));
    } catch (error) {
      if (error.code !== "ENOENT") throw error;
    }
    run("codesign", ["--force", "--sign", "-", candidate]);
    run("codesign", ["--verify", "--strict", candidate]);
  },
});
