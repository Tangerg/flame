import { realpath } from "node:fs/promises";
import { basename, join, relative } from "node:path";
import { parseArgs } from "node:util";
import { stageNode } from "./node-companion.mjs";
import { root, run } from "./repository.mjs";

const programs = {
  runner: "github.com/Tangerg/frame/cmd/frame-runner",
  writer: "./cmd/flame-worktree-writer",
  sandbox: "./cmd/flame-plugin-sandbox",
};

/** A smaller plugin catalog still needs the same executables as the product. */
export async function stageRuntimeCompanions(directory, env) {
  const node = await stageNode({
    os: env.GOOS,
    arch: env.GOARCH,
    output: directory,
    offline: true,
  });
  run(
    "go",
    [
      "build",
      "-mod=readonly",
      "-trimpath",
      "-o",
      directory,
      ...Object.values(programs),
    ],
    join(root, "runtime"),
    env,
  );
  const files = { node: relative(await realpath(directory), node) };
  for (const [name, entry] of Object.entries(programs)) {
    files[name] = basename(entry);
  }
  return files;
}

if (import.meta.main) {
  const { values } = parseArgs({
    options: {
      os: { type: "string" },
      arch: { type: "string" },
      output: { type: "string" },
    },
  });
  await stageRuntimeCompanions(values.output, {
    ...process.env,
    GOWORK: "off",
    GOOS: values.os,
    GOARCH: values.arch,
  });
}
