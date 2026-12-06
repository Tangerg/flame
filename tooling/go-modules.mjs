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
      // Downloads may add checksums; the frozen module source must not change.
      run("go", ["mod", "download", "all"], prepared, {
        ...env,
        GOWORK: "off",
      });
    }
  } finally {
    await rm(scratch, { recursive: true, force: true });
  }
}
export async function moduleArtifacts({
  repository = root,
  revision = "HEAD",
  output = moduleProxyDirectory(repository),
  offline = false,
} = {}) {
  const frozen = run(
    "git",
    ["rev-parse", `${revision}^{commit}`],
    repository,
    process.env,
    true,
  )
    .toString()
    .trim();
  const readFrozen = (commit, path) =>
    run("git", ["show", `${commit}:${path}`], repository, process.env, true);
  const bootstrap = await mkdtemp(join(tmpdir(), "flame-proxy-tool-"));
  try {
    const frozenWork = join(bootstrap, "source.work");
    await writeFile(frozenWork, readFrozen(frozen, "go.work"));
    const toolEnv = {
      ...workspaceGoEnvironment(frozenWork, {
        ...process.env,
        GONOPROXY: "none",
        ...(offline ? { GOPROXY: "off" } : {}),
      }),
      GOWORK: "off",
    };
    let manifestSequence = 0;
    const manifestAt = async (commit, path) => {
      const file = join(bootstrap, `manifest-${manifestSequence++}.mod`);
      await writeFile(file, readFrozen(commit, path));
      return JSON.parse(
        run("go", ["mod", "edit", "-json", file], bootstrap, toolEnv, true),
      );
    };
    const workspace = JSON.parse(
      run(
        "go",
        ["work", "edit", "-json", frozenWork],
        bootstrap,
        toolEnv,
        true,
      ),
    );
    const members = new Map();
    for (const entry of workspace.Use) {
      const directory = relative(
        repository,
        resolve(repository, entry.DiskPath),
      ).replaceAll("\\", "/");
      if (!directory || directory.startsWith("../"))
        throw new Error(
          "module proxy: members must be repository subdirectories",
        );
      const manifest = await manifestAt(frozen, `${directory}/go.mod`);
      members.set(manifest.Module.Path, { directory, manifest });
    }
    const tooling = await manifestAt(frozen, "tooling/go.mod");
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
    await writeFile(
      join(bootstrap, "go.sum"),
      readFrozen(frozen, "tooling/go.sum"),
    );
    const files = run(
      "git",
      ["ls-tree", "-r", "--name-only", frozen, "--", "tooling/moduleproxy"],
      repository,
      process.env,
      true,
    )
      .toString()
      .trim()
      .split("\n");
    for (const file of files) {
      if (!file) continue;
      const target = join(bootstrap, relative("tooling/moduleproxy", file));
      await mkdir(dirname(target), { recursive: true });
      await writeFile(target, readFrozen(frozen, file));
    }
    const tool = join(bootstrap, "module-proxy");
    run(
      "go",
      ["build", "-buildvcs=false", "-mod=readonly", "-o", tool, "."],
      bootstrap,
      toolEnv,
    );
    const candidates = JSON.parse(readFrozen(frozen, "module-candidates.json"));
    const own = (path) => members.has(path);
    const requested = [...members.values()].flatMap(({ manifest }) =>
      (manifest.Require ?? [])
        .filter((dependency) => own(dependency.Path))
        .map((dependency) => ({
          path: dependency.Path,
          version: dependency.Version,
        })),
    );
    const artifacts = {};
    const visiting = new Set();
    const prepare = async ({ path, version }) => {
      const key = `${path}@${version}`;
      if (artifacts[key]) return;
      if (visiting.has(key))
        throw new Error(`module proxy: candidate dependency cycle at ${key}`);
      const pin = candidates[path]?.[version];
      if (!pin)
        throw new Error(
          `module proxy: ${key} has no pinned source in module-candidates.json`,
        );
      if (
        typeof pin.tree !== "string" ||
        !/^[0-9a-f]{40}$/.test(pin.tree) ||
        typeof pin.time !== "string"
      )
        throw new Error(`module proxy: invalid tree pin for ${key}`);
      visiting.add(key);
      const manifest = await manifestAt(pin.tree, "go.mod");
      if (manifest.Module.Path !== path)
        throw new Error(`module proxy: source module does not match ${key}`);
      for (const dependency of manifest.Require ?? []) {
        if (own(dependency.Path))
          await prepare({ path: dependency.Path, version: dependency.Version });
        else if (dependency.Path === "github.com/Tangerg/flame")
          throw new Error(
            `module proxy: ${key} still requires the retired root module`,
          );
      }
      run(
        tool,
        [
          "--repository",
          repository,
          "--tree",
          pin.tree,
          "--time",
          pin.time,
          "--output",
          output,
          "--module",
          path,
          "--version",
          version,
        ],
        repository,
        toolEnv,
      );
      artifacts[key] = {
        path,
        version,
        tree: pin.tree,
        go: manifest.Go,
      };
      visiting.delete(key);
    };
    for (const target of requested) await prepare(target);
    return {
      proxy: output,
      revision: frozen,
      toolchainRoot: toolEnv.GOROOT,
      modules: artifacts,
      members: Object.fromEntries(
        [...members].map(([path, { directory, manifest }]) => [
          path,
          {
            directory,
            requires: Object.fromEntries(
              (manifest.Require ?? []).map((item) => [item.Path, item.Version]),
            ),
          },
        ]),
      ),
    };
  } finally {
    await rm(bootstrap, { recursive: true, force: true });
  }
}

export function proxyEnvironment(
  proxy = moduleProxyDirectory(root),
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

// All binaries in one product distribution resolve the same Runtime and plugin contracts.
export function productBuildEnvironment() {
  return {
    ...proxyEnvironment(),
    GOWORK: join(root, "go.work"),
  };
}
