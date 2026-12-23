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

export async function readBuildPlan(source) {
  const resources = join(source, "package");
  const { manifest, declarationPath } = await readPackageManifest(resources);
  const declaration = declarationPath
    ? JSON.parse(await readFile(declarationPath, "utf8"))
    : {};
  const backends = declaration.managedBackends ?? [];
  if (!Array.isArray(backends))
    throw new Error("managed backends must be an array");
  const ids = new Set();
  for (const { id, runtime, entry, args, receiptDatabase, ...extra } of backends) {
    const node =
      runtime === "node" &&
      args === undefined &&
      resourcePath(entry).endsWith(".mjs");
    const native =
      runtime === "native" &&
      entry === `bin/${id}` &&
      (args === undefined ||
        (Array.isArray(args) && args.every((arg) => typeof arg === "string")));
    if (
      typeof id !== "string" ||
      !/^[a-zA-Z0-9][a-zA-Z0-9._-]{0,127}$/.test(id) ||
      ids.has(id) ||
      (receiptDatabase !== undefined && typeof receiptDatabase !== "string") ||
      Object.keys(extra).length !== 0 ||
      !(node || native)
    )
      throw new Error(
        "invalid or duplicate managed backend startup declaration",
      );
    ids.add(id);
  }
  return {
    resources,
    manifest,
    declaration,
    managed: backends.filter((backend) => backend.runtime === "node"),
    native: backends.filter((backend) => backend.runtime === "native"),
  };
}
// Go builds and pluginpack can report large diagnostics; keep them whole.
const TOOL_OUTPUT_BYTES = 32 * 1024 * 1024;

async function buildNativeBackends(plan, { source, output, os, arch }) {
  await mkdir(join(output, "bin"));
  for (const backend of plan.native) {
    const executable = backend.id + (os === "windows" ? ".exe" : "");
    await run(
      "go",
      [
        "build",
        "-trimpath",
        "-buildvcs=false",
        "-ldflags=-s -w",
        "-o",
        join(output, "bin", executable),
        "./backend",
      ],
      {
        cwd: source,
        env: { ...process.env, CGO_ENABLED: "0", GOOS: os, GOARCH: arch },
        maxBuffer: TOOL_OUTPUT_BYTES,
      },
    );
    backend.entry = `bin/${executable}`;
  }
  // The packaged declaration names each executable as built for its target.
  if (os === "windows")
    await writeFile(
      await resolvePackageResource(
        output,
        plan.manifest.extensions["io.github.tangerg.flame"].declaration,
      ),
      JSON.stringify(plan.declaration, null, 2) + "\n",
    );
}

async function buildManagedBackends(backends, { source, output }) {
  const { default: protocol } = await import("@flame/backend-sdk/protocol", {
    with: { type: "json" },
  });
  const { buildBackend } = await import("@flame/backend-sdk/build");
  const { rolldown } = await import("rolldown");
  for (const backend of backends)
    await buildBackend({
      target: protocol.constants.nodeTarget,
      compiler: rolldown,
      input: join(source, backend.entry.slice(0, -4) + ".ts"),
      directory: dirname(join(output, backend.entry)),
      entryFileName: basename(backend.entry),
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
  const target = plan.native.length ? `-${os}-${arch}` : "";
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
    ...(plan.native.length ? ["--os", os, "--arch", arch] : []),
    ...(archive ? ["--archive", archive] : []),
    ...(archiveURL ? ["--archive-url", archiveURL] : []),
  ];
  await mkdir(output);
  try {
    await cp(join(source, "package"), output, { recursive: true });
    if (plan.declaration.components?.length)
      await buildDeclaredComponent({ project: source, resources: output });
    if (plan.native.length) await buildNativeBackends(plan, options);
    if (plan.managed.length) await buildManagedBackends(plan.managed, options);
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
