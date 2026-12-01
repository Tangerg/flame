import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { mkdir, mkdtemp, rm, writeFile } from "node:fs/promises";
import { dirname, join } from "node:path";
import { tmpdir } from "node:os";
import { test } from "node:test";
import { root } from "../../tooling/repository.mjs";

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
  const go = execFileSync("go", ["env", "GOVERSION"], { encoding: "utf8" })
    .trim()
    .slice(2);
  const sdkPath = "github.com/Tangerg/flame/packages/go-sdk";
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
  await write("sdk/sdk.go", 'package sdk\n\nconst Identity = "author"\n');
  await write(
    "runtime/go.mod",
    `module ${runtimePath}\n\ngo ${go}\n\nrequire ${sdkPath} ${runtimeSDK}\n`,
  );
  await write("runtime/cmd/pluginpack/main.go", program("pack-"));
  const latest = commit("Plugin SDK advances independently");
  const executableSuffix = process.platform === "win32" ? ".exe" : "";
  const proxyTool = join(scratch, "module-proxy" + executableSuffix);
  execFileSync(
    "go",
    ["build", "-mod=readonly", "-o", proxyTool, "./moduleproxy"],
    { cwd: join(root, "tooling"), env: { ...process.env, GOWORK: "off" } },
  );
  const modules = {};
  for (const [path, version, revision, directory] of [
    [sdkPath, runtimeSDK, original, "sdk"],
    [sdkPath, authorSDK, latest, "sdk"],
    [runtimePath, runtimeVersion, latest, "runtime"],
  ]) {
    execFileSync(
      proxyTool,
      [
        "--repository",
        repository,
        "--revision",
        revision,
        "--output",
        proxy,
        "--module",
        path,
        "--version",
        version,
        "--subdir",
        directory,
      ],
      { cwd: repository },
    );
    modules[`${path}@${version}`] = { path, version, revision, directory, go };
  }
  const artifacts = {
    proxy,
    modules,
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
        GOFLAGS: "-modcacherw",
      },
    },
  );
  const binary = (name) =>
    execFileSync(join(output, "tools", name + executableSuffix), [], {
      encoding: "utf8",
    });
  assert.equal(binary("flame-sdk"), "sdk-author");
  assert.equal(binary("pluginpack"), "pack-runtime");
});
