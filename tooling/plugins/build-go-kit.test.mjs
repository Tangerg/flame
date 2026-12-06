import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { copyFile, mkdir, mkdtemp, rm, writeFile } from "node:fs/promises";
import { dirname, join } from "node:path";
import { tmpdir } from "node:os";
import { test } from "node:test";
import { pathToFileURL } from "node:url";
import { localGoEnvironment } from "../go-modules.mjs";
import { root } from "../repository.mjs";

test("each author tool uses its own frozen dependency graph", async (t) => {
  const scratch = await mkdtemp(join(tmpdir(), "flame-author-tool-versions-"));
  t.after(() => rm(scratch, { recursive: true, force: true }));
  const repository = join(scratch, "repository");
  const output = join(scratch, "author");
  const proxy = join(scratch, "proxy");
  await mkdir(repository);
  await mkdir(output);
  const git = (...args) =>
    execFileSync("git", args, { cwd: repository, encoding: "utf8" }).trim();
  const write = async (name, source) => {
    const path = join(repository, name);
    await mkdir(dirname(path), { recursive: true });
    await writeFile(path, source);
  };
  const commit = (message) => {
    git("add", "--all");
    git(
      "-c",
      "user.name=Author Test",
      "-c",
      "user.email=author@example.invalid",
      "commit",
      "--quiet",
      "-m",
      message,
    );
    return git("rev-parse", "HEAD");
  };
  const { GOROOT: toolchainRoot, GOVERSION: goVersion } = JSON.parse(
    execFileSync("go", ["env", "-json", "GOROOT", "GOVERSION"], { cwd: root }),
  );
  const go = goVersion.slice(2);
  const goEnv = { ...localGoEnvironment(toolchainRoot), GOWORK: "off" };
  const sdkPath = "github.com/Tangerg/flame/sdk/go";
  const runtimePath = "github.com/Tangerg/flame/runtime";
  const pluginsPath = "github.com/Tangerg/flame/plugins";
  const toolingPath = "github.com/Tangerg/flame/tooling";
  const runtimeSDK = "v0.1.0-author.fixture";
  const authorSDK = "v0.1.1-author.fixture";
  const runtimeVersion = "v0.1.0-author.fixture";
  const program = (prefix) => `package main

import (
	"fmt"

	"${sdkPath}"
)

func main() {
	fmt.Print(${JSON.stringify(prefix)} + sdk.Identity)
}
`;
  git("init", "--quiet");
  await write("sdk/go.mod", `module ${sdkPath}\n\ngo ${go}\n`);
  await write("sdk/go.sum", "");
  await write("sdk/sdk.go", 'package sdk\n\nconst Identity = "runtime"\n');
  await write("sdk/cmd/flame-sdk/main.go", program("sdk-"));
  const original = commit("SDK selected by the frozen Runtime");
  const executableSuffix = process.platform === "win32" ? ".exe" : "";
  const proxyTool = join(scratch, "module-proxy" + executableSuffix);
  execFileSync(
    "go",
    ["build", "-mod=readonly", "-o", proxyTool, "./moduleproxy"],
    { cwd: join(root, "tooling"), env: goEnv },
  );
  const modules = {};
  const publish = (path, version, revision, directory) => {
    const tree = git("rev-parse", revision + ":" + directory);
    execFileSync(
      proxyTool,
      [
        "--repository",
        repository,
        "--tree",
        tree,
        "--time",
        "2026-11-01T00:00:00Z",
        "--output",
        proxy,
        "--module",
        path,
        "--version",
        version,
      ],
      { cwd: repository },
    );
    modules[`${path}@${version}`] = { path, version, tree, go };
  };
  publish(sdkPath, runtimeSDK, original, "sdk");
  const download = (target, cwd, env) =>
    JSON.parse(
      execFileSync("go", ["mod", "download", "-json", target], {
        cwd,
        env: { ...goEnv, ...env },
        encoding: "utf8",
      }),
    );
  const sums = ({ Path, Version, Sum, GoModSum }) =>
    `${Path} ${Version} ${Sum}\n${Path} ${Version}/go.mod ${GoModSum}\n`;
  const selectedSDK = download(`${sdkPath}@${runtimeSDK}`, scratch, {
    GOPROXY: pathToFileURL(proxy).href,
    GONOPROXY: "none",
    GONOSUMDB: sdkPath,
    GOMODCACHE: join(scratch, "fixture-modules"),
    GOFLAGS: "-modcacherw",
  });
  const external = download("golang.org/x/mod", join(root, "tooling"), {
    GOPROXY: "off",
  });
  const externalProxy = join(proxy, external.Path, "@v");
  await mkdir(externalProxy, { recursive: true });
  for (const [suffix, source] of [
    ["info", external.Info],
    ["mod", external.GoMod],
    ["zip", external.Zip],
  ])
    await copyFile(
      source,
      join(externalProxy, `${external.Version}.${suffix}`),
    );
  await write(
    "sdk/go.mod",
    `module ${sdkPath}\n\ngo ${go}\n\nrequire ${external.Path} ${external.Version}\n`,
  );
  await write("sdk/go.sum", sums(external));
  await write(
    "sdk/sdk.go",
    'package sdk\n\nimport "golang.org/x/mod/semver"\n\nvar Identity = "author-" + semver.Major("v1.0.0")\n',
  );
  await write(
    "runtime/go.mod",
    `module ${runtimePath}\n\ngo ${go}\n\nrequire ${sdkPath} ${runtimeSDK}\n`,
  );
  await write("runtime/go.sum", sums(selectedSDK));
  await write("runtime/cmd/pluginpack/main.go", program("pack-"));
  const latest = commit("Plugin SDK advances independently");
  publish(sdkPath, authorSDK, latest, "sdk");
  publish(runtimePath, runtimeVersion, latest, "runtime");
  const artifacts = {
    proxy,
    modules,
    toolchainRoot,
    members: {
      [pluginsPath]: { requires: { [sdkPath]: authorSDK } },
      [toolingPath]: { requires: { [runtimePath]: runtimeVersion } },
    },
  };
  execFileSync(
    process.execPath,
    [
      "--input-type=module",
      "--eval",
      `const [adapter, repository, output, catalog] = process.argv.slice(1);
       const { prepareDevelopmentTools } = await import(adapter);
       await prepareDevelopmentTools({
         repository, output, artifacts: JSON.parse(catalog), offline: true,
       });`,
      new URL("./build-go-kit.mjs", import.meta.url).href,
      repository,
      output,
      JSON.stringify(artifacts),
    ],
    {
      cwd: repository,
      env: {
        ...process.env,
        GOMODCACHE: join(scratch, "modules"),
        GOSUMDB: "sum.golang.org http://127.0.0.1:1",
        GOFLAGS: "-modcacherw",
      },
    },
  );
  const binary = (name) =>
    execFileSync(join(output, "tools", name + executableSuffix), [], {
      encoding: "utf8",
    });
  assert.equal(binary("flame-sdk"), "sdk-author-v1");
  assert.equal(binary("pluginpack"), "pack-runtime");
  for (const [name, path, version] of [
    ["flame-sdk", sdkPath, authorSDK],
    ["pluginpack", runtimePath, runtimeVersion],
  ]) {
    const info = execFileSync(
      "go",
      ["version", "-m", join(output, "tools", name + executableSuffix)],
      { encoding: "utf8" },
    );
    assert.ok(info.includes(`\tmod\t${path}\t${version}\t`), info);
  }
});
