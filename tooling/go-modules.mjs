import { cp, mkdir, mkdtemp, rm, writeFile } from "node:fs/promises";
import { existsSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join, relative, resolve } from "node:path";
import { pathToFileURL } from "node:url";
import { root, run } from "./repository.mjs";

const moduleProxyDirectory = (repository) =>
  join(repository, "out/module-proxy");

export function goWorkspaceMembers(repository = root) {
  const env = { ...process.env, GOWORK: join(repository, "go.work") };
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
// A directory tree survives patch application and rebasing without pinning
// an unpublished commit from another checkout.
function resolveModuleSource(repository, key, pinned, directory) {
  const isCommit = typeof pinned === "string";
  if (
    !isCommit &&
    (!/^[a-f0-9]{40}$/.test(pinned.tree) || typeof pinned.time !== "string")
  )
    throw new Error(`module proxy: invalid tree pin for ${key}`);
  const source = run(
    "git",
    ["rev-parse", isCommit ? `${pinned}^{commit}` : `${pinned.tree}^{tree}`],
    repository,
    process.env,
    true,
  )
    .toString()
    .trim();
  if (isCommit) return { source, directory, timeArgs: [] };
  if (pinned.tree !== source)
    throw new Error(
      `module proxy: pin for ${key} does not identify a directory tree`,
    );
  return { source, directory: "", timeArgs: ["--tree-time", pinned.time] };
}
export async function moduleArtifacts({
  repository = root,
  revision = "HEAD",
  output = moduleProxyDirectory(repository),
  offline = false,
  targets,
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
    let manifestSequence = 0;
    const manifestAt = async (commit, path) => {
      const file = join(bootstrap, `manifest-${manifestSequence++}.mod`);
      await writeFile(file, readFrozen(commit, path));
      return JSON.parse(
        run(
          "go",
          ["mod", "edit", "-json", file],
          bootstrap,
          { ...process.env, GOWORK: "off", GOTOOLCHAIN: "local" },
          true,
        ),
      );
    };
    const frozenWork = join(bootstrap, "source.work");
    await writeFile(frozenWork, readFrozen(frozen, "go.work"));
    const workspace = JSON.parse(
      run(
        "go",
        ["work", "edit", "-json", frozenWork],
        bootstrap,
        process.env,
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
    const toolEnv = {
      ...process.env,
      GOWORK: "off",
      GOTOOLCHAIN: "local",
      GONOPROXY: "none",
      ...(offline ? { GOPROXY: "off" } : {}),
    };
    run(
      "go",
      ["build", "-buildvcs=false", "-mod=readonly", "-o", tool, "."],
      bootstrap,
      toolEnv,
    );
    const candidates = JSON.parse(readFrozen(frozen, "module-candidates.json"));
    const own = (path) => members.has(path);
    const requested =
      targets ??
      [...members.values()].flatMap(({ manifest }) =>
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
      const member = members.get(path);
      if (!member)
        throw new Error(
          `module proxy: target is not a workspace member: ${path}`,
        );
      const pinned = candidates[path]?.[version];
      if (!pinned)
        throw new Error(
          `module proxy: ${key} has no pinned source in module-candidates.json`,
        );
      const { source, directory, timeArgs } = resolveModuleSource(
        repository,
        key,
        pinned,
        member.directory,
      );
      visiting.add(key);
      const manifest = await manifestAt(
        source,
        directory ? `${directory}/go.mod` : "go.mod",
      );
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
          "--revision",
          source,
          "--output",
          output,
          "--module",
          path,
          "--version",
          version,
          "--subdir",
          directory,
          ...timeArgs,
        ],
        repository,
        toolEnv,
      );
      artifacts[key] = {
        path,
        version,
        revision: source,
        directory,
        go: manifest.Go,
      };
      visiting.delete(key);
    };
    for (const target of requested) await prepare(target);
    return {
      proxy: output,
      revision: frozen,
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
  { offline = false } = {},
) {
  return {
    ...process.env,
    GOTOOLCHAIN: "local",
    GONOPROXY: "none",
    GONOSUMDB: "github.com/Tangerg/flame",
    GOPROXY:
      pathToFileURL(proxy).href +
      (offline ? ",off" : ",https://proxy.golang.org"),
  };
}

// All binaries in one product distribution resolve the same Runtime and plugin contracts.
export function productBuildEnvironment() {
  return {
    ...proxyEnvironment(),
    GOWORK: join(root, "go.work"),
  };
}
