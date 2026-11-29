import { strict as assert } from "node:assert";
import { spawnSync } from "node:child_process";
import {
  mkdir,
  mkdtemp,
  readdir,
  readFile,
  rm,
  writeFile,
} from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { test } from "node:test";
import { root } from "./repository.mjs";

test(
  "a failed desktop build preserves the previously published bundle",
  { skip: process.platform !== "darwin" },
  async (t) => {
    const output = await mkdtemp(join(tmpdir(), "flame-desktop-bundle-"));
    t.after(() => rm(output, { recursive: true, force: true }));
    const bundle = join(output, "flame.app");
    const contents = join(bundle, "Contents");
    await mkdir(contents, { recursive: true });
    const published = join(contents, "Info.plist");
    const previous = await readFile(
      join(root, "apps/desktop/build/darwin/Info.dev.plist"),
    );
    await writeFile(published, previous);

    const unavailableBinary = join(output, "missing-native");
    const result = spawnSync(
      process.execPath,
      [
        "tooling/desktop-bundle.mjs",
        "--output",
        bundle,
        "--binary",
        unavailableBinary,
        "--plist",
        "apps/desktop/build/darwin/Info.plist",
      ],
      { cwd: root, encoding: "utf8" },
    );
    assert.equal(result.status, 1, result.stderr);
    assert.ok(result.stderr.includes(unavailableBinary), result.stderr);
    assert.deepEqual(await readdir(output), ["flame.app"]);
    assert.deepEqual(await readdir(contents), ["Info.plist"]);
    assert.deepEqual(await readFile(published), previous);
  },
);
