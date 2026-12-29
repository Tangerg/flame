import {
  access,
  lstat,
  mkdir,
  readdir,
  readFile,
  writeFile,
} from "node:fs/promises";
import { join, relative, sep } from "node:path";
import { fileURLToPath } from "node:url";
import { parseArgs } from "node:util";
import { publishDirectory } from "../publish-directory.mjs";
import {
  buildPlugin,
  pluginManifestName,
  validateArchiveDirectory,
  validateDestination,
} from "./build.mjs";

const releaseManifestName = "manifest.json";
const distributionPreset = "preset.json";

async function checkReleaseInventory(directory) {
  const manifestPath = join(directory, releaseManifestName);
  if (!(await lstat(manifestPath)).isFile()) {
    throw new Error(
      `replacement requires a release manifest at ${manifestPath}`,
    );
  }
  const manifest = JSON.parse(await readFile(manifestPath, "utf8"));
  if (
    typeof manifest?.package !== "string" ||
    typeof manifest.version !== "string" ||
    !Array.isArray(manifest.artifacts) ||
    manifest.artifacts.some((artifact) => typeof artifact?.path !== "string")
  ) {
    throw new Error(`invalid release inventory at ${manifestPath}`);
  }
  const owned = new Set(manifest.artifacts.map(({ path }) => path));
  if (!owned.has(pluginManifestName)) {
    throw new Error(
      `release inventory omits ${pluginManifestName} at ${manifestPath}`,
    );
  }
  owned.add(releaseManifestName);
  for (const entry of await readdir(directory, {
    recursive: true,
    withFileTypes: true,
  })) {
    if (entry.isDirectory()) continue;
    const path = relative(directory, join(entry.parentPath, entry.name))
      .split(sep)
      .join("/");
    if (!entry.isFile() || !owned.delete(path)) {
      throw new Error(`cannot replace unowned path ${join(directory, path)}`);
    }
  }
  if (owned.size > 0) {
    throw new Error(`incomplete release inventory at ${manifestPath}`);
  }
}

async function existingCatalog(output, replace) {
  let directory;
  try {
    directory = await lstat(output);
  } catch (error) {
    if (error.code === "ENOENT") return false;
    throw error;
  }
  if (!replace) throw new Error(`build output already exists at ${output}`);
  if (!directory.isDirectory()) {
    throw new Error(
      `replacement requires a plugin catalog directory at ${output}`,
    );
  }
  const entries = await readdir(output, { withFileTypes: true });
  if (entries.length === 0) {
    throw new Error(`replacement requires completed releases at ${output}`);
  }
  for (const entry of entries) {
    const path = join(output, entry.name);
    if (entry.name === distributionPreset && entry.isFile()) continue;
    if (!entry.isDirectory()) {
      throw new Error(`cannot replace unowned path ${path}`);
    }
    await checkReleaseInventory(path);
  }
  return true;
}

const source = fileURLToPath(new URL("../../plugins/", import.meta.url));
const { values } = parseArgs({
  options: {
    output: { type: "string" },
    os: { type: "string" },
    arch: { type: "string" },
    plugin: { type: "string" },
    preset: { type: "string" },
    archives: { type: "string" },
    "package-tool": { type: "string" },
    replace: { type: "boolean", default: false },
  },
});
await validateDestination(source, values.output);
await validateArchiveDirectory(values.output, values.archives);
const plugins = [];
for (const entry of await readdir(source, { withFileTypes: true })) {
  if (!entry.isDirectory()) continue;
  try {
    await access(join(source, entry.name, "package", pluginManifestName));
  } catch (error) {
    if (error.code === "ENOENT") continue;
    throw error;
  }
  plugins.push(entry.name);
}
let plan;
let preset;
if (values.plugin !== undefined) {
  if (values.preset !== undefined) {
    throw new Error("--plugin and --preset cannot be combined");
  }
  plan = [values.plugin];
} else {
  preset = await readFile(values.preset ?? join(source, distributionPreset));
  const { packages } = JSON.parse(preset);
  if (
    !packages ||
    typeof packages !== "object" ||
    Array.isArray(packages) ||
    Object.values(packages).some((enabled) => typeof enabled !== "boolean")
  ) {
    throw new Error("distribution packages must map plugin names to booleans");
  }
  plan = Object.keys(packages).sort();
}
for (const name of plan) {
  if (!plugins.includes(name)) {
    throw new Error(
      `no plugin named ${JSON.stringify(name)}; available: ${plugins.join(", ")}`,
    );
  }
}
await existingCatalog(values.output, values.replace);
await publishDirectory(values.output, {
  prepare: async (candidate) => {
    await mkdir(candidate);
    if (preset) await writeFile(join(candidate, distributionPreset), preset);
    for (const name of plan) {
      await buildPlugin({
        ...values,
        source: join(source, name),
        output: join(candidate, name),
        packageTool: values["package-tool"],
      });
    }
  },
  admitReplacement: (output) => existingCatalog(output, values.replace),
});
