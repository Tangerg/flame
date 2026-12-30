import { test } from "node:test";
import assert from "node:assert/strict";
import { execFile } from "node:child_process";
import { promisify } from "node:util";
import {
  mkdtemp,
  mkdir,
  writeFile,
  readFile,
  readdir,
  rm,
} from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";

const script = fileURLToPath(new URL("./build-packages.mjs", import.meta.url));
const run = promisify(execFile);

function buildCatalog(output, ...args) {
  return run(process.execPath, [script, "--output", output, ...args]);
}

async function withSeededOutput(fn) {
  const dir = await mkdtemp(join(tmpdir(), "flame-build-packages-"));
  const output = join(dir, "release");
  await mkdir(output, { recursive: true });
  await writeFile(join(output, "previous-release.txt"), "previous\n");
  try {
    await fn(output);
  } finally {
    await rm(dir, { recursive: true, force: true });
  }
}

// An invalid selection must be rejected before the output is touched, so a
// missing or non-plugin --plugin can never replace an existing release with an
// empty directory.
async function rejectsWithoutReplacing(args) {
  await withSeededOutput(async (output) => {
    await assert.rejects(
      run("node", [
        script,
        "--os",
        "darwin",
        "--arch",
        "arm64",
        "--output",
        output,
        "--replace",
        ...args,
      ]),
    );
    assert.deepEqual(await readdir(output), ["previous-release.txt"]);
  });
}

test("a missing plugin name fails without replacing output", () =>
  rejectsWithoutReplacing(["--plugin", "does-not-exist"]));

test("a non-plugin directory selection fails without replacing output", () =>
  rejectsWithoutReplacing(["--plugin", "scripts"]));

test("the collection rejects archives inside the replaced directory", () =>
  withSeededOutput(async (output) => {
    await assert.rejects(
      run(process.execPath, [
        script,
        "--plugin",
        "locale-fr",
        "--output",
        output,
        "--archives",
        join(output, "archives"),
        "--replace",
      ]),
      /archive directory must be outside the build output/,
    );
    assert.deepEqual(await readdir(output), ["previous-release.txt"]);
  }));

test("an empty catalog publishes its preset without a Go toolchain", async (t) => {
  const dir = await mkdtemp(join(tmpdir(), "flame-build-packages-"));
  t.after(() => rm(dir, { recursive: true, force: true }));
  const preset = join(dir, "empty.json");
  const output = join(dir, "release");
  const contents = JSON.stringify({
    packages: {},
    workspaceTools: "read-only",
  });
  await writeFile(preset, contents);
  await run(
    process.execPath,
    [script, "--output", output, "--preset", preset],
    {
      env: { ...process.env, PATH: dir },
    },
  );
  assert.deepEqual(await readdir(output), ["preset.json"]);
  assert.equal(await readFile(join(output, "preset.json"), "utf8"), contents);
});

test("an explicit preset builds only its named releases", async (t) => {
  const dir = await mkdtemp(join(tmpdir(), "flame-build-packages-"));
  t.after(() => rm(dir, { recursive: true, force: true }));
  const preset = join(dir, "research.json");
  const output = join(dir, "release");
  const contents = JSON.stringify({
    packages: { "locale-fr": true, "locale-de": false },
    providers: [],
    workspaceTools: "read-only",
  });
  await writeFile(preset, contents);
  await buildCatalog(output, "--preset", preset);
  assert.deepEqual(await readdir(output), [
    "locale-de",
    "locale-fr",
    "preset.json",
  ]);
  assert.equal(await readFile(join(output, "preset.json"), "utf8"), contents);
});

test("replacement preserves an unrelated output directory", () =>
  withSeededOutput(async (output) => {
    await assert.rejects(
      buildCatalog(output, "--plugin", "locale-fr", "--replace"),
      /cannot replace unowned path/,
    );
    assert.deepEqual(await readdir(output), ["previous-release.txt"]);
  }));

test("replacement checks an existing release's inventory before swapping catalogs", async (t) => {
  const dir = await mkdtemp(join(tmpdir(), "flame-build-packages-"));
  t.after(() => rm(dir, { recursive: true, force: true }));
  const output = join(dir, "release");
  await buildCatalog(output, "--plugin", "locale-fr");
  const manifest = join(output, "locale-fr", "manifest.json");
  const original = await readFile(manifest);
  const localCopy = join(output, "locale-fr", "local-copy.txt");
  await writeFile(localCopy, "preserve this local copy");
  await assert.rejects(
    buildCatalog(output, "--plugin", "locale-de", "--replace"),
    /cannot replace unowned path.*local-copy\.txt/,
  );
  assert.equal(await readFile(localCopy, "utf8"), "preserve this local copy");
  await rm(localCopy);

  await assert.rejects(
    buildCatalog(output, "--plugin", "memory", "--arch", "arm64", "--replace"),
    /native backend needs an operating system/,
  );
  assert.deepEqual(await readFile(manifest), original);

  await buildCatalog(output, "--plugin", "locale-de", "--replace");
  assert.deepEqual(await readdir(output), ["locale-de"]);
});
