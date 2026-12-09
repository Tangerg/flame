import { cp, mkdir, mkdtemp, rm, writeFile } from "node:fs/promises";
import { existsSync } from "node:fs";
import { tmpdir } from "node:os";
import { delimiter, dirname, join, relative, resolve } from "node:path";
import { pathToFileURL } from "node:url";
import { root, run } from "./repository.mjs";

const moduleProxyDirectory = (repository) =>
  join(repository, "out/module-proxy");

export function workspaceGoEnvironment(
  workspace = join(root, "go.work"),
  env = process.env,
) {
  // Detached and offline builds must keep the compiler selected by the workspace launcher.
  const toolchainRoot = run(
    "go",
    ["env", "GOROOT"],
    dirname(workspace),
    { ...env, GOWORK: workspace },
    true,
  )
    .toString()
    .trim();
  return localGoEnvironment(toolchainRoot, env);
}

export function localGoEnvironment(toolchainRoot, env = process.env) {
  return {
    ...env,
    GOROOT: toolchainRoot,
    GOTOOLCHAIN: "local",
    PATH: [join(toolchainRoot, "bin"), env.PATH]
      .filter(Boolean)
      .join(delimiter),
  };
}

export function goWorkspaceMembers(repository = root) {
  const workspace = join(repository, "go.work");
  const env = { ...workspaceGoEnvironment(workspace), GOWORK: workspace };
  return JSON.parse(
    run("go", ["work", "edit", "-json"], repository, env, true),
  ).Use.map((entry) => {
    const directory = resolve(repository, entry.DiskPath);
    const manifest = JSON.parse(
      run(
        "go",
        ["mod", "edit", "-json"],
        directory,
        { ...env, GOWORK: "off" },
        true,
      ),
    );
    return { directory, manifest };
  });
}
export async function prepareGoDependencies(repository, env) {
  const scratch = await mkdtemp(join(tmpdir(), "flame-module-dependencies-"));
  try {
    for (const { directory } of goWorkspaceMembers(repository)) {
      const prepared = await mkdtemp(join(scratch, "module-"));
      await cp(join(directory, "go.mod"), join(prepared, "go.mod"));
      if (existsSync(join(directory, "go.sum")))
        await cp(join(directory, "go.sum"), join(prepared, "go.sum"));
      // Downloads may add checksums; the checked-out manifests must not change.
      // The member stays the module root so its checkout replacements resolve.
      run(
        "go",
        ["mod", "download", `-modfile=${join(prepared, "go.mod")}`, "all"],
        directory,
        { ...env, GOWORK: "off" },
      );
    }
  } finally {
    await rm(scratch, { recursive: true, force: true });
  }
}

const sdkModule = "github.com/Tangerg/flame/sdk/go";
const sdkDirectory = "sdk/go";

// Author exports consume the Go SDK as a standard module. Its pseudo-version
// names the exported commit, so one version always carries the same bytes.
export async function moduleArtifacts({
  repository = root,
  revision = "HEAD",
  output = moduleProxyDirectory(repository),
  offline = false,
} = {}) {
  const git = (...args) =>
    run("git", args, repository, process.env, true).toString().trim();
  const frozen = git("rev-parse", `${revision}^{commit}`);
  const readFrozen = (path) =>
    run("git", ["show", `${frozen}:${path}`], repository, process.env, true);
  const bootstrap = await mkdtemp(join(tmpdir(), "flame-proxy-tool-"));
  try {
    const frozenWork = join(bootstrap, "source.work");
    await writeFile(frozenWork, readFrozen("go.work"));
    const toolEnv = {
      ...workspaceGoEnvironment(frozenWork, {
        ...process.env,
        GONOPROXY: "none",
        ...(offline ? { GOPROXY: "off" } : {}),
      }),
      GOWORK: "off",
    };
    let manifestSequence = 0;
    const manifestAt = async (path) => {
      const file = join(bootstrap, `manifest-${manifestSequence++}.mod`);
      await writeFile(file, readFrozen(path));
      return JSON.parse(
        run("go", ["mod", "edit", "-json", file], bootstrap, toolEnv, true),
      );
    };
    const tooling = await manifestAt("tooling/go.mod");
    const bootstrapRequires = ["golang.org/x/mod", "golang.org/x/sys"].map(
      (path) => {
        const version = tooling.Require?.find(
          (dependency) => dependency.Path === path,
        )?.Version;
        if (!version)
          throw new Error(
            `module proxy requires tooling's selected ${path} dependency`,
          );
        return `\t${path} ${version}`;
      },
    );
    await writeFile(
      join(bootstrap, "go.mod"),
      `module flame.invalid/module-proxy\n\ngo ${tooling.Go}\n\nrequire (\n${bootstrapRequires.join("\n")}\n)\n`,
    );
    await writeFile(join(bootstrap, "go.sum"), readFrozen("tooling/go.sum"));
    for (const file of git(
      "ls-tree",
      "-r",
      "--name-only",
      frozen,
      "--",
      "tooling/moduleproxy",
    ).split("\n")) {
      if (!file) continue;
      const target = join(bootstrap, relative("tooling/moduleproxy", file));
      await mkdir(dirname(target), { recursive: true });
      await writeFile(target, readFrozen(file));
    }
    const tool = join(bootstrap, "module-proxy");
    run(
      "go",
      ["build", "-buildvcs=false", "-mod=readonly", "-o", tool, "."],
      bootstrap,
      toolEnv,
    );
    const manifest = await manifestAt(`${sdkDirectory}/go.mod`);
    if (manifest.Module.Path !== sdkModule)
      throw new Error(`module proxy: ${sdkDirectory} must declare ${sdkModule}`);
    if (manifest.Replace?.length)
      throw new Error("module proxy: the Go SDK must not replace dependencies");
    const committed = new Date(Number(git("show", "-s", "--format=%ct", frozen)) * 1000);
    const time = committed.toISOString().replace(/\.\d{3}Z$/, "Z");
    const version = `v0.0.0-${time.replaceAll(/\D/g, "")}-${frozen.slice(0, 12)}`;
    const tree = git("rev-parse", `${frozen}:${sdkDirectory}`);
    run(
      tool,
      [
        "--repository",
        repository,
        "--tree",
        tree,
        "--time",
        time,
        "--output",
        output,
        "--module",
        sdkModule,
        "--version",
        version,
      ],
      repository,
      toolEnv,
    );
    return {
      proxy: output,
      revision: frozen,
      toolchainRoot: toolEnv.GOROOT,
      sdk: { path: sdkModule, version, tree, go: manifest.Go, revision: frozen },
    };
  } finally {
    await rm(bootstrap, { recursive: true, force: true });
  }
}

export function proxyEnvironment(
  proxy,
  {
    goEnvironment = workspaceGoEnvironment(),
    offline = false,
    includeModuleCache = false,
  } = {},
) {
  const proxies = [pathToFileURL(proxy).href];
  if (includeModuleCache) {
    const cache = run("go", ["env", "GOMODCACHE"], root, goEnvironment, true)
      .toString()
      .trim();
    proxies.push(pathToFileURL(join(cache, "cache/download")).href);
  }
  proxies.push(offline ? "off" : "https://proxy.golang.org");
  return {
    ...goEnvironment,
    GONOPROXY: "none",
    GONOSUMDB: "github.com/Tangerg/flame",
    GOPROXY: proxies.join(","),
  };
}

// All binaries in one product distribution share the workspace build list.
export function productBuildEnvironment() {
  const workspace = join(root, "go.work");
  return { ...workspaceGoEnvironment(workspace), GOWORK: workspace };
}
