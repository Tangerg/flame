import {
  cp,
  mkdir,
  mkdtemp,
  readFile,
  readdir,
  realpath,
  rm,
  writeFile,
} from "node:fs/promises";
import { existsSync } from "node:fs";
import { tmpdir } from "node:os";
import { basename, dirname, join } from "node:path";
import { stageDevelopmentNode } from "./node-companion.mjs";
import { root, run } from "./repository.mjs";
import {
  goWorkspaceMembers,
  localGoEnvironment,
  moduleArtifacts,
  prepareGoDependencies,
  productBuildEnvironment,
  proxyEnvironment,
  workspaceGoEnvironment,
} from "./go-modules.mjs";
import {
  buildShared,
  dependencyOrder,
  linkDependencies,
  workspaces,
} from "./npm-workspaces.mjs";

const wireValidator = "sdk/go/protocol/wire_constraints.generated.go";
const wireEnumVocabulary = "sdk/go/protocol/wire_enums.generated.go";

async function generateRuntimeContract(repository, env) {
  const temporary = await mkdtemp(join(tmpdir(), "flame-contract-source-"));
  try {
    const sourceRoot = await realpath(repository);
    const typescriptSDK = join(sourceRoot, "sdk/typescript");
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
        "./protocol/internal/enumgen",
        "--source",
        dirname(enumVocabulary),
        "--out",
        enumVocabulary,
      ],
      "sdk/go",
    );
    await writeFile(overlay, JSON.stringify({ Replace: { [validator]: "" } }));
    go(["generate", "./scopewire"], "sdk/go");
    go(
      [
        "run",
        "./cmd/flame-sdk",
        "backend-protocol",
        "--node-release",
        join(sourceRoot, "packages/local-runtime/node-release.json"),
        "--out",
        join(typescriptSDK, "backend/src/protocol.generated.json"),
        "--mcp-out",
        join(typescriptSDK, "backend/src/mcp/protocol.generated.json"),
      ],
      "sdk/go",
    );
    const memory = join(temporary, "memory.json");
    await writeFile(
      memory,
      go(["run", "./memory/contractgen"], "plugins", true),
    );
    go(
      [
        "run",
        "github.com/Tangerg/flame/sdk/go/cmd/flame-sdk",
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
      "sdk/go",
    );
    go(
      [
        "run",
        "./memory/backend/cmd/contracts",
        "--caller-go",
        "../sdk/go/plugin/memory/caller_policy.generated.go",
      ],
      "plugins",
      true,
    );
    const plugins = join(repository, "plugins");
    go(
      [
        "generate",
        "./analysis/contractgen/quotes",
        "./deliverables/contractgen/researchartifact/cmd/descriptor",
        "./knowledgebase/contractgen",
      ],
      "plugins",
    );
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
          "github.com/Tangerg/flame/sdk/go/cmd/flame-sdk",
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
    go(["generate", "./protocol"], "sdk/go");
    const contractgen = join(temporary, "contractgen");
    const manifest = join(sourceRoot, "out/runtime/contract/manifest.json");
    await mkdir(dirname(manifest), { recursive: true });
    go(["build", "-o", contractgen, "./cmd/contractgen"], "runtime");
    run(
      contractgen,
      [
        "--out",
        join(sourceRoot, "runtime/contract"),
        "--manifest",
        manifest,
        "--validator",
        validator,
        "--ts",
        join(typescriptSDK, "client"),
        "--client-values",
        join(sourceRoot, "apps/web/src/foundation/protocolValues.generated.ts"),
        "--tool-category-fixture",
        join(sourceRoot, "apps/web/src/test/toolCategory.generated.ts"),
        "--samples",
        join(sourceRoot, "runtime/contract/samples"),
        "--go-local",
        join(sourceRoot, "runtime"),
        "--go-client",
        join(sourceRoot, "sdk/go/client"),
      ],
      temporary,
      { ...env, GOWORK: "off", GOPROXY: "off" },
    );
  } finally {
    await rm(temporary, { recursive: true, force: true });
  }
}

export async function generate(repository = root) {
  run("node", ["tooling/plugins/generate-runtime-profile.mjs"], repository);
  await buildShared(repository);
  const { generatePresentation } = await import("./presentation.mjs");
  await generatePresentation(repository);
  const workspace = join(repository, "go.work");
  const env = {
    ...proxyEnvironment(undefined, {
      goEnvironment: workspaceGoEnvironment(workspace),
    }),
    GOWORK: workspace,
  };
  await generateRuntimeContract(repository, env);
  const { projectDeclarationProtocols } =
    await import("./plugin-declarations.mjs");
  await projectDeclarationProtocols(repository);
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
      "github.com/Tangerg/flame/sdk/go/cmd/flame-sdk",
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
  go(["generate", "./internal/firstparty"], "tooling");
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
    ],
    "apps/desktop",
  );
  const goAPI = join(repository, "out", "sdk", "go-api.json");
  await mkdir(dirname(goAPI), { recursive: true });
  go(["run", "./tooling/goapi", goAPI]);
  for (const p of dependencyOrder(await workspaces(repository)))
    if (p.scripts?.generate) run("npm", ["run", "generate"], p.directory, env);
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
    await rm(join(dirname(discoverySample), "method.sessions.export.resp.json"));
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
async function buildWeb() {
  await buildShared();
  const packages = await workspaces();
  for (const name of ["@flame/plugins", "@flame/web"]) {
    const p = packages.find((p) => p.name === name);
    run("npm", ["run", "build"], p.directory);
  }
}

async function stageWeb() {
  const { publishDirectory } = await import("./publish-directory.mjs");
  await buildWeb();
  const destination = join(root, "apps/desktop/assets/web");
  await publishDirectory(destination, {
    prepare: (candidate) =>
      cp(join(root, "apps/web/dist"), candidate, { recursive: true }),
  });
}

// The first package prepares every companion needed by the other suites in its module.
const preparedTestPackages = new Map([
  [join(root, "runtime"), ["internal/bootstrap", ".", "cmd/flame-runtime"]],
  [
    join(root, "apps/cli"),
    [".", "internal/adapter/runtimebinding", "internal/delivery/terminal"],
  ],
]);

async function testWithDistribution(directory, suites, args, env) {
  const selected = suites.map((path) => join(directory, path));
  const packages = run(
    "go",
    ["list", "-mod=readonly", "-f", "{{.Dir}}", "./..."],
    directory,
    env,
    true,
  )
    .toString()
    .trim()
    .split(/\r?\n/)
    .filter((path) => !selected.includes(path));
  if (packages.length) run("go", [...args, ...packages], directory, env);

  const distribution = await mkdtemp(join(tmpdir(), "flame-distribution-"));
  try {
    const prepared = { ...env, FLAME_TEST_DISTRIBUTION: distribution };
    for (const pkg of selected) {
      const binary = join(
        distribution,
        basename(pkg) + ".test" + (process.platform === "win32" ? ".exe" : ""),
      );
      run("go", [...args, "-c", "-o", binary, "."], pkg, env);
      const test = (flags, capture = false) =>
        run(binary, flags, pkg, prepared, capture);
      if (pkg === selected[0]) test(["-flame.prepare"]);
      const names = test(["-test.list=^(Test|Fuzz|Example)"], true)
        .toString()
        .trim();
      if (!names) throw new Error(`no tests found in ${pkg}`);
      console.log(`Testing ${pkg}`);
      // Each case gets Go's usual timeout and early-exit check.
      for (const name of names.split(/\r?\n/)) {
        console.log(name);
        test([
          `-test.run=^${name}$`,
          "-test.timeout=10m",
          "-test.paniconexit0",
        ]);
      }
    }
  } finally {
    await rm(distribution, { recursive: true, force: true });
  }
}

async function goMembers(native) {
  const macOS = native
    ? (await import("../apps/desktop/build/product.mjs")).desktopProduct.macOS
    : undefined;
  const env = {
    ...proxyEnvironment(),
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
        const suites = preparedTestPackages.get(directory);
        if (suites) {
          await testWithDistribution(directory, suites, args, memberEnv);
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
  const env = proxyEnvironment(artifacts.proxy, {
    goEnvironment: localGoEnvironment(artifacts.toolchainRoot),
  });
  run("npm", ["ci"], root);
  await prepareGoDependencies(root, env);
  await buildShared();
  const target = hostTarget();
  await stageDevelopmentNode({
    os: target.GOOS,
    arch: target.GOARCH,
  });
}

async function check() {
  await buildShared();
  run("npm", ["run", "test:tooling"]);
  run("node", ["tooling/check-boundaries.mjs"]);
  run("node", ["tooling/check-source-imports.mjs"]);
  await checkGenerated();
  await goMembers(false);
  for (const p of dependencyOrder(await workspaces())) {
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
  const output = await mkdtemp(join(tmpdir(), "flame-native-check-"));
  try {
    run(
      "wails3",
      ["task", "package", `BIN_DIR=${output}`],
      join(root, "apps/desktop"),
    );
  } finally {
    await rm(output, { recursive: true, force: true });
  }
  await goMembers(true);
}

function hostTarget() {
  return JSON.parse(
    run("go", ["env", "-json", "GOOS", "GOARCH"], root, process.env, true),
  );
}

async function buildProduct(kind) {
  const target = hostTarget();
  const directory = join(root, "out", kind, `${target.GOOS}-${target.GOARCH}`);
  const { publishDirectory } = await import("./publish-directory.mjs");
  const { stageProductDistribution } =
    await import("./product-distribution.mjs");
  if (kind === "runtime") await buildWeb();
  await publishDirectory(directory, {
    prepare: async (candidate) => {
      await stageProductDistribution(candidate, {
        target,
        products: [kind],
        env: productBuildEnvironment(),
      });
      if (kind === "runtime") {
        await cp(join(root, "apps/web/dist"), join(candidate, "web"), { recursive: true });
        if (target.GOOS === "darwin")
          await cp(join(root, "tooling/install-user-runtime.sh"), join(candidate, "install-user-runtime"));
      }
    },
  });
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
