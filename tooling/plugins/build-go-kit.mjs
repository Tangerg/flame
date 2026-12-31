import { execFileSync } from "node:child_process";
import { mkdir, mkdtemp, rm, writeFile } from "node:fs/promises";
import { devNull, tmpdir } from "node:os";
import { join, posix } from "node:path";
import { localGoEnvironment, proxyEnvironment } from "../go-modules.mjs";

const pluginsDirectory = "plugins";
const contractGenerator = "github.com/Tangerg/flame/sdk/go/cmd/flame-sdk";
// Each tool builds from its module directory at the exported revision, where
// checkout replacements resolve to the same source.
const developmentTools = [
  { module: "sdk/go", command: "./cmd/flame-sdk" },
  { module: "runtime", command: "./cmd/pluginpack" },
];
function readModuleFile(repository, revision, path) {
  return execFileSync("git", ["show", `${revision}:${path}`], {
    cwd: repository,
  });
}
function environment(artifacts, offline) {
  return proxyEnvironment(artifacts.proxy, {
    goEnvironment: {
      ...localGoEnvironment(artifacts.toolchainRoot),
      GOWORK: "off",
    },
    includeModuleCache: true,
    offline,
  });
}
export async function prepareDevelopmentTools({
  repository,
  output,
  artifacts,
  offline,
}) {
  const destination = join(output, "tools");
  await mkdir(destination);
  const env = {
    ...environment(artifacts, offline),
    GOBIN: destination,
    GOOS: "",
    GOARCH: "",
  };
  const source = await mkdtemp(join(tmpdir(), "flame-author-tools-"));
  try {
    const archive = join(source, "source.tar");
    execFileSync(
      "git",
      [
        "archive",
        "--format=tar",
        "-o",
        archive,
        artifacts.revision,
        "runtime",
        "sdk/go",
        "packages/local-runtime",
      ],
      { cwd: repository },
    );
    execFileSync("tar", ["-xf", archive, "-C", source]);
    for (const { module, command } of developmentTools) {
      execFileSync("go", ["install", "-mod=readonly", "-trimpath", command], {
        cwd: join(source, module),
        env,
        stdio: "inherit",
      });
    }
  } finally {
    await rm(source, { recursive: true, force: true });
  }
}
export async function prepareGoKit({
  repository,
  output,
  artifacts,
  modulePath,
  offline,
  tools,
}) {
  const allowed = new Set([contractGenerator]);
  for (const tool of tools) {
    if (!allowed.has(tool)) {
      throw new Error(`author tool is not public: ${tool}`);
    }
  }
  for (const filename of ["go.mod", "go.sum"]) {
    await writeFile(
      join(output, filename),
      readModuleFile(
        repository,
        artifacts.revision,
        posix.join(pluginsDirectory, filename),
      ),
    );
  }
  const env = environment(artifacts, offline);
  const run = (args, selected = env) =>
    execFileSync("go", args, { cwd: output, env: selected, stdio: "inherit" });
  const { sdk } = artifacts;
  const replaced =
    JSON.parse(
      execFileSync("go", ["mod", "edit", "-json"], { cwd: output, env }),
    ).Replace ?? [];
  if (replaced.some(({ Old }) => Old.Path !== sdk.path)) {
    throw new Error(
      "Go author exports consume only the Go SDK from this checkout",
    );
  }
  run([
    "mod",
    "edit",
    `-module=${modulePath}`,
    `-dropreplace=${sdk.path}`,
    `-require=${sdk.path}@${sdk.version}`,
    ...tools.map((tool) => `-tool=${tool}`),
  ]);
  run(["mod", "tidy"]);
  run(["mod", "vendor"]);
  const vendorEnv = {
    ...env,
    GOPROXY: "off",
    GOSUMDB: "off",
    GOFLAGS: "-mod=vendor",
  };
  run(["generate", "./..."], vendorEnv);
  run(["test", "./..."], vendorEnv);
  run(["build", "-o", devNull, "./..."], vendorEnv);
}
