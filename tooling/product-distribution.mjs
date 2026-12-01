import { join } from "node:path";
import { stageNode } from "./node-companion.mjs";
import { root, run } from "./repository.mjs";

const runtimeModule = join(root, "runtime");
const productExecutables = {
  runtime: {
    executable: "flame-runtime",
    module: runtimeModule,
    entrypoint: "./cmd/flame-runtime",
  },
  cli: {
    executable: "flame",
    module: join(root, "apps/cli"),
    entrypoint: ".",
  },
};

export async function stageProductDistribution(
  directory,
  { target, products, env },
) {
  const { GOOS: os, GOARCH: arch } = target;
  const buildEnv = { ...env, ...target };
  if (products.includes("runtime")) {
    await stageNode({ os, arch, output: directory, offline: true });
    run(
      process.execPath,
      [
        "plugins/scripts/build-packages.mjs",
        "--os",
        os,
        "--arch",
        arch,
        "--output",
        join(directory, "plugins"),
      ],
      root,
      { ...env, GOOS: "", GOARCH: "" },
    );
    run(
      "go",
      [
        "build",
        "-mod=readonly",
        "-trimpath",
        "-o",
        directory,
        "github.com/Tangerg/frame/cmd/frame-runner",
        "./cmd/flame-worktree-writer",
        "./cmd/flame-plugin-sandbox",
      ],
      runtimeModule,
      buildEnv,
    );
  }
  for (const product of products) {
    const { executable, module, entrypoint } = productExecutables[product];
    run(
      "go",
      [
        "build",
        "-mod=readonly",
        "-trimpath",
        "-o",
        join(directory, executable),
        entrypoint,
      ],
      module,
      buildEnv,
    );
  }
}
