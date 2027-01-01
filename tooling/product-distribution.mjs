import { join } from "node:path";
import { hostTarget, workspaceGoEnvironment } from "./go-modules.mjs";
import { stageRuntimeCompanions } from "./runtime-companions.mjs";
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
  const files = {};
  if (products.includes("runtime")) {
    files.companions = await stageRuntimeCompanions(directory, buildEnv);
    run(
      process.execPath,
      [
        "tooling/plugins/build-packages.mjs",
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
    files[product] = executable;
  }
  return files;
}

/** Exercise the paired binaries outside workspace substitution. */
export function stageTestDistribution(directory, env) {
  return stageProductDistribution(directory, {
    target: hostTarget(env),
    products: ["runtime", "cli"],
    env,
  });
}

if (import.meta.main) {
  const files = await stageTestDistribution(process.argv[2], {
    ...workspaceGoEnvironment(),
    GOWORK: "off",
  });
  console.log(JSON.stringify(files));
}
