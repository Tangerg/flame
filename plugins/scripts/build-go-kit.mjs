import { execFileSync } from "node:child_process";
import { writeFile, mkdir } from "node:fs/promises";
import { join } from "node:path";
import { pathToFileURL } from "node:url";

const sdkPath = "github.com/Tangerg/flame/packages/go-sdk";
const runtimePath = "github.com/Tangerg/flame/runtime";
const pluginsPath = "github.com/Tangerg/flame/plugins";
const toolingPath = "github.com/Tangerg/flame/tooling";
const contractGenerator = `${sdkPath}/cmd/flame-sdk`;
export function authorSDK(artifacts) {
  const version = artifacts.members[pluginsPath]?.requires[sdkPath];
  const artifact = artifacts.modules[`${sdkPath}@${version}`];
  if (!artifact)
    throw new Error(
      "the frozen plugins module must select a prepared Go SDK artifact",
    );
  return artifact;
}
function environment(repository, artifacts, offline) {
  const cache = execFileSync("go", ["env", "GOMODCACHE"], {
    cwd: repository,
    encoding: "utf8",
  }).trim();
  return {
    ...process.env,
    GOWORK: "off",
    GOTOOLCHAIN: "local",
    GONOPROXY: "none",
    GONOSUMDB: "github.com/Tangerg/flame",
    GOPROXY: [
      pathToFileURL(artifacts.proxy).href,
      pathToFileURL(join(cache, "cache/download")).href,
      offline ? "off" : "https://proxy.golang.org",
    ].join(","),
  };
}
export async function prepareDevelopmentTools({
  repository,
  output,
  artifacts,
  offline,
}) {
  const sdk = authorSDK(artifacts);
  const runtimeVersion = artifacts.members[toolingPath]?.requires[runtimePath];
  const runtime = artifacts.modules[`${runtimePath}@${runtimeVersion}`];
  if (!runtime)
    throw new Error(
      "the frozen tooling module must select a prepared Runtime author tool artifact",
    );
  const destination = join(output, "tools");
  await mkdir(destination);
  const env = {
    ...environment(repository, artifacts, offline),
    GOBIN: destination,
    GOOS: "",
    GOARCH: "",
  };
  for (const tool of [
    `${contractGenerator}@${sdk.version}`,
    `${runtime.path}/cmd/pluginpack@${runtime.version}`,
  ])
    execFileSync("go", ["install", "-mod=readonly", "-trimpath", tool], {
      cwd: output,
      env,
      stdio: "inherit",
    });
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
  for (const tool of tools)
    if (!allowed.has(tool))
      throw new Error(`author tool is not public: ${tool}`);
  const member = artifacts.members[pluginsPath];
  if (!member) throw new Error("the frozen plugins module is required");
  for (const filename of ["go.mod", "go.sum"])
    await writeFile(
      join(output, filename),
      execFileSync(
        "git",
        ["show", `${artifacts.revision}:${member.directory}/${filename}`],
        { cwd: repository },
      ),
    );
  const env = environment(repository, artifacts, offline);
  const run = (args, selected = env) =>
    execFileSync("go", args, { cwd: output, env: selected, stdio: "inherit" });
  run([
    "mod",
    "edit",
    `-module=${modulePath}`,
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
  for (const command of ["generate", "test", "build"])
    run([command, "./..."], vendorEnv);
}
