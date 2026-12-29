import { strict as assert } from "node:assert";
import { execFileSync } from "node:child_process";
import { createHash } from "node:crypto";
import {
  chmod,
  copyFile,
  mkdir,
  mkdtemp,
  readFile,
  readdir,
  rm,
  writeFile,
} from "node:fs/promises";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { pathToFileURL } from "node:url";
import { test } from "node:test";

async function fixture(t) {
  const temporary = await mkdtemp(join(tmpdir(), "flame-office-toolchain-"));
  t.after(() => rm(temporary, { recursive: true, force: true }));
  const write = async (path, bytes) => {
    await mkdir(dirname(path), { recursive: true });
    await writeFile(path, bytes);
  };
  const hash = (bytes, algorithm = "sha256", encoding = "hex") =>
    createHash(algorithm).update(bytes).digest(encoding);
  const source = join(temporary, "source");
  const files = {
    "bin/dsoffice": "native binary fixture",
    "program/resources": "Office resources",
    LICENSE: "license fixture",
    "sources/worker.cxx": "source fixture",
  };
  for (const [name, bytes] of Object.entries(files)) {
    await write(join(source, "package", name), bytes);
  }
  await chmod(join(source, "package/bin/dsoffice"), 0o755);
  const version = "1.2.3";
  const manifest = JSON.stringify({
    version,
    source: { version: "26.8" },
    engine: { executable: "bin/dsoffice", programDirectory: "program" },
    files: Object.fromEntries(
      Object.entries(files).map(([name, bytes]) => [name, hash(bytes)]),
    ),
  });
  await write(join(source, "package/prebuilds.json"), manifest);
  const cache = join(temporary, "cache");
  await mkdir(cache);
  const archive = join(cache, `libreoffice-kit-darwin-arm64-${version}.tgz`);
  execFileSync("tar", ["-czf", archive, "-C", source, "package"]);
  const release = {
    version,
    targets: {
      arm64: {
        integrity: `sha512-${hash(await readFile(archive), "sha512", "base64")}`,
        manifestSha256: hash(manifest),
      },
    },
  };
  await write(
    join(temporary, "backend/office-release.json"),
    JSON.stringify(release),
  );
  await copyFile(
    new URL("../backend/office-package.ts", import.meta.url),
    join(temporary, "backend/office-package.ts"),
  );
  const script = join(temporary, "scripts/office-toolchain.mjs");
  await mkdir(dirname(script));
  await copyFile(new URL("./office-toolchain.mjs", import.meta.url), script);
  const { stageOffice } = await import(pathToFileURL(script).href);
  const options = {
    arch: "arm64",
    output: join(temporary, "output"),
    cache,
    offline: true,
  };
  return { stageOffice, options, archive, files };
}

test("stages the complete verified release offline and verifies reuse", async (t) => {
  const { stageOffice, options, files } = await fixture(t);
  const executable = await stageOffice(options);
  const installation = dirname(dirname(executable));
  for (const [name, content] of Object.entries(files)) {
    assert.equal(await readFile(join(installation, name), "utf8"), content);
  }
  assert.equal(await stageOffice(options), executable);
  await writeFile(join(installation, "program/resources"), "corrupt resources");
  await assert.rejects(stageOffice(options), /installation checksum mismatch/);
  assert.equal(
    await readFile(join(installation, "program/resources"), "utf8"),
    "corrupt resources",
  );
});

test("refuses corrupt cached archives before extraction", async (t) => {
  const { stageOffice, options, archive } = await fixture(t);
  await writeFile(archive, "corrupt archive");
  await assert.rejects(
    stageOffice(options),
    /prepared Office artifact checksum mismatch/,
  );
  assert.deepEqual(await readdir(options.output), []);
});

test("requires a supported architecture and an explicitly prepared offline archive", async (t) => {
  const { stageOffice, options, archive } = await fixture(t);
  await assert.rejects(
    stageOffice({ ...options, arch: "other" }),
    /no selected artifact/,
  );
  await rm(archive);
  await assert.rejects(
    stageOffice(options),
    /missing prepared Office artifact/,
  );
});

test("concurrent installers share one verified release", async (t) => {
  const { stageOffice, options, files } = await fixture(t);
  const [first, second] = await Promise.all([
    stageOffice(options),
    stageOffice(options),
  ]);
  assert.equal(second, first);
  assert.equal(await readFile(first, "utf8"), files["bin/dsoffice"]);
  assert.equal((await readdir(options.output)).length, 1);
});

test("only a complete verified download can populate the offline cache", async (t) => {
  const { stageOffice, options, archive, files } = await fixture(t);
  const bytes = await readFile(archive);
  await rm(archive);
  const online = { ...options, offline: false };
  const download = t.mock.method(
    globalThis,
    "fetch",
    async () => new Response("incomplete"),
  );
  await assert.rejects(
    stageOffice(online),
    /downloaded Office artifact checksum mismatch/,
  );
  assert.deepEqual(await readdir(options.cache), []);
  assert.deepEqual(await readdir(options.output), []);
  download.mock.mockImplementation(async () => new Response(bytes));
  const executable = await stageOffice(online);
  assert.equal(await readFile(executable, "utf8"), files["bin/dsoffice"]);
  assert.deepEqual(await readFile(archive), bytes);
});
