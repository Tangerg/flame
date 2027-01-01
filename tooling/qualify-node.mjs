import { mkdtemp, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { workspaceGoEnvironment } from "./go-modules.mjs";
import { stageTestDistribution } from "./product-distribution.mjs";
import { root, run } from "./repository.mjs";

const directory = await mkdtemp(join(tmpdir(), "flame-node-distribution-"));
const env = { ...workspaceGoEnvironment(), GOWORK: "off" };
try {
  await stageTestDistribution(directory, env);
  run(
    "go",
    [
      "build",
      "-mod=readonly",
      "-trimpath",
      "-o",
      join(directory, "qualify"),
      "./nodequalification",
    ],
    join(root, "tooling"),
    env,
  );
  run(
    join(directory, "qualify"),
    ["--distribution", directory],
    directory,
    env,
  );
} finally {
  await rm(directory, { recursive: true, force: true });
}
