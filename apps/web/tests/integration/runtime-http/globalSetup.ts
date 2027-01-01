import { execFile } from "node:child_process";
import { mkdtemp } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { promisify } from "node:util";
import type { TestProject } from "vitest/node";
import { removeFixtureDirectory } from "./fixtureDirectory";

declare module "vitest" {
  export interface ProvidedContext {
    runtimeHttpDistribution: {
      root: string;
      runtime: string;
      cli: string;
      companions: { runner: string; writer: string; sandbox: string; node: string };
    };
  }
}

const execFileAsync = promisify(execFile);

export default async function prepareRuntimeHttp(project: TestProject) {
  // The runner's Unix control socket lives under this root and its absolute
  // path must fit sun_path (104 bytes on macOS); os.tmpdir() there is too long.
  const base = process.platform === "win32" ? tmpdir() : "/tmp";
  const environmentRoot = await mkdtemp(join(base, "flame-e2e-"));
  const reclaim = () => removeFixtureDirectory(environmentRoot);

  try {
    const { stdout } = await execFileAsync(process.execPath, [
      resolve(project.config.root, "../../tooling/product-distribution.mjs"),
      environmentRoot,
    ]);
    project.provide("runtimeHttpDistribution", {
      root: environmentRoot,
      ...JSON.parse(stdout),
    });
    return reclaim;
  } catch (failure) {
    try {
      await reclaim();
    } catch (cleanupFailure) {
      throw new AggregateError(
        [failure, cleanupFailure],
        "runtime HTTP fixture preparation failed",
      );
    }
    throw failure;
  }
}
