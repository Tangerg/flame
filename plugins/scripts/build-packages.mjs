import {
  mkdtemp,
  mkdir,
  readdir,
  readFile,
  lstat,
  access,
  rename,
  rm,
} from "node:fs/promises";
import { dirname, join, relative, sep } from "node:path";
import { fileURLToPath } from "node:url";
import { parseArgs } from "node:util";
import {
  buildPlugin,
  pluginManifestName,
  validateArchiveDirectory,
  validateDestination,
} from "./build.mjs";

const releaseManifestName = "manifest.json";

async function checkReleaseInventory(directory) {
  const manifestPath = join(directory, releaseManifestName);
  if (!(await lstat(manifestPath)).isFile())
    throw new Error(
      `replacement requires a release manifest at ${manifestPath}`,
    );
  const manifest = JSON.parse(await readFile(manifestPath, "utf8"));
  if (
    typeof manifest?.package !== "string" ||
    typeof manifest.version !== "string" ||
    !Array.isArray(manifest.artifacts) ||
    manifest.artifacts.some((artifact) => typeof artifact?.path !== "string")
  )
    throw new Error(`invalid release inventory at ${manifestPath}`);
  const owned = new Set(manifest.artifacts.map(({ path }) => path));
  if (!owned.has(pluginManifestName))
    throw new Error(
      `release inventory omits ${pluginManifestName} at ${manifestPath}`,
    );
  owned.add(releaseManifestName);
  for (const entry of await readdir(directory, {
    recursive: true,
    withFileTypes: true,
  })) {
    if (entry.isDirectory()) continue;
    const path = relative(directory, join(entry.parentPath, entry.name))
      .split(sep)
      .join("/");
    if (!entry.isFile() || !owned.delete(path))
      throw new Error(`cannot replace unowned path ${join(directory, path)}`);
  }
  if (owned.size > 0)
    throw new Error(`incomplete release inventory at ${manifestPath}`);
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
  if (!directory.isDirectory())
    throw new Error(
      `replacement requires a plugin catalog directory at ${output}`,
    );
  const entries = await readdir(output, { withFileTypes: true });
  if (entries.length === 0)
    throw new Error(`replacement requires completed releases at ${output}`);
  for (const entry of entries) {
    const path = join(output, entry.name);
    if (!entry.isDirectory())
      throw new Error(`cannot replace unowned path ${path}`);
    await checkReleaseInventory(path);
  }
  return true;
}

const source = fileURLToPath(new URL("../", import.meta.url));
const { values } = parseArgs({
  options: {
    output: { type: "string" },
    os: { type: "string" },
    arch: { type: "string" },
    plugin: { type: "string" },
    archives: { type: "string" },
    "package-tool": { type: "string" },
    replace: { type: "boolean", default: false },
  },
});
await validateDestination(source, values.output);
await validateArchiveDirectory(values.output, values.archives);
// Resolve the selection to a validated build plan before any output is touched.
// Enumerating all plugins skips ordinary directories; an explicit --plugin must
// name a real plugin and the plan must be non-empty, so a missing or non-plugin
// selection cannot replace an existing release with an empty directory.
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
let plan = plugins;
if (values.plugin !== undefined) {
  if (!plugins.includes(values.plugin)) {
    throw new Error(
      `no plugin named ${JSON.stringify(values.plugin)}; available: ${plugins.join(", ")}`,
    );
  }
  plan = [values.plugin];
}
if (plan.length === 0) {
  throw new Error("no plugins found to build");
}
await existingCatalog(values.output, values.replace);
await mkdir(dirname(values.output), { recursive: true });
const stage = await mkdtemp(join(dirname(values.output), ".flame-plugins-"));
let preserveStage = false;
try {
  const target = join(stage, "plugins");
  await mkdir(target);
  for (const name of plan) {
    await buildPlugin({
      ...values,
      source: join(source, name),
      output: join(target, name),
      packageTool: values["package-tool"],
    });
  }
  const previous = (await existingCatalog(values.output, values.replace))
    ? join(stage, "previous")
    : undefined;
  if (previous) await rename(values.output, previous);
  try {
    await rename(target, values.output);
  } catch (failure) {
    if (previous) {
      try {
        await rename(previous, values.output);
      } catch (restoration) {
        preserveStage = true;
        throw new AggregateError(
          [failure, restoration],
          `previous plugin catalog retained at ${previous}`,
        );
      }
    }
    throw failure;
  }
} finally {
  if (!preserveStage) await rm(stage, { recursive: true, force: true });
}
