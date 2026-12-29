import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { mkdir, mkdtemp, rm, writeFile } from "node:fs/promises";
import { dirname, join } from "node:path";
import { tmpdir } from "node:os";
import { test } from "node:test";
import { root } from "../repository.mjs";

test("author tools build from the exported revision, not the checkout", async (t) => {
  const scratch = await mkdtemp(join(tmpdir(), "flame-author-tools-"));
  t.after(() => rm(scratch, { recursive: true, force: true }));
  const repository = join(scratch, "repository");
  const output = join(scratch, "author");
  await mkdir(repository);
  await mkdir(output);
  const git = (...args) =>
    execFileSync("git", args, { cwd: repository, encoding: "utf8" }).trim();
  const write = async (name, source) => {
    const path = join(repository, name);
    await mkdir(dirname(path), { recursive: true });
    await writeFile(path, source);
  };
  const { GOROOT: toolchainRoot, GOVERSION: goVersion } = JSON.parse(
    execFileSync("go", ["env", "-json", "GOROOT", "GOVERSION"], { cwd: root }),
  );
  const go = goVersion.slice(2);
  const sdkPath = "github.com/Tangerg/flame/sdk/go";
  const program = (prefix) =>
    `package main\n\nimport (\n\t"fmt"\n\n\t"${sdkPath}"\n)\n\nfunc main() { fmt.Print(${JSON.stringify(prefix)} + sdk.Identity) }\n`;
  git("init", "--quiet");
  await write("sdk/go/go.mod", `module ${sdkPath}\n\ngo ${go}\n`);
  await write("sdk/go/sdk.go", 'package sdk\n\nconst Identity = "exported"\n');
  await write("sdk/go/cmd/flame-sdk/main.go", program("sdk-"));
  await write(
    "packages/local-runtime/go.mod",
    `module github.com/Tangerg/flame/packages/local-runtime\n\ngo ${go}\n`,
  );
  await write(
    "runtime/go.mod",
    `module github.com/Tangerg/flame/runtime\n\ngo ${go}\n\nrequire ${sdkPath} v0.0.0\n\nreplace ${sdkPath} => ../sdk/go\n`,
  );
  await write("runtime/cmd/pluginpack/main.go", program("pack-"));
  git("add", "--all");
  git(
    "-c",
    "user.name=Author Test",
    "-c",
    "user.email=author@example.invalid",
    "commit",
    "--quiet",
    "-m",
    "exported source",
  );
  const revision = git("rev-parse", "HEAD");
  await write("sdk/go/sdk.go", 'package sdk\n\nconst Identity = "mutable"\n');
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
      JSON.stringify({
        proxy: join(scratch, "proxy"),
        revision,
        toolchainRoot,
      }),
    ],
    { cwd: repository },
  );
  const executableSuffix = process.platform === "win32" ? ".exe" : "";
  const binary = (name) =>
    execFileSync(join(output, "tools", name + executableSuffix), [], {
      encoding: "utf8",
    });
  assert.equal(binary("flame-sdk"), "sdk-exported");
  assert.equal(binary("pluginpack"), "pack-exported");
});
