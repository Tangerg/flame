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
import { basename, dirname, join, relative } from "node:path";
import { stageDevelopmentNode } from "./node-companion.mjs";
import { checkAll, root, run } from "./repository.mjs";
import {
  goWorkspaceMembers,
  prepareGoDependencies,
  productBuildEnvironment,
  workspaceGoEnvironment,
} from "./go-modules.mjs";
import {
  buildShared,
  dependencyOrder,
  linkDependencies,
  workspaces,
} from "./npm-workspaces.mjs";

const runtimeBindings = "sdk/go/protocol/runtime_capability.generated.go";
const wireRevision = "sdk/go/protocol/version.generated.go";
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
    // The previous bindings may reference request and reply types that no
    // longer exist. Only downstream generators consume the method catalog.
    const methods = join(temporary, "methods.go");
    const revision = join(temporary, "revision.go");
    await writeFile(revision, 'package protocol\nconst Version = ""\n');
    await writeFile(
      methods,
      'package protocol\nimport frame "github.com/Tangerg/frame/sdk/go"\nvar runtimeMethods []func() (frame.Method, error)\n',
    );
    const inputs = {
      [join(sourceRoot, wireRevision)]: revision,
      [validator]: "",
      [join(sourceRoot, runtimeBindings)]: methods,
      [join(sourceRoot, "sdk/go/plugin/backend/unit.go")]: "",
    };
    await writeFile(
      overlay,
      JSON.stringify({
        Replace: {
          [join(sourceRoot, wireRevision)]: revision,
          [validator]: "",
          [enumVocabulary]: "",
          [join(sourceRoot, runtimeBindings)]: "",
          [join(sourceRoot, "sdk/go/protocol/runtime_capability.go")]: "",
        },
      }),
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
    await writeFile(overlay, JSON.stringify({ Replace: inputs }));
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
        "--samples",
        join(sourceRoot, "runtime/contract/samples"),
        "--go-local",
        join(sourceRoot, "runtime"),
        "--go-client",
        join(sourceRoot, "sdk/go/client"),
        "--go-protocol",
        join(sourceRoot, "sdk/go/protocol"),
      ],
      temporary,
      { ...env, GOWORK: "off", GOPROXY: "off" },
    );
    // The backend descriptors consume the Runtime methods just generated above.
    await writeFile(overlay, JSON.stringify({ Replace: {} }));
    go(
      [
        "run",
        "./cmd/flame-sdk",
        "backend-protocol",
        "--node-release",
        join(sourceRoot, "packages/local-runtime/node-release.json"),
        "--directory",
        join(typescriptSDK, "backend/src"),
      ],
      "sdk/go",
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
  const env = { ...workspaceGoEnvironment(workspace), GOWORK: workspace };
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
  const { publish } =
    await import("../plugins/usagereports/contracts/publish.mjs");
  go(
    [
      "run",
      "github.com/Tangerg/flame/sdk/go/cmd/flame-sdk",
      "feature",
      "--feature",
      await publish(repository),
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
      join(scratch, wireRevision),
      'package protocol\nconst Version = "stale-wire-revision"\n',
    );
    await writeFile(
      join(scratch, wireValidator),
      "package protocol\n\nfunc (RemovedWireType) validateWire() error { return nil }\n",
    );
    await writeFile(
      join(scratch, wireEnumVocabulary),
      "package protocol\n\nfunc (RemovedWireEnum) wireEnumValues() []string { return nil }\n",
    );
    // One generation must also repair the downstream Node descriptors.
    await writeFile(
      join(scratch, runtimeBindings),
      "package protocol\n\nvar runtimeMethods []RemovedWireMethod\n",
    );
    const discoverySample = join(
      scratch,
      "runtime/contract/samples/method.runtime.describe.resp.json",
    );
    const discovery = await readFile(discoverySample, "utf8");
    await writeFile(
      discoverySample,
      discovery.replace(
        /("revision"\s*:\s*)"[^"]*"/,
        '$1"stale-sample-version"',
      ),
    );
    const archiveSample = join(
      dirname(discoverySample),
      "session.archive.json",
    );
    await writeFile(
      archiveSample,
      (await readFile(archiveSample, "utf8")).replace(
        /("revision"\s*:\s*)"[^"]*"/,
        '$1"stale-archive-revision"',
      ),
    );
    await rm(
      join(
        scratch,
        "sdk/typescript/client/testing/generated/samples/method.history.export.resp.json",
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
async function buildWeb() {
  await buildShared();
  const web = join(root, "apps/web");
  run("npm", ["run", "build"], web);
  return join(web, "dist");
}

async function stageWeb() {
  const { publishDirectory } = await import("./publish-directory.mjs");
  const bundle = await buildWeb();
  const destination = join(root, "apps/desktop/assets/web");
  await publishDirectory(destination, {
    prepare: (candidate) => cp(bundle, candidate, { recursive: true }),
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
  const distribution = await mkdtemp(join(tmpdir(), "flame-distribution-"));
  try {
    const prepared = { ...env, FLAME_TEST_DISTRIBUTION: distribution };
    const compile = (suite) => {
      const pkg = join(directory, suite);
      const binary = join(
        distribution,
        basename(pkg) + ".test" + (process.platform === "win32" ? ".exe" : ""),
      );
      run("go", [...args, "-c", "-o", binary, "."], pkg, env);
      return (flags, capture = false) =>
        run(binary, flags, pkg, prepared, capture);
    };
    const testEachCase = async (test) => {
      const names = test(["-test.list=^(Test|Fuzz|Example)"], true)
        .toString()
        .trim();
      if (!names) throw new Error("no tests found");
      // Each case gets Go's usual timeout and early-exit check.
      await checkAll(
        names.split(/\r?\n/).map((name) => [
          name,
          () => {
            console.log(name);
            test([
              `-test.run=^${name}$`,
              "-test.timeout=10m",
              "-test.paniconexit0",
            ]);
          },
        ]),
      );
    };
    const [preparing, ...others] = suites;
    const test = compile(preparing);
    test(["-flame.prepare"]);
    await checkAll([
      [preparing, () => testEachCase(test)],
      ...others.map((suite) => [suite, () => testEachCase(compile(suite))]),
    ]);
  } finally {
    await rm(distribution, { recursive: true, force: true });
  }
}

async function goMemberChecks(native) {
  const macOS = native
    ? (await import("../apps/desktop/build/product.mjs")).desktopProduct.macOS
    : undefined;
  const base = { ...workspaceGoEnvironment(), GOWORK: "off" };
  const env = macOS
    ? {
        ...base,
        CGO_ENABLED: "1",
        CGO_CFLAGS: macOS.compilerFlags,
        CGO_LDFLAGS: macOS.compilerFlags,
        MACOSX_DEPLOYMENT_TARGET: macOS.minimumVersion,
      }
    : base;
  const build = ["build", "-mod=readonly"];
  const test = ["test", "-mod=readonly", "-p=1"];
  if (macOS) {
    build.push("-ldflags", macOS.linkerFlags);
    test.push("-ldflags", macOS.linkerFlags);
  }
  return goWorkspaceMembers().flatMap(({ directory, manifest }) => {
    const member = relative(root, directory);
    const requiresNative =
      manifest.Require?.some(
        (p) => p.Path === "github.com/wailsapp/wails/v3",
      ) ?? false;
    if (native && !requiresNative) return [];
    const patterns =
      requiresNative && !native
        ? ["./cmd/bridgegen", "./internal/bridge"]
        : ["./..."];
    const suites = preparedTestPackages.get(directory);
    const checks = [
      [
        `${member} build`,
        () => run("go", [...build, ...patterns], directory, env),
      ],
      [
        `${member} tests`,
        () => {
          const packages = suites
            ? packagesExcept(suites, directory, env)
            : patterns;
          run("go", [...test, ...packages], directory, env);
        },
      ],
    ];
    if (suites)
      checks.push([
        `${member} suites`,
        () => testWithDistribution(directory, suites, test, env),
      ]);
    if (macOS)
      checks.push([
        `${member} deployment target`,
        () => checkDeploymentTarget(directory, build, env, macOS),
      ]);
    return checks;
  });
}

function packagesExcept(suites, directory, env) {
  const excluded = suites.map((suite) => join(directory, suite));
  return run(
    "go",
    ["list", "-mod=readonly", "-f", "{{.Dir}}", "./..."],
    directory,
    env,
    true,
  )
    .toString()
    .trim()
    .split(/\r?\n/)
    .filter((path) => !excluded.includes(path));
}

async function checkDeploymentTarget(directory, build, env, macOS) {
  const output = join(root, "out/native-check");
  await mkdir(output, { recursive: true });
  const executable = join(output, "flame");
  run("go", [...build, "-o", executable, "."], directory, env);
  const metadata = run(
    "xcrun",
    ["vtool", "-show-build", executable],
    directory,
    env,
    true,
  ).toString();
  const minimum = /^\s*minos\s+(\S+)\s*$/m.exec(metadata)?.[1];
  if (minimum !== macOS.minimumVersion)
    throw new Error(
      `expected macOS ${macOS.minimumVersion}, found ${minimum ?? "no deployment target"}`,
    );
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
  run("npm", ["ci"], root);
  await prepareGoDependencies(root, workspaceGoEnvironment());
  await buildShared();
  const target = hostTarget();
  await stageDevelopmentNode({
    os: target.GOOS,
    arch: target.GOARCH,
  });
}

async function check() {
  await buildShared();
  const packages = dependencyOrder(await workspaces()).flatMap((p) => {
    const script = ["check", "typecheck"].find((name) => p.scripts?.[name]);
    return script
      ? [[p.name, () => run("npm", ["run", script], p.directory)]]
      : [];
  });
  await checkAll([
    ["tooling", () => run("npm", ["run", "test:tooling"])],
    ["boundaries", () => run("node", ["tooling/check-boundaries.mjs"])],
    ["source imports", () => run("node", ["tooling/check-source-imports.mjs"])],
    ["generated files", checkGenerated],
    ...(await goMemberChecks(false)),
    ...packages,
    ["Node companion", () => run("node", ["tooling/qualify-node.mjs"])],
  ]);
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
  await checkAll(await goMemberChecks(true));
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
  const bundle = kind === "runtime" ? await buildWeb() : undefined;
  await publishDirectory(directory, {
    prepare: async (candidate) => {
      await stageProductDistribution(candidate, {
        target,
        products: [kind],
        env: productBuildEnvironment(),
      });
      if (bundle) {
        await cp(bundle, join(candidate, "web"), { recursive: true });
        if (target.GOOS === "darwin")
          await cp(
            join(root, "tooling/install-user-runtime.sh"),
            join(candidate, "install-user-runtime"),
          );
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
