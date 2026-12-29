import { writeFile, mkdir, readdir, rm } from "node:fs/promises";
import { fileURLToPath } from "node:url";
import { execFileSync } from "node:child_process";
import { createRequire } from "node:module";
import path from "node:path";
import * as babel from "@babel/core";
import stylexPlugin from "@stylexjs/babel-plugin";
import { bundleAsync } from "lightningcss";

const root = fileURLToPath(new URL("../", import.meta.url));
const resolve = createRequire(import.meta.url).resolve;
const drag = "@atlaskit/pragmatic-drag-and-drop";
const dragRoot = path.dirname(resolve(`${drag}/package.json`));

// The drag adapter publishes directory entry points, which Node ESM cannot import.
function modulePath(specifier) {
  if (specifier.startsWith(drag + "/")) {
    const file = path.relative(dragRoot, resolve(specifier));
    return drag + "/" + file.split(path.sep).join("/");
  }
  return specifier.startsWith(".") && !specifier.endsWith(".js")
    ? specifier + ".js"
    : specifier;
}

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
  rules.push(...(result.metadata.stylex ?? []));
  const target = path.join(
    root,
    "dist",
    path.relative(path.join(root, "src"), file).replace(/\.tsx?$/, ".js"),
  );
  await mkdir(path.dirname(target), { recursive: true });
  await writeFile(
    target,
    result.code.replace(
      /(from\s+["']|import\s+["']|import\(["'])((?:\.|@atlaskit\/)[^"']+)(["'])/g,
      (_, prefix, specifier, quote) =>
        `${prefix}${modulePath(specifier)}${quote}`,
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
