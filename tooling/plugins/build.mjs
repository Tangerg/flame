import {
  access,
  cp,
  mkdir,
  readFile,
  realpath,
  rm,
  writeFile,
} from "node:fs/promises";
import { execFile } from "node:child_process";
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
  if (!isAbsolute(source) || !isAbsolute(output))
    throw new Error("source and output must be absolute directories");
  const from = await realpath(source),
    to = await physical(output);
  if (containsPath(from, to) || containsPath(to, from))
    throw new Error("build destinations must be outside the plugin source");
}
export async function validateArchiveDirectory(output, archives) {
  if (!archives) return;
  if (!isAbsolute(archives))
    throw new Error("archive directory must be absolute");
  if (containsPath(await physical(output), await physical(archives)))
    throw new Error("archive directory must be outside the build output");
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
  )
    throw new Error("plugin build requires a package-relative resource path");
  return value;
}

export async function resolvePackageResource(resources, value) {
  const root = await realpath(resources);
  const target = join(root, resourcePath(value));
  if (!containsPath(root, await physical(target)))
    throw new Error(`plugin resource resolves outside its package: ${value}`);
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
  )
    throw new Error(`Expected a JSON object in ${path}`);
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
  const { backend } = declaration;
  if (backend !== undefined) {
    const module = resourcePath(backend?.entry).endsWith(".mjs");
    if (backend.runtime !== "native" && !(backend.runtime === "node" && module))
      throw new Error("a backend is a native executable or a Node module");
  }
  return { resources, manifest, declaration };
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

async function buildNodeBackend(entry, { source, output }) {
  const { default: protocol } = await import("@flame/backend-sdk/protocol", {
    with: { type: "json" },
  });
  const { buildBackend } = await import("@flame/backend-sdk/build");
  const { rolldown } = await import("rolldown");
  await buildBackend({
    target: protocol.constants.nodeTarget,
    compiler: rolldown,
    input: join(source, entry.slice(0, -4) + ".ts"),
    directory: dirname(join(output, entry)),
    entryFileName: basename(entry),
  });
}

async function buildDeclaredBackend(declaration, options) {
  const { backend } = declaration;
  if (backend.runtime === "node")
    return buildNodeBackend(backend.entry, options);
  if (options.os !== "windows")
    return buildNativeBackend(backend.entry, options);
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
export async function buildDeclaredComponent({ project, resources }) {
  const plan = await readBuildPlan(project);
  const components = plan.declaration.components ?? [];
  const entries = new Set(components.map(({ entry }) => entry));
  if (entries.size !== 1)
    throw new Error("component contributions must share one declared entry");
  const [entry] = entries;
  const [{ rolldown }, { buildComponent }] = await Promise.all([
    import("rolldown"),
    import("@flame/component-sdk/build"),
  ]);
  await buildComponent({
    compiler: rolldown,
    input: join(project, "component/component.tsx"),
    output: await resolvePackageResource(resources, entry),
    expectedExports: components.map((component) => component.export),
  });
}

async function archivePath(plan, { source, archives, os, arch }) {
  if (!archives) return;
  await validateDestination(source, archives);
  const { name, version } = plan.manifest;
  for (const value of [name, version])
    if (
      typeof value !== "string" ||
      !/^[a-zA-Z0-9][a-zA-Z0-9.+-]{0,127}$/.test(value)
    )
      throw new Error("plugin archive requires a bounded name and version");
  const target = isNative(plan) ? `-${os}-${arch}` : "";
  return join(archives, `plugin-${name}-${version}${target}.zip`);
}

async function runPackageTool(packageTool, args, source) {
  const env = { ...process.env, GOOS: "", GOARCH: "" };
  const bundled = fileURLToPath(
    new URL(
      "./tools/pluginpack" + (process.platform === "win32" ? ".exe" : ""),
      import.meta.url,
    ),
  );
  if (packageTool || (await exists(bundled))) {
    return run(packageTool ?? bundled, args, {
      cwd: source,
      env,
      maxBuffer: TOOL_OUTPUT_BYTES,
    });
  }
  const runtimeModule = fileURLToPath(
    new URL("../../runtime/", import.meta.url),
  );
  if (!(await exists(join(runtimeModule, "cmd/pluginpack/main.go"))))
    throw new Error(
      "independent author builds require their prebuilt pluginpack tool",
    );
  return run("go", ["run", "./cmd/pluginpack", ...args], {
    cwd: runtimeModule,
    env,
    maxBuffer: TOOL_OUTPUT_BYTES,
  });
}

export async function buildPlugin(options) {
  const { source, output, os, arch, archives, archiveURL, packageTool } =
    options;
  await validateDestination(source, output);
  await validateArchiveDirectory(output, archives);
  if (packageTool !== undefined && !isAbsolute(packageTool))
    throw new Error("package tool must be an absolute executable path");
  const plan = await readBuildPlan(source);
  const archive = await archivePath(plan, options);
  if (archiveURL && !archive)
    throw new Error("a catalog entry requires --archives");
  const packageArgs = [
    "--source",
    output,
    ...(isNative(plan) ? ["--os", os, "--arch", arch] : []),
    ...(archive ? ["--archive", archive] : []),
    ...(archiveURL ? ["--archive-url", archiveURL] : []),
  ];
  await mkdir(output);
  try {
    await cp(join(source, "package"), output, { recursive: true });
    if (plan.declaration.components?.length)
      await buildDeclaredComponent({ project: source, resources: output });
    if (plan.declaration.backend)
      await buildDeclaredBackend(plan.declaration, options);
    if (archive) await mkdir(archives, { recursive: true });
    const { stdout } = await runPackageTool(packageTool, packageArgs, source);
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
      source: { type: "string" },
      output: { type: "string" },
      os: { type: "string" },
      arch: { type: "string" },
      archives: { type: "string" },
      "archive-url": { type: "string" },
      "package-tool": { type: "string" },
    },
  });
  if (!values.source || !values.output)
    throw new Error("--source and --output are required");
  const entry = await buildPlugin({
    ...values,
    source: resolve(values.source),
    packageTool: values["package-tool"],
    archiveURL: values["archive-url"],
  });
  if (values["archive-url"]) process.stdout.write(entry);
}
