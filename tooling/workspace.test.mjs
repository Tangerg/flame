import { execFileSync } from "node:child_process";
import {
  cp,
  mkdir,
  mkdtemp,
  readdir,
  readFile,
  rm,
  symlink,
  writeFile,
} from "node:fs/promises";
import { join } from "node:path";
import { tmpdir } from "node:os";
import { strict as assert } from "node:assert";
import { test } from "node:test";
import { moduleArtifacts } from "./go-modules.mjs";
import { root, run } from "./repository.mjs";

async function copyWorkspaceTool(repository) {
  await cp(join(root, "tooling"), join(repository, "tooling"), {
    recursive: true,
  });
  await mkdir(join(repository, "packages/local-runtime"), {
    recursive: true,
  });
  await cp(
    join(root, "packages/local-runtime/node-release.json"),
    join(repository, "packages/local-runtime/node-release.json"),
  );
}

test("Go resolves workspace packages when the shell enters through a directory alias", async (t) => {
  const directory = await mkdtemp(join(tmpdir(), "flame-workspace-alias-"));
  t.after(() => rm(directory, { recursive: true, force: true }));
  const alias = join(directory, "checkout");
  await symlink(root, alias, "junction");
  const packages = run(
    "go",
    ["list", "-f", "{{.Name}}", "./sdk/go/identity/..."],
    root,
    { ...process.env, PWD: alias, GOWORK: join(root, "go.work") },
    true,
  );
  assert.equal(packages.toString().trim(), "identity");
});

test("the setup coordinator loads without installed npm dependencies", async () => {
  const repository = await mkdtemp(join(tmpdir(), "flame-clean-setup-"));
  try {
    await copyWorkspaceTool(repository);
    execFileSync(
      process.execPath,
      [
        "--input-type=module",
        "--eval",
        'await import("./tooling/workspace.mjs")',
      ],
      { cwd: repository, stdio: "pipe", env: process.env },
    );
  } finally {
    await rm(repository, { recursive: true, force: true });
  }
});

test("desktop staging retains the embedded Web distribution when preparation fails", async () => {
  const repository = await mkdtemp(join(tmpdir(), "flame-desktop-stage-"));
  try {
    await copyWorkspaceTool(repository);
    const output = join(repository, "apps/desktop/assets/web");
    const bundle = join(repository, "apps/web/dist");
    await mkdir(output, { recursive: true });
    await mkdir(join(repository, "apps/web"), { recursive: true });
    await mkdir(join(repository, "plugins"));
    await writeFile(
      join(repository, "package.json"),
      JSON.stringify({
        name: "desktop-stage-fixture",
        private: true,
        workspaces: ["apps/web", "plugins"],
      }),
    );
    for (const [directory, name] of [
      ["apps/web", "@flame/web"],
      ["plugins", "@flame/plugins"],
    ])
      await writeFile(
        join(repository, directory, "package.json"),
        JSON.stringify({
          name,
          scripts: { build: "node --version" },
        }),
      );
    const stage = () =>
      execFileSync(process.execPath, ["tooling/workspace.mjs", "stage-web"], {
        cwd: repository,
        stdio: "pipe",
      });
    const index = join(output, "index.html");
    await writeFile(index, "previous Web distribution");
    await writeFile(join(output, "retired.js"), "previous asset");
    assert.throws(stage, { status: 1 });
    assert.equal(await readFile(index, "utf8"), "previous Web distribution");
    assert.deepEqual((await readdir(output)).sort(), [
      "index.html",
      "retired.js",
    ]);

    await mkdir(bundle);
    await writeFile(join(bundle, "index.html"), "current Web distribution");
    await writeFile(join(bundle, "current.js"), "current asset");
    stage();
    assert.equal(await readFile(index, "utf8"), "current Web distribution");
    assert.deepEqual((await readdir(output)).sort(), [
      "current.js",
      "index.html",
    ]);
    assert.deepEqual(await readdir(join(output, "..")), ["web"]);
  } finally {
    await rm(repository, { recursive: true, force: true });
  }
});

test("module artifacts publish the Go SDK from the exported revision", async () => {
  const repository = await mkdtemp(join(tmpdir(), "flame-sdk-artifact-"));
  const git = (...args) =>
    execFileSync("git", args, { cwd: repository, encoding: "utf8" }).trim();
  const write = async (path, source) => {
    const target = join(repository, path);
    await mkdir(join(target, ".."), { recursive: true });
    await writeFile(target, source);
  };
  try {
    git("init", "-q");
    const tooling = JSON.parse(
      execFileSync("go", ["mod", "edit", "-json"], {
        cwd: join(root, "tooling"),
      }),
    );
    const selected = tooling.Require.filter(({ Path }) =>
      ["golang.org/x/mod", "golang.org/x/sys"].includes(Path),
    ).map(({ Path, Version }) => `require ${Path} ${Version}\n`);
    await write("go.work", `go ${tooling.Go}\nuse (\n ./sdk/go\n ./tooling\n)\n`);
    const sdkManifest = `module github.com/Tangerg/flame/sdk/go\ngo ${tooling.Go}\n`;
    await write("sdk/go/go.mod", sdkManifest);
    await write("sdk/go/sdk.go", "package sdk\nconst Value = \"exported\"\n");
    await write(
      "tooling/go.mod",
      `module github.com/Tangerg/flame/tooling\ngo ${tooling.Go}\n${selected.join("")}`,
    );
    await cp(join(root, "tooling/go.sum"), join(repository, "tooling/go.sum"));
    await cp(
      join(root, "tooling/moduleproxy"),
      join(repository, "tooling/moduleproxy"),
      { recursive: true },
    );
    git("add", "--all");
    git(
      "-c",
      "user.name=Export Test",
      "-c",
      "user.email=export@example.invalid",
      "commit",
      "-q",
      "-m",
      "exported source",
    );
    const revision = git("rev-parse", "HEAD");
    await write("sdk/go/sdk.go", "package sdk\nconst Value = \"mutable\"\n");
    await write(
      "tooling/moduleproxy/main.go",
      "this mutable checkout must never be compiled\n",
    );
    const { sdk } = await moduleArtifacts({
      repository,
      revision,
      output: join(repository, "proxy"),
      offline: true,
    });
    assert.equal(sdk.revision, revision);
    assert.match(sdk.version, new RegExp(`^v0\\.0\\.0-\\d{14}-${revision.slice(0, 12)}$`));
    const published = join(
      repository,
      "proxy/github.com/!tangerg/flame/sdk/go/@v",
      sdk.version,
    );
    assert.equal(await readFile(published + ".mod", "utf8"), sdkManifest);
    assert.match(
      execFileSync("unzip", ["-p", published + ".zip", `github.com/Tangerg/flame/sdk/go@${sdk.version}/sdk.go`], {
        encoding: "utf8",
      }),
      /"exported"/,
    );
  } finally {
    await rm(repository, { recursive: true, force: true });
  }
});
