import { execFileSync } from "node:child_process";
import {
  cp,
  mkdir,
  mkdtemp,
  readdir,
  readFile,
  rm,
  writeFile,
} from "node:fs/promises";
import { join } from "node:path";
import { tmpdir } from "node:os";
import { strict as assert } from "node:assert";
import { test } from "node:test";
import { moduleArtifacts } from "./go-modules.mjs";
import { root } from "./repository.mjs";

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

test("module artifacts use pinned dependency graphs and frozen tool source", async () => {
  const repository = await mkdtemp(join(tmpdir(), "flame-candidate-closure-"));
  const git = (...args) =>
    execFileSync("git", args, { cwd: repository, encoding: "utf8" }).trim();
  const write = async (path, source) => {
    const target = join(repository, path);
    await mkdir(join(target, ".."), { recursive: true });
    await writeFile(target, source);
  };
  const commit = (message) => {
    git("add", "--all");
    git(
      "-c",
      "user.name=Candidate Test",
      "-c",
      "user.email=candidate@example.invalid",
      "commit",
      "-q",
      "-m",
      message,
    );
    return git("rev-parse", "HEAD");
  };
  try {
    git("init", "-q");
    const tooling = JSON.parse(
      execFileSync("go", ["mod", "edit", "-json"], {
        cwd: join(root, "tooling"),
      }),
    );
    await write(
      "go.work",
      `go ${tooling.Go}\nuse (\n ./a\n ./b\n ./tooling\n)\n`,
    );
    await write(
      "a/go.mod",
      `module example.com/a\ngo ${tooling.Go}\nrequire example.com/b v1.0.0\n`,
    );
    await write("a/a.go", "package a\n");
    await write("b/go.mod", `module example.com/b\ngo ${tooling.Go}\n`);
    await write("b/b.go", 'package b\nconst Value = "first"\n');
    await write("tooling/go.mod", await readFile(join(root, "tooling/go.mod")));
    await cp(join(root, "tooling/go.sum"), join(repository, "tooling/go.sum"));
    await cp(
      join(root, "tooling/moduleproxy"),
      join(repository, "tooling/moduleproxy"),
      { recursive: true },
    );
    const first = commit("first immutable module sources");
    await write(
      "a/go.mod",
      `module example.com/a\ngo ${tooling.Go}\nrequire example.com/b v1.1.0\n`,
    );
    await write("b/b.go", 'package b\nconst Value = "second"\n');
    const second = commit("later working graph");
    const tree = git("rev-parse", second + ":b");
    const time = "2026-11-01T00:00:00Z";
    await write(
      "module-candidates.json",
      JSON.stringify({
        "example.com/a": { "v1.0.0": first },
        "example.com/b": { "v1.0.0": first, "v1.1.0": { tree, time } },
      }),
    );
    const coordination = commit("freeze candidate coordination");
    await write(
      "tooling/moduleproxy/main.go",
      "this mutable checkout must never be compiled\n",
    );
    await write("b/go.mod", "this mutable manifest must never be read\n");
    const artifacts = await moduleArtifacts({
      repository,
      revision: coordination,
      output: join(repository, "proxy"),
      offline: true,
      targets: [
        { path: "example.com/a", version: "v1.0.0" },
        { path: "example.com/b", version: "v1.1.0" },
      ],
    });
    assert.deepEqual(Object.keys(artifacts.modules).sort(), [
      "example.com/a@v1.0.0",
      "example.com/b@v1.0.0",
      "example.com/b@v1.1.0",
    ]);
    assert.equal(artifacts.modules["example.com/b@v1.0.0"].revision, first);
    assert.equal(artifacts.modules["example.com/b@v1.1.0"].revision, tree);
    for (const version of ["v1.0.0", "v1.1.0"]) {
      const artifact = artifacts.modules[`example.com/b@${version}`];
      const manifest = artifact.directory
        ? `${artifact.directory}/go.mod`
        : "go.mod";
      assert.match(
        git("show", `${artifact.revision}:${manifest}`),
        /module example.com\/b/,
      );
      const info = JSON.parse(
        await readFile(
          join(repository, `proxy/example.com/b/@v/${version}.info`),
          "utf8",
        ),
      );
      assert.deepEqual(info, {
        Version: version,
        Time: artifact.directory
          ? git("show", "-s", "--format=%cI", artifact.revision)
          : time,
      });
    }
    assert.match(
      await readFile(
        join(repository, "proxy/example.com/a/@v/v1.0.0.mod"),
        "utf8",
      ),
      /example.com\/b v1\.0\.0/,
    );
  } finally {
    await rm(repository, { recursive: true, force: true });
  }
});
