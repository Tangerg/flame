import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import {
  access,
  cp,
  mkdir,
  mkdtemp,
  readFile,
  readdir,
  rm,
  symlink,
  writeFile,
} from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { test } from "node:test";
import { fileURLToPath } from "node:url";
import { buildPlugins } from "./build.mjs";
import { buildBackend } from "@flame/plugin-build/backend";

test("exported native author plans load without a Node backend SDK", async () => {
  const root = await mkdtemp(join(tmpdir(), "flame-native-author-"));
  try {
    const author = join(root, "native author 作者");
    await mkdir(join(author, "package"), { recursive: true });
    await writeFile(
      join(author, "package/plugin.json"),
      JSON.stringify({
        name: "example.native",
        version: "1.0.0",
        extensions: {
          "io.github.tangerg.flame": { declaration: "declaration.json" },
        },
      }),
    );
    await writeFile(
      join(author, "package/declaration.json"),
      JSON.stringify({
        backend: { runtime: "native", entry: "bin/native", args: ["--serve"] },
      }),
    );
    await cp(
      new URL("./build.mjs", import.meta.url),
      join(author, "build.mjs"),
    );
    execFileSync(
      process.execPath,
      [
        "--input-type=module",
        "--eval",
        `import assert from "node:assert/strict";
import { pathToFileURL } from "node:url";
const author = process.argv[1];
const { readBuildPlan } = await import(pathToFileURL(author + "/build.mjs"));
const { declaration } = await readBuildPlan(author);
assert.deepEqual(declaration.backend, { runtime: "native", entry: "bin/native", args: ["--serve"] });
`,
        author,
      ],
      { cwd: author, stdio: "pipe" },
    );
  } finally {
    await rm(root, { recursive: true, force: true });
  }
});

test("managed release bytes are independent of the checkout name", async () => {
  const root = await mkdtemp(join(tmpdir(), "flame-backend-release-"));
  async function build(name) {
    const project = join(root, name);
    const input = "author.ts";
    const directory = join(project, "output");
    await mkdir(project, { recursive: true });
    await writeFile(
      join(project, input),
      'export default { name: "example" };\n',
    );
    await buildBackend({
      project,
      input,
      directory,
    });
    const files = new Map();
    for (const file of await readdir(directory)) {
      files.set(file, await readFile(join(directory, file)));
    }
    return files;
  }
  try {
    const first = await build("first");
    const second = await build("packages/second");
    assert.ok(first.has("start.mjs"));
    assert.deepEqual([...first.keys()].sort(), [...second.keys()].sort());
    for (const [file, bytes] of first) {
      assert.ok(bytes.equals(second.get(file)), file);
    }
  } finally {
    await rm(root, { recursive: true, force: true });
  }
});

test("managed maps preserve the author root, linked SDK and nested package identities", async (t) => {
  const project = await mkdtemp(join(tmpdir(), "flame-backend-maps-"));
  t.after(() => rm(project, { recursive: true, force: true }));
  for (const name of ["one", "two"]) {
    const folder = join(project, "node_modules", name);
    const nested = join(folder, "node_modules", "shared");
    await mkdir(nested, { recursive: true });
    await writeFile(
      join(folder, "index.js"),
      'export { value } from "shared";',
    );
    await writeFile(
      join(nested, "index.js"),
      `export const value = { name: "${name}" };`,
    );
  }
  const directory = join(project, "output");
  await writeFile(
    join(project, "start.ts"),
    'import {value as a} from "one"; import {value as b} from "two"; export default [a, b];',
  );
  await buildBackend({ project, input: "start.ts", directory });
  const sources = new Map();
  for (const file of await readdir(directory)) {
    if (!file.endsWith(".map")) continue;
    const map = JSON.parse(await readFile(join(directory, file), "utf8"));
    const ignored = new Set(map.ignoreList);
    map.sources.forEach((source, index) =>
      sources.set(source, ignored.has(index)),
    );
  }
  assert.equal(sources.get("author/start.ts"), false);
  assert.equal(
    sources.get("dependencies/@flame/backend-sdk/src/start.ts"),
    true,
  );
  assert.equal(
    sources.get("dependencies/one/node_modules/shared/index.js"),
    true,
  );
  assert.equal(
    sources.get("dependencies/two/node_modules/shared/index.js"),
    true,
  );
});

for (const [kind, content, problem] of [
  [
    "missing dependency",
    'import "missing-backend-package";',
    /resolve|unresolved|not found/i,
  ],
  [
    "computed import",
    "const name=process.env.MODULE; await import(name);",
    /dynamic imports must name/,
  ],
  [
    "computed require",
    "const name=process.env.MODULE; require(name);",
    /require must name/,
  ],
  [
    "a typed computed require",
    "const name=process.env.MODULE; require!(name);",
    /require must name/,
  ],
  ["native addon", 'import "./binding.node";', /native addons/],
]) {
  test(`portable backend refuses ${kind} before publication`, async () => {
    const directory = await mkdtemp(join(tmpdir(), "flame-backend-closure-"));
    try {
      await writeFile(
        join(directory, "author.ts"),
        content + "\nexport default {};\n",
      );
      await assert.rejects(
        buildBackend({
          project: directory,
          input: "author.ts",
          directory: join(directory, "output"),
        }),
        problem,
      );
    } finally {
      await rm(directory, { recursive: true, force: true });
    }
  });
}

test("replacement refuses to erase the author project", async () => {
  const root = await mkdtemp(join(tmpdir(), "flame-release-"));
  try {
    const author = join(root, "author");
    await mkdir(join(author, "package"), { recursive: true });
    const manifest = JSON.stringify({
      $schema: "https://agent-plugins.org/schemas/1.0.0/plugin.schema.json",
      name: "acme.plugin",
      version: "1.0.0",
    });
    await writeFile(join(author, "package/plugin.json"), manifest);
    for (const output of [author, root, join(author, "package/out")]) {
      await assert.rejects(
        buildPlugins([{ source: author, output }], {
          os: "darwin",
          arch: "arm64",
        }),
        /build destinations must be outside the plugin source/,
      );
    }
    assert.equal(
      await readFile(join(author, "package/plugin.json"), "utf8"),
      manifest,
    );
    const output = join(root, "output");
    execFileSync(
      process.execPath,
      [
        fileURLToPath(new URL("./build.mjs", import.meta.url)),
        "--source",
        ".",
        "--output",
        output,
      ],
      { cwd: author },
    );
    assert.equal(await readFile(join(output, "plugin.json"), "utf8"), manifest);
  } finally {
    await rm(root, { recursive: true, force: true });
  }
});

test("an archive collision preserves the ZIP and leaves the build path retryable", async (t) => {
  const root = await mkdtemp(join(tmpdir(), "flame-release-retry-"));
  t.after(() => rm(root, { recursive: true, force: true }));
  const source = fileURLToPath(
    new URL("../../plugins/locale-fr", import.meta.url),
  );
  const archives = join(root, "archives");
  const archive = "plugin-flame.locale.fr-1.0.0.zip";
  await buildPlugins([{ source, output: join(root, "original") }], {
    archives,
  });
  const original = await readFile(join(archives, archive));

  const output = join(root, "retry");
  await assert.rejects(
    buildPlugins([{ source, output }], { archives }),
    /file (?:already )?exists/i,
  );
  await assert.rejects(access(output), { code: "ENOENT" });
  assert.deepEqual(await readFile(join(archives, archive)), original);

  await buildPlugins([{ source, output }], { archives: root });
  const release = JSON.parse(
    await readFile(join(output, "manifest.json"), "utf8"),
  );
  assert.equal(release.package, "flame.locale.fr");
  assert.deepEqual(await readFile(join(root, archive)), original);
});

test("repository native packaging resolves Go modules with workspace mode disabled", async () => {
  const root = await mkdtemp(join(tmpdir(), "flame-module-release-"));
  try {
    const output = join(root, "release");
    execFileSync(
      process.execPath,
      [
        fileURLToPath(new URL("./build-packages.mjs", import.meta.url)),
        "--plugin",
        "memory",
        "--os",
        "linux",
        "--arch",
        "amd64",
        "--output",
        output,
      ],
      {
        cwd: root,
        env: {
          ...process.env,
          GOWORK: "off",
          GOOS: "windows",
          GOARCH: "arm64",
        },
        stdio: "pipe",
      },
    );
    const release = JSON.parse(
      await readFile(join(output, "memory/manifest.json"), "utf8"),
    );
    assert.equal(release.package, "flame.memory");
    // A Frame release is one manifest and its artifacts; a lock file would be
    // an undeclared artifact that installation refuses.
    await assert.rejects(readFile(join(output, "memory/plugin.lock.json")), {
      code: "ENOENT",
    });
    assert.deepEqual(
      release.units.find((unit) => unit.id === "backend").variants,
      [{ os: "linux", arch: "amd64", path: "bin/memory" }],
    );
    const executable = await readFile(join(output, "memory/bin/memory"));
    assert.deepEqual([...executable.subarray(0, 4)], [0x7f, 0x45, 0x4c, 0x46]);
    assert.equal(executable.readUInt16LE(18), 62);
  } finally {
    await rm(root, { recursive: true, force: true });
  }
});

test("an exported release builder compiles its component from any author directory", async (t) => {
  const root = await mkdtemp(join(tmpdir(), "flame-author-component-"));
  t.after(() => rm(root, { recursive: true, force: true }));
  const executable = process.platform === "win32" ? ".exe" : "";
  const pluginpack = join(root, "pluginpack" + executable);
  execFileSync("go", ["build", "-o", pluginpack, "./cmd/pluginpack"], {
    cwd: fileURLToPath(new URL("../../runtime/", import.meta.url)),
  });
  for (const name of [
    "plain-author",
    "author project",
    "作者项目",
    "author %#",
  ]) {
    const author = join(root, name);
    await mkdir(join(author, "component"), { recursive: true });
    await writeFile(
      join(author, "component/component.tsx"),
      'export const Title = () => "author component";\n',
    );
    await mkdir(join(author, "package/io.github.tangerg.flame"), {
      recursive: true,
    });
    await writeFile(
      join(author, "package/plugin.json"),
      JSON.stringify({
        $schema: "https://agent-plugins.org/schemas/1.0.0/plugin.schema.json",
        name: "example.component",
        version: "1.0.0",
        extensions: {
          "io.github.tangerg.flame": {
            declaration: "io.github.tangerg.flame/declaration.json",
          },
        },
      }),
    );
    await writeFile(
      join(author, "package/io.github.tangerg.flame/declaration.json"),
      JSON.stringify({
        protocol: "io.github.tangerg.flame/plugin/2",
        components: [
          {
            id: "title",
            title: "Title",
            scope: "installation",
            placement: "export",
            entry: "io.github.tangerg.flame/components/component.js",
            export: "Title",
          },
        ],
      }),
    );
    await cp(
      new URL("./build.mjs", import.meta.url),
      join(author, "build.mjs"),
    );
    await mkdir(join(author, "tools"));
    await cp(pluginpack, join(author, "tools/pluginpack" + executable));
    await symlink(
      fileURLToPath(new URL("../../node_modules", import.meta.url)),
      join(author, "node_modules"),
      "junction",
    );
    const output = join(root, name + " release");
    execFileSync(
      process.execPath,
      [join(author, "build.mjs"), "--source", author, "--output", output],
      { cwd: root, stdio: "pipe" },
    );
    assert.match(
      await readFile(
        join(output, "io.github.tangerg.flame/components/component.js"),
        "utf8",
      ),
      /author component/,
    );
  }
});
