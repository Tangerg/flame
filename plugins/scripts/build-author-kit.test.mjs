import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { mkdtemp, readFile, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { test } from "node:test";
import { fileURLToPath } from "node:url";

test("an occupied author destination is refused before invoking the toolchain", async (t) => {
  const output = await mkdtemp(join(tmpdir(), "flame-author-output-"));
  t.after(() => rm(output, { recursive: true, force: true }));
  const note = join(output, "notes.txt");
  await writeFile(note, "existing work");
  const result = spawnSync(
    process.execPath,
    [
      fileURLToPath(new URL("./build-author-kit.mjs", import.meta.url)),
      "--offline",
      "--plugin",
      "locale-fr",
      "--output",
      output,
    ],
    { env: { ...process.env, PATH: output }, encoding: "utf8" },
  );
  assert.equal(result.status, 1);
  assert.match(result.stderr, /EEXIST/);
  assert.equal(await readFile(note, "utf8"), "existing work");
});
