import {
  access,
  cp,
  mkdir,
  mkdtempDisposable,
  readFile,
  realpath,
  rm,
  writeFile,
} from "node:fs/promises";
import { execFile } from "node:child_process";
import { tmpdir } from "node:os";
import {
  basename,
  dirname,
  isAbsolute,
  join,
  relative,
  resolve,
  sep,
} from "node:path";
import { fileURLToPath } from "node:url";
import { parseArgs, promisify } from "node:util";

const run = promisify(execFile);
export const pluginManifestName = "plugin.json";

async function physical(path) {
  try {
    return await realpath(path);
  } catch (error) {
    if (error.code !== "ENOENT") throw error;
    return join(await physical(dirname(path)), basename(path));
  }
}
function containsPath(parent, child) {
  const path = relative(parent, child);
  return (
    path === "" ||
    (!isAbsolute(path) && path !== ".." && !path.startsWith(`..${sep}`))
  );
}
export async function validateDestination(source, output) {
  if (!isAbsolute(source) || !isAbsolute(output)) {
    throw new Error("source and output must be absolute directories");
  }
  const from = await realpath(source),
    to = await physical(output);
  if (containsPath(from, to) || containsPath(to, from)) {
    throw new Error("build destinations must be outside the plugin source");
  }
}
export async function validateArchiveDirectory(output, archives) {
  if (!archives) return;
  if (!isAbsolute(archives)) {
    throw new Error("archive directory must be absolute");
  }
  if (containsPath(await physical(output), await physical(archives))) {
    throw new Error("archive directory must be outside the build output");
  }
}
async function exists(path) {
  try {
    await access(path);
    return true;
  } catch (error) {
    if (error.code === "ENOENT") return false;
    throw error;
  }
}
export function resourcePath(value) {
  if (
    typeof value !== "string" ||
    value.includes("\\") ||
    isAbsolute(value) ||
    value.split("/").some((part) => !part || part === "." || part === "..")
  ) {
    throw new Error("plugin build requires a package-relative resource path");
  }
  return value;
}

export async function resolvePackageResource(resources, value) {
  const root = await realpath(resources);
  const target = join(root, resourcePath(value));
  if (!containsPath(root, await physical(target))) {
    throw new Error(`plugin resource resolves outside its package: ${value}`);
  }
  return join(await physical(dirname(target)), basename(target));
}

export async function readPackageManifest(resources) {
  const manifest = JSON.parse(
    await readFile(join(resources, pluginManifestName), "utf8"),
  );
  const reference =
    manifest.extensions?.["io.github.tangerg.flame"]?.declaration;
  const declarationPath =
    reference === undefined
      ? undefined
      : await resolvePackageResource(resources, reference);
  return { manifest, declarationPath };
}

export async function readDeclaration(path) {
  // Point values may carry exact numbers JavaScript would round.
  const declaration = JSON.parse(
    await readFile(path, "utf8"),
    (_, value, context) =>
      typeof value === "number" ? JSON.rawJSON(context.source) : value,
  );
  if (
    declaration === null ||
    typeof declaration !== "object" ||
    Array.isArray(declaration) ||
    JSON.isRawJSON(declaration)
  ) {
    throw new Error(`Expected a JSON object in ${path}`);
  }
  return declaration;
}

export function writeDeclaration(path, declaration) {
  return writeFile(path, JSON.stringify(declaration, null, 2) + "\n");
}

// The package tool owns the rules of a declaration. A build checks only what
// tells it how to compile the backend.
export async function readBuildPlan(source) {
  const resources = join(source, "package");
  const { manifest, declarationPath } = await readPackageManifest(resources);
  const declaration = declarationPath
    ? await readDeclaration(declarationPath)
    : {};
  const inputs = {};
  const { backend, components } = declaration;
  if (backend !== undefined) {
    const entry = resourcePath(backend?.entry);
    if (backend.runtime === "node" && entry.endsWith(".mjs")) {
      inputs.backend = join(source, entry.slice(0, -4) + ".ts");
    } else if (backend.runtime !== "native") {
      throw new Error("a backend is a native executable or a Node module");
    }
  }
  if (components?.length) {
    inputs.component = join(source, "component/component.tsx");
  }
  return { resources, manifest, declaration, inputs };
}

export const isNative = ({ declaration }) =>
  declaration.backend?.runtime === "native";
export const isManaged = ({ declaration }) =>
  declaration.backend?.runtime === "node";

// Go builds and pluginpack can report large diagnostics; keep them whole.
const TOOL_OUTPUT_BYTES = 32 * 1024 * 1024;

async function buildNativeBackend(entry, { source, output, os, arch }) {
  const executable = await resolvePackageResource(output, entry);
  await mkdir(dirname(executable), { recursive: true });
  await run(
    "go",
    [
      "build",
      "-trimpath",
      "-buildvcs=false",
      "-ldflags=-s -w",
      "-o",
      executable,
      "./backend",
    ],
    {
      cwd: source,
      env: { ...process.env, CGO_ENABLED: "0", GOOS: os, GOARCH: arch },
      maxBuffer: TOOL_OUTPUT_BYTES,
    },
  );
}

async function buildDeclaredBackend({ declaration, inputs }, options) {
  const { backend } = declaration;
  if (inputs.backend) {
    const { buildBackend } = await import("@flame/plugin-build/backend");
    return buildBackend({
      project: options.source,
      input: inputs.backend,
      directory: dirname(join(options.output, backend.entry)),
      entryFileName: basename(backend.entry),
    });
  }
  if (options.os !== "windows") {
    return buildNativeBackend(backend.entry, options);
  }
  const entry = `${backend.entry}.exe`;
  await buildNativeBackend(entry, options);
  // The packaged declaration names the executable as built for its target.
  const { declarationPath } = await readPackageManifest(options.output);
  await writeDeclaration(declarationPath, {
    ...declaration,
    backend: { ...backend, entry },
  });
}

// Release builds compile the declared component from source; packages never
// carry a prebuilt copy.
export async function buildDeclaredComponent(
  { declaration, inputs },
  resources,
) {
  if (!inputs.component) return;
  const { components } = declaration;
  const entries = new Set(components.map(({ entry }) => entry));
  if (entries.size !== 1) {
    throw new Error("component contributions must share one declared entry");
  }
  const [entry] = entries;
  const { buildComponent } = await import("@flame/plugin-build/component");
  await buildComponent({
    input: inputs.component,
    output: await resolvePackageResource(resources, entry),
    expectedExports: components.map((component) => component.export),
  });
}

async function archivePath(plan, { source, archives, os, arch }) {
  if (!archives) return;
  await validateDestination(source, archives);
  const { name, version } = plan.manifest;
  for (const value of [name, version]) {
    if (
      typeof value !== "string" ||
      !/^[a-zA-Z0-9][a-zA-Z0-9.+-]{0,127}$/.test(value)
    ) {
      throw new Error("plugin archive requires a bounded name and version");
    }
  }
  const target = isNative(plan) ? `-${os}-${arch}` : "";
  return join(archives, `plugin-${name}-${version}${target}.zip`);
}

export const buildFlags = {
  output: { type: "string" },
  os: { type: "string" },
  arch: { type: "string" },
  archives: { type: "string" },
  "package-tool": { type: "string" },
};

const packageToolName =
  "pluginpack" + (process.platform === "win32" ? ".exe" : "");

async function buildPackageTool(directory, env) {
  const runtimeModule = fileURLToPath(
    new URL("../../runtime/", import.meta.url),
  );
  if (!(await exists(join(runtimeModule, "cmd/pluginpack/main.go")))) {
    throw new Error(
      "independent author builds require their prebuilt pluginpack tool",
    );
  }
  const executable = join(directory, packageToolName);
  await run(
    "go",
    ["build", "-mod=readonly", "-o", executable, "./cmd/pluginpack"],
    {
      cwd: runtimeModule,
      env,
      maxBuffer: TOOL_OUTPUT_BYTES,
    },
  );
  return executable;
}

export async function buildPlugins(projects, flags) {
  if (projects.length === 0) return [];
  const { os, arch, archives } = flags;
  for (const { source, output } of projects) {
    await validateDestination(source, output);
    await validateArchiveDirectory(output, archives);
  }
  let packageTool = flags["package-tool"];
  if (packageTool !== undefined && !isAbsolute(packageTool)) {
    throw new Error("package tool must be an absolute executable path");
  }
  const bundled = fileURLToPath(
    new URL(`./tools/${packageToolName}`, import.meta.url),
  );
  if (!packageTool && (await exists(bundled))) packageTool = bundled;

  const env = { ...process.env, GOOS: "", GOARCH: "" };
  await using tools = packageTool
    ? null
    : await mkdtempDisposable(join(tmpdir(), "flame-pluginpack-"));
  if (tools) packageTool = await buildPackageTool(tools.path, env);
  const pack = (cwd, args) =>
    run(packageTool, args, { cwd, env, maxBuffer: TOOL_OUTPUT_BYTES });

  const target = { os, arch, archives, archiveURL: flags["archive-url"] };
  const entries = [];
  for (const project of projects) {
    entries.push(await buildPlugin({ ...project, ...target }, pack));
  }
  return entries;
}

async function buildPlugin(options, pack) {
  const { source, output, os, arch, archives, archiveURL } = options;
  const plan = await readBuildPlan(source);
  const archive = await archivePath(plan, options);
  if (archiveURL && !archive) {
    throw new Error("a catalog entry requires --archives");
  }
  const packageArgs = Object.entries({
    source: output,
    ...(isNative(plan) ? { os, arch } : {}),
    archive,
    "archive-url": archiveURL,
  }).flatMap(([name, value]) => (value ? [`--${name}`, value] : []));
  await mkdir(output);
  try {
    await cp(join(source, "package"), output, { recursive: true });
    await buildDeclaredComponent(plan, output);
    if (plan.declaration.backend) await buildDeclaredBackend(plan, options);
    if (archive) await mkdir(archives, { recursive: true });
    const { stdout } = await pack(source, packageArgs);
    return stdout;
  } catch (failure) {
    try {
      await rm(output, { recursive: true, force: true });
    } catch (cleanup) {
      throw new AggregateError(
        [failure, cleanup],
        "plugin build failed and its output could not be removed",
      );
    }
    throw failure;
  }
}
if (import.meta.main) {
  const { values } = parseArgs({
    options: {
      ...buildFlags,
      source: { type: "string" },
      "archive-url": { type: "string" },
    },
  });
  if (!values.source || !values.output) {
    throw new Error("--source and --output are required");
  }
  const [entry] = await buildPlugins(
    [{ source: resolve(values.source), output: values.output }],
    values,
  );
  if (values["archive-url"]) process.stdout.write(entry);
}
