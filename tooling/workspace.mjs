import { execFileSync } from "node:child_process";
import {
  cp,
  mkdir,
  mkdtemp,
  readFile,
  readdir,
  realpath,
  rm,
  symlink,
  writeFile,
} from "node:fs/promises";
import { existsSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join, relative, resolve } from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";
import { stageNode } from "./node-companion.mjs";

export const root = fileURLToPath(new URL("../", import.meta.url));

const wireValidator = "packages/go-sdk/protocol/wire_constraints.generated.go";
const wireEnumVocabulary = "packages/go-sdk/protocol/wire_enums.generated.go";

export function run(
  command,
  args,
  cwd = root,
  env = process.env,
  capture = false,
) {
  return execFileSync(command, args, {
    cwd,
    env,
    stdio: capture ? ["ignore", "pipe", "pipe"] : "inherit",
    maxBuffer: 64 * 1024 * 1024,
  });
}
const json = async (path) => JSON.parse(await readFile(path, "utf8"));
export async function workspaces(repository = root) {
  const manifest = await json(join(repository, "package.json"));
  return Promise.all(
    manifest.workspaces.map(async (directory) => ({
      directory: join(repository, directory),
      ...(await json(join(repository, directory, "package.json"))),
    })),
  );
}
function ordered(packages) {
  const byName = new Map(
    packages.map((workspace) => [workspace.name, workspace]),
  );
  const result = [];
  const visiting = new Set();
  const seen = new Set();
  const add = (workspace) => {
    if (seen.has(workspace.name)) return;
    if (visiting.has(workspace.name))
      throw new Error(`workspace dependency cycle: ${workspace.name}`);
    visiting.add(workspace.name);
    for (const name of new Set([
      ...Object.keys(workspace.dependencies ?? {}),
      ...Object.keys(workspace.peerDependencies ?? {}),
      ...(workspace.flame?.buildDependencies ?? []),
    ])) {
      if (byName.has(name)) add(byName.get(name));
    }
    visiting.delete(workspace.name);
    seen.add(workspace.name);
    result.push(workspace);
  };
  packages.forEach(add);
  return result;
}
// A library whose exports resolve into its own build output must be built
// before any consumer type-checks or bundles against it.
const exportsBuildOutput = (workspace) =>
  workspace.scripts?.build !== undefined &&
  JSON.stringify(workspace.exports ?? {}).includes('"./dist/');
export async function buildShared(repository = root) {
  for (const workspace of ordered(await workspaces(repository)))
    if (exportsBuildOutput(workspace))
      run("npm", ["run", "build"], workspace.directory);
}
async function declarationFiles(directory) {
  const found = [];
  for (const entry of await readdir(directory, { withFileTypes: true })) {
    if (entry.name === "node_modules") continue;
    const path = join(directory, entry.name);
    if (entry.isDirectory()) found.push(...(await declarationFiles(path)));
    else if (entry.name === "declaration.json") found.push(path);
  }
  return found;
}

// The plugin protocol identity has one owner, plugincontract.Protocol. Stamp it
// into every first-party package declaration so a bump needs no hand-edited
// manifest; checkGenerated then enforces the projection stays current.
async function stampDeclarations(repository) {
  const method = await readFile(
    join(repository, "packages/go-sdk/plugin/contract/capability.go"),
    "utf8",
  );
  const owner = method.match(/\bconst Protocol = "([^"]+)"/);
  if (!owner)
    throw new Error("plugincontract.Protocol not found in capability.go");
  const protocol = JSON.stringify(owner[1]);
  for (const base of ["plugins", "examples/plugins"])
    for (const file of await declarationFiles(join(repository, base))) {
      const text = await readFile(file, "utf8");
      const stamped = text.replace(/("protocol":\s*)"[^"]*"/, `$1${protocol}`);
      if (stamped !== text) await writeFile(file, stamped);
    }
}

async function generateRuntimeContract(repository, env) {
  const temporary = await mkdtemp(join(tmpdir(), "flame-contract-source-"));
  try {
    const sourceRoot = await realpath(repository);
    const validator = join(sourceRoot, wireValidator);
    const enumVocabulary = join(sourceRoot, wireEnumVocabulary);
    const overlay = join(temporary, "sources.json");
    // A deleted wire type can leave an invalid receiver in the previous output.
    await writeFile(
      overlay,
      JSON.stringify({ Replace: { [validator]: "", [enumVocabulary]: "" } }),
    );
    const flags = run("go", ["env", "GOFLAGS"], repository, env, true)
      .toString()
      .trim();
    const sourceEnvironment = {
      ...env,
      GOFLAGS: [flags, `"-overlay=${overlay}"`].filter(Boolean).join(" "),
    };
    const go = (args, member, capture = false) =>
      run("go", args, join(repository, member), sourceEnvironment, capture);
    go(
      [
        "run",
        "./wireenum",
        "--source",
        dirname(enumVocabulary),
        "--out",
        enumVocabulary,
      ],
      "tooling",
    );
    await writeFile(overlay, JSON.stringify({ Replace: { [validator]: "" } }));
    go(["generate", "./plugin/mcp"], "packages/go-sdk");
    go(
      [
        "run",
        "./cmd/flame-sdk",
        "backend-protocol",
        "--node-release",
        "../local-runtime/node-release.json",
        "--out",
        "../backend-sdk/src/protocol.generated.json",
      ],
      "packages/go-sdk",
    );
    const memory = join(temporary, "memory.json");
    await writeFile(
      memory,
      go(["run", "./memory/contractgen"], "plugins", true),
    );
    go(
      [
        "run",
        "github.com/Tangerg/flame/packages/go-sdk/cmd/flame-sdk",
        "feature",
        "--feature",
        memory,
        "--out",
        "",
        "--go-out",
        "plugin/memory/contract.generated.go",
        "--go-package",
        "memory",
      ],
      "packages/go-sdk",
    );
    go(
      [
        "run",
        "./memory/backend/cmd/contracts",
        "--caller-go",
        "../packages/go-sdk/plugin/memory/caller_policy.generated.go",
      ],
      "plugins",
      true,
    );
    const plugins = join(repository, "plugins");
    const publishers = (await readdir(plugins, { withFileTypes: true }))
      .filter((entry) => entry.isDirectory())
      .sort((left, right) => left.name.localeCompare(right.name));
    for (const publisher of publishers) {
      if (
        publisher.name === "memory" ||
        !existsSync(join(plugins, publisher.name, "contractgen", "main.go"))
      )
        continue;
      const descriptor = join(temporary, `${publisher.name}.json`);
      await writeFile(
        descriptor,
        go(["run", `./${publisher.name}/contractgen`], "plugins", true),
      );
      go(
        [
          "run",
          "github.com/Tangerg/flame/packages/go-sdk/cmd/flame-sdk",
          "feature",
          "--feature",
          descriptor,
          "--out",
          "",
          "--go-out",
          `${publisher.name}/contracts/contract.generated.go`,
          "--go-package",
          "contracts",
        ],
        "plugins",
      );
    }
    go(
      [
        "run",
        "./cmd/pluginbrowsergen",
        "--out",
        "../packages/go-sdk/protocol/plugin_browser.generated.go",
      ],
      "runtime",
    );
    const contractgen = join(temporary, "contractgen");
    go(["build", "-o", contractgen, "./cmd/contractgen"], "runtime");
    run(
      contractgen,
      [
        "--out",
        join(sourceRoot, "runtime/contract"),
        "--validator",
        validator,
        "--ts",
        join(sourceRoot, "packages/runtime-client"),
        "--client-values",
        join(sourceRoot, "apps/web/src/foundation/protocolValues.generated.ts"),
        "--tool-category-fixture",
        join(sourceRoot, "apps/web/src/test/toolCategory.generated.ts"),
        "--samples",
        join(sourceRoot, "runtime/contract/samples"),
        "--go-local",
        join(sourceRoot, "runtime"),
        "--go-client",
        join(sourceRoot, "packages/go-sdk/client"),
      ],
      temporary,
      { ...env, GOWORK: "off", GOPROXY: "off" },
    );
  } finally {
    await rm(temporary, { recursive: true, force: true });
  }
}

export async function generate(repository = root) {
  run("node", ["plugins/scripts/generate-runtime-profile.mjs"], repository);
  await buildShared(repository);
  const { generatePresentation } = await import("./presentation.mjs");
  await generatePresentation(repository);
  const env = {
    ...proxyEnvironment(join(root, "out/module-proxy")),
    GOWORK: join(repository, "go.work"),
  };
  await generateRuntimeContract(repository, env);
  const go = (args, member = "") =>
    run("go", args, join(repository, member), env);
  run(
    "npm",
    [
      "exec",
      "--",
      "prettier",
      "--write",
      "src/foundation/protocolValues.generated.ts",
    ],
    join(repository, "apps/web"),
    env,
  );
  go(["generate", "./..."], "plugins");
  go(
    [
      "run",
      "github.com/Tangerg/flame/packages/go-sdk/cmd/flame-sdk",
      "feature",
      "--feature",
      "usagereports/contracts/capability.json",
      "--out",
      "usagereports/package/io.github.tangerg.flame/contracts",
      "--ts",
      "usagereports/component",
    ],
    "plugins",
  );
  go(["generate", "./internal/testsupport"], "runtime");
  go(["generate", "./nodequalification", "./integration"], "tooling");
  go(["generate", "./..."], "apps/cli");
  go(["generate", "./..."], "examples/plugins/reviews/backend");
  go(
    [
      "run",
      "./cmd/bridgegen",
      "--source",
      ".",
      "--receiver",
      "DesktopHost",
      "--out",
      "../web/src/platform/desktop.generated.ts",
      "--foundation",
      "../../packages/component-sdk/src/notificationAuthorization.generated.ts",
    ],
    "apps/desktop",
  );
  go(
    [
      "run",
      "./goapi",
      "catalog",
      "--repository",
      repository,
      "--out",
      join(repository, "runtime/contract/go-api.json"),
    ],
    "tooling",
  );
  for (const p of ordered(await workspaces(repository)))
    if (p.scripts?.generate) run("npm", ["run", "generate"], p.directory, env);
  await stampDeclarations(repository);
}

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
async function prepareGoDependencies(repository, env) {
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
  output = join(repository, "out/module-proxy"),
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

export function proxyEnvironment(proxy, { offline = false } = {}) {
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
    ...proxyEnvironment(join(root, "out/module-proxy")),
    GOWORK: join(root, "go.work"),
  };
}

export async function linkDependencies(repository, packages) {
  packages ??= await workspaces(repository);
  const workspaceNames = new Set(packages.map((pkg) => pkg.name.split("/")[0]));
  const members = [
    "",
    ...packages.map((p) => relative(repository, p.directory)),
  ];
  for (const member of members) {
    const installed = join(root, member, "node_modules");
    if (!existsSync(installed)) continue;
    const destination = join(repository, member, "node_modules");
    await mkdir(destination, { recursive: true });
    for (const entry of await readdir(installed, { withFileTypes: true })) {
      if (workspaceNames.has(entry.name)) continue;
      await symlink(join(installed, entry.name), join(destination, entry.name));
    }
  }
  for (const p of packages) {
    const destination = join(repository, "node_modules", p.name);
    await mkdir(dirname(destination), { recursive: true });
    await symlink(p.directory, destination);
  }
}
async function trackedSources(repository) {
  return run(
    "git",
    ["ls-files", "--cached", "--others", "--exclude-standard", "-z"],
    repository,
    process.env,
    true,
  )
    .toString()
    .split("\0")
    .filter((p) => p && existsSync(join(repository, p)));
}
export async function checkGenerated() {
  const scratch = await realpath(
    await mkdtemp(join(tmpdir(), "flame-generated-")),
  );
  try {
    for (const file of await trackedSources(root)) {
      const target = join(scratch, file);
      await mkdir(dirname(target), { recursive: true });
      await cp(join(root, file), target);
    }
    await linkDependencies(scratch);
    run("git", ["init", "-q"], scratch);
    run("git", ["add", "--all"], scratch);
    await writeFile(
      join(scratch, wireValidator),
      "package protocol\n\nfunc (RemovedWireType) validateWire() error { return nil }\n",
    );
    await writeFile(
      join(scratch, wireEnumVocabulary),
      "package protocol\n\nfunc (RemovedWireEnum) wireEnumValues() []string { return nil }\n",
    );
    const discoverySample = join(
      scratch,
      "runtime/contract/samples/method.discover.resp.json",
    );
    const discovery = await readFile(discoverySample, "utf8");
    await writeFile(
      discoverySample,
      discovery.replace(
        /("protocolVersion"\s*:\s*)"[^"]*"/,
        '$1"stale-sample-version"',
      ),
    );
    await generate(scratch);
    const changed = [
      run("git", ["diff", "--name-status"], scratch, process.env, true)
        .toString()
        .trim(),
      run(
        "git",
        ["ls-files", "--others", "--exclude-standard"],
        scratch,
        process.env,
        true,
      )
        .toString()
        .trim(),
    ]
      .filter(Boolean)
      .join("\n");
    if (changed)
      throw new Error(`generated files differ; run make generate:\n${changed}`);
  } finally {
    await rm(scratch, { recursive: true, force: true });
  }
}
async function stageWeb() {
  await buildShared();
  const packages = await workspaces();
  for (const name of ["@flame/plugins", "@flame/web"]) {
    const p = packages.find((p) => p.name === name);
    run("npm", ["run", "build"], p.directory);
  }
  const destination = join(root, "apps/desktop/assets/web");
  await rm(destination, { recursive: true, force: true });
  await cp(join(root, "apps/web/dist"), destination, { recursive: true });
}
async function goMembers(native) {
  const macOS = native
    ? (await import("../apps/desktop/build/product.mjs")).desktopProduct.macOS
    : undefined;
  const env = {
    ...proxyEnvironment(join(root, "out/module-proxy")),
    GOWORK: "off",
  };
  for (const { directory, manifest } of goWorkspaceMembers()) {
    const requiresNative =
      manifest.Require?.some(
        (p) => p.Path === "github.com/wailsapp/wails/v3",
      ) ?? false;
    if (native && !requiresNative) continue;
    const packages =
      requiresNative && !native
        ? ["./cmd/bridgegen", "./internal/bridge"]
        : ["./..."];
    const memberEnv = macOS
      ? {
          ...env,
          CGO_ENABLED: "1",
          CGO_CFLAGS: macOS.compilerFlags,
          CGO_LDFLAGS: macOS.compilerFlags,
          MACOSX_DEPLOYMENT_TARGET: macOS.minimumVersion,
        }
      : env;
    const linkerArgs = macOS ? ["-ldflags", macOS.linkerFlags] : [];
    for (const operation of ["test", "build"]) {
      const args = [operation, "-mod=readonly", ...linkerArgs];
      if (operation === "test") {
        args.push("-p=1");
        if (directory === join(root, "runtime")) {
          const bootstrap =
            "github.com/Tangerg/flame/runtime/internal/bootstrap";
          const otherPackages = run(
            "go",
            ["list", "-mod=readonly", "./..."],
            directory,
            memberEnv,
            true,
          )
            .toString()
            .trim()
            .split("\n")
            .filter((name) => name !== bootstrap);
          run("go", [...args, ...otherPackages], directory, memberEnv);
          // Bound the lifetime of a growing integration suite while each test
          // retains its original process deadlines and isolated Runtime fixture.
          const installedWorkflows =
            "^Test(Plugin|ACPRegistry|Filewatch|GitHub|KnowledgeBase|Methods|OpenCode|Projects|Research|Schedule|TaskWorktree|UsageReports|WebInstalled)";
          run(
            "go",
            [...args, "-run", installedWorkflows, bootstrap],
            directory,
            memberEnv,
          );
          run(
            "go",
            [...args, "-skip", installedWorkflows, bootstrap],
            directory,
            memberEnv,
          );
          continue;
        }
      }
      run("go", [...args, ...packages], directory, memberEnv);
    }
    if (native) {
      const output = join(root, "out/native-check");
      await mkdir(output, { recursive: true });
      run(
        "go",
        [
          "build",
          "-mod=readonly",
          ...linkerArgs,
          "-o",
          join(output, "flame"),
          ".",
        ],
        directory,
        memberEnv,
      );
      const metadata = run(
        "xcrun",
        ["vtool", "-show-build", join(output, "flame")],
        directory,
        memberEnv,
        true,
      ).toString();
      const minimum = /^\s*minos\s+(\S+)\s*$/m.exec(metadata)?.[1];
      if (minimum !== macOS.minimumVersion)
        throw new Error(
          `native verification: expected macOS ${macOS.minimumVersion}, found ${minimum ?? "no deployment target"}`,
        );
    }
  }
}
async function setup() {
  const expected = JSON.parse(
    run("go", ["work", "edit", "-json"], root, process.env, true),
  ).Go;
  const actual = run("go", ["env", "GOVERSION"], root, process.env, true)
    .toString()
    .trim();
  if (actual !== `go${expected}`)
    throw new Error(`Go ${expected} is required; found ${actual}`);
  const artifacts = await moduleArtifacts();
  const env = proxyEnvironment(artifacts.proxy);
  run("npm", ["ci"], root);
  await prepareGoDependencies(root, env);
  await buildShared();
  const target = hostTarget();
  await stageNode({
    os: target.GOOS,
    arch: target.GOARCH,
    output: join(root, "out/toolchains"),
  });
}

async function check() {
  await buildShared();
  run("npm", ["run", "test:tooling"]);
  run("node", ["tooling/check-boundaries.mjs"]);
  await checkGenerated();
  await goMembers(false);
  for (const p of ordered(await workspaces())) {
    const script = p.scripts?.check
      ? "check"
      : p.scripts?.typecheck
        ? "typecheck"
        : null;
    if (script) run("npm", ["run", script], p.directory);
  }
  run("node", ["tooling/qualify-node.mjs"]);
}

async function checkNative() {
  if (process.platform !== "darwin")
    throw new Error("native verification requires the supported macOS host");
  run("wails3", ["task", "build"], join(root, "apps/desktop"));
  await goMembers(true);
}

function hostTarget() {
  return JSON.parse(
    run("go", ["env", "-json", "GOOS", "GOARCH"], root, process.env, true),
  );
}

const PRODUCTS = {
  runtime: {
    binary: "flame-runtime",
    module: "runtime",
    main: "./cmd/flame-runtime",
  },
  cli: { binary: "flame", module: "apps/cli", main: "." },
};

async function buildProduct(kind) {
  const product = PRODUCTS[kind];
  const target = hostTarget();
  const env = productBuildEnvironment();
  const directory = join(root, "out", kind, `${target.GOOS}-${target.GOARCH}`);
  await mkdir(directory, { recursive: true });
  await stageNode({
    os: target.GOOS,
    arch: target.GOARCH,
    output: directory,
    offline: true,
  });
  run(
    "node",
    [
      "plugins/scripts/build-packages.mjs",
      "--os",
      target.GOOS,
      "--arch",
      target.GOARCH,
      "--output",
      join(directory, "plugins"),
      "--replace",
    ],
    root,
    env,
  );
  run(
    "go",
    [
      "build",
      "-trimpath",
      "-o",
      directory,
      "github.com/Tangerg/frame/cmd/frame-runner",
      "./cmd/flame-worktree-writer",
    ],
    join(root, "runtime"),
    env,
  );
  run(
    "go",
    ["build", "-trimpath", "-o", join(directory, product.binary), product.main],
    join(root, product.module),
    env,
  );
}

async function develop(command, args, directory) {
  await buildShared();
  run(command, args, join(root, directory));
}

const COMMANDS = {
  setup,
  generate,
  "check-generated": checkGenerated,
  check,
  "check-native": checkNative,
  "check-author": () => run("node", ["tooling/check-author.mjs"]),
  "stage-web": stageWeb,
  "dev-web": () => develop("npm", ["run", "dev"], "apps/web"),
  "dev-desktop": () => develop("wails3", ["task", "dev"], "apps/desktop"),
  "package-desktop": () =>
    run("wails3", ["task", "package"], join(root, "apps/desktop")),
  "build-runtime": () => buildProduct("runtime"),
  "build-cli": () => buildProduct("cli"),
};

async function main(name) {
  const command = Object.hasOwn(COMMANDS, name) ? COMMANDS[name] : undefined;
  if (!command) throw new Error(`unknown workspace command: ${name}`);
  await command();
}
if (import.meta.main) await main(process.argv[2]);
