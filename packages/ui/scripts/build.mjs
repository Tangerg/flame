import { writeFile, mkdir, readdir, rm } from "node:fs/promises";
import { fileURLToPath } from "node:url";
import { execFileSync } from "node:child_process";
import path from "node:path";
import * as babel from "@babel/core";
import stylexPlugin from "@stylexjs/babel-plugin";
import { bundleAsync } from "lightningcss";

const root = fileURLToPath(new URL("../", import.meta.url));

async function files(dir) {
  const entries = await readdir(dir, { withFileTypes: true });
  return (
    await Promise.all(
      entries.map((entry) =>
        entry.isDirectory()
          ? files(path.join(dir, entry.name))
          : [path.join(dir, entry.name)],
      ),
    )
  ).flat();
}
await rm(path.join(root, "dist"), { recursive: true, force: true });
await mkdir(path.join(root, "dist"), { recursive: true });
const sources = (await files(path.join(root, "src"))).filter(
  (file) => /\.tsx?$/.test(file) && !file.includes("/generated/"),
);
const { code: documentStyles } = await bundleAsync({
  filename: path.join(root, "src/styles.css"),
});
const rules = [];
for (const file of sources) {
  const result = await babel.transformFileAsync(file, {
    babelrc: false,
    configFile: false,
    presets: [
      "@babel/preset-typescript",
      ["@babel/preset-react", { runtime: "automatic", development: false }],
    ],
    plugins: [
      [
        stylexPlugin,
        {
          dev: false,
          runtimeInjection: false,
          unstable_moduleResolution: { type: "commonJS", rootDir: root },
        },
      ],
    ],
  });
  // Such a call throws as soon as a page loads the module.
  const [left] = result.code.match(/\bstylex\.(?!props\b)[\w.]+\(/) ?? [];
  if (left) {
    const name = path.relative(root, file);
    throw new Error(`${name}: ${left}…) has to stand inside stylex.create`);
  }
  rules.push(...(result.metadata.stylex ?? []));
  const target = path.join(
    root,
    "dist",
    path.relative(path.join(root, "src"), file).replace(/\.tsx?$/, ".js"),
  );
  await mkdir(path.dirname(target), { recursive: true });
  await writeFile(
    target,
    // Sources name their neighbours without the extension that a module address needs.
    result.code.replace(
      /(from\s+["']|import\s+["']|import\(["'])(\.[^"']+?)(?:\.js)?(["'])/g,
      "$1$2.js$3",
    ) + "\n",
  );
}
await writeFile(
  path.join(root, "dist/styles.css"),
  documentStyles +
    "\n" +
    stylexPlugin.processStylexRules(rules, { useLayers: false }),
);
execFileSync(
  process.execPath,
  [
    fileURLToPath(
      new URL("bin/tsc", import.meta.resolve("typescript/package.json")),
    ),
    "-p",
    path.join(root, "tsconfig.json"),
  ],
  { stdio: "inherit" },
);
console.log("Built @flame/ui.");
