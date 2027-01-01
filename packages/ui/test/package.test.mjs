import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { mkdtemp, readFile, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import path from "node:path";
import { test } from "node:test";
import { fileURLToPath } from "node:url";
import { rolldown } from "rolldown";
import {
  createConsumerLock,
  packConsumerDependency,
} from "../../../tooling/npm-consumer.mjs";

const pack = (directory, consumer) =>
  packConsumerDependency(
    fileURLToPath(new URL(directory, import.meta.url)),
    consumer,
  );

test("the packed UI and icons build in a project that has neither the host nor a StyleX compiler", async (t) => {
  const project = await mkdtemp(path.join(tmpdir(), "flame-ui-consumer-"));
  t.after(() => rm(project, { recursive: true, force: true }));
  const icons = await pack("../../icons", project);
  const ui = await pack("..", project);
  const { exports, peerDependencies, devDependencies } = ui.manifest;
  const consumer = {
    private: true,
    type: "module",
    dependencies: {
      "@flame/ui": ui.resolved,
      "@flame/icons": icons.resolved,
      ...peerDependencies,
      "@types/react": devDependencies["@types/react"],
      "@types/react-dom": devDependencies["@types/react-dom"],
    },
  };
  const rootLock = JSON.parse(
    await readFile(new URL("../../../package-lock.json", import.meta.url)),
  );
  // Reading the tokens takes the compiler; everything else is compiled already.
  const modules = Object.keys(exports)
    .filter((entry) => !/\.css$|\.stylex$/.test(entry))
    .map((entry) => "@flame/ui" + entry.slice(1));
  const entry = path.join(project, "index.ts");
  const files = {
    "package.json": JSON.stringify(consumer),
    "package-lock.json": JSON.stringify(
      createConsumerLock(rootLock, consumer, [icons, ui]),
    ),
    "tsconfig.json": JSON.stringify({
      compilerOptions: {
        target: "ES2022",
        module: "ESNext",
        moduleResolution: "Bundler",
        lib: ["DOM", "ESNext"],
        strict: true,
        noEmit: true,
        types: [],
      },
      files: ["index.ts"],
    }),
    "index.ts": [...modules, "@flame/icons/react"]
      .map((module, i) => `export * as module${i} from "${module}";\n`)
      .join(""),
  };
  for (const [name, text] of Object.entries(files)) {
    await writeFile(path.join(project, name), text);
  }
  const run = (command, ...args) =>
    execFileSync(command, args, { cwd: project, stdio: "inherit" });
  run(
    "npm",
    "install",
    "--offline",
    "--ignore-scripts",
    "--no-audit",
    "--no-fund",
  );

  const typescript = import.meta.resolve("typescript/package.json");
  const tsc = fileURLToPath(new URL("bin/tsc", typescript));
  await t.test("its types are complete", () => {
    run(process.execPath, tsc);
  });

  await t.test(
    "its types name none of the libraries behind its controls",
    () => {
      const files = execFileSync(process.execPath, [tsc, "--listFilesOnly"], {
        cwd: project,
        encoding: "utf8",
      }).split("\n");
      const controls =
        /node_modules\/(?:@base-ui|@floating-ui|@react-(?:aria|stately|types)|react-(?:aria|stately))/;
      assert.ok(
        files.some((file) => file.includes("@flame/ui/dist/index.d.ts")),
      );
      assert.deepEqual(
        files.filter((file) => controls.test(file)),
        [],
      );
    },
  );

  await t.test("its code and styles are complete", async () => {
    const bundle = await rolldown({
      input: entry,
      platform: "browser",
      checks: { moduleLevelDirective: false },
    });
    const { output } = await bundle.generate({ format: "esm" });
    await bundle.close();
    const chunks = new Set(output.map(({ fileName }) => fileName));
    const missing = output.flatMap(({ imports }) =>
      imports.filter((name) => !chunks.has(name)),
    );
    assert.deepEqual(missing, []);

    const code = output.map((chunk) => chunk.code).join("\n");
    const styles = await readFile(
      path.join(project, "node_modules/@flame/ui/dist/styles.css"),
      "utf8",
    );
    const ruled = new Set(styles.match(/(?<=\.)[\w-]+/g));
    const used = [...code.matchAll(/\{[^{}]*\$\$css: true[^{}]*\}/g)].flatMap(
      ([style]) => style.match(/(?<=["\s])x[\da-z]{5,}(?=["\s])/g) ?? [],
    );
    assert.ok(used.length > 0);
    assert.deepEqual(
      [...new Set(used)].filter((name) => !ruled.has(name)),
      [],
    );
  });
});
