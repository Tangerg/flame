import assert from "node:assert/strict";
import { test } from "node:test";
import { authorReadme } from "./author-readme.mjs";

function commands(readme) {
  return readme.split("```sh\n")[1].split("\n```")[0].split("\n");
}

test("a resources-only author project builds without Go or npm", () => {
  const readme = authorReadme({
    plugin: "locale-fr",
    revision: "frozen-source",
  });
  assert.deepEqual(commands(readme), [
    "node build.mjs --source . --output /absolute/new/release --archives /absolute/new/archives",
  ]);
  assert.doesNotMatch(readme, /\b(?:Go|undefined)\b/);
});

test("a backend-only TypeScript author project documents its exported scripts", () => {
  const readme = authorReadme({
    plugin: "service",
    revision: "frozen-source",
    scripts: {
      generate: "node generate.mjs",
      typecheck: "tsc --noEmit",
      package: "node build.mjs --source .",
    },
  });
  assert.deepEqual(commands(readme), [
    "npm ci --ignore-scripts",
    "npm run generate",
    "npm run typecheck",
    "npm run package -- --output /absolute/new/release --archives /absolute/new/archives",
  ]);
});
