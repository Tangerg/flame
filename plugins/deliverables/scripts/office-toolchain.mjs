import { execFileSync } from "node:child_process";
import { constants } from "node:fs";
import {
  access,
  mkdir,
  mkdtemp,
  realpath,
  rename,
  rm,
  writeFile,
} from "node:fs/promises";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { parseArgs } from "node:util";
import {
  verifyOfficePackage,
  validOfficeArchive,
} from "../backend/office-package.ts";
import release from "../backend/office-release.json" with { type: "json" };

async function exists(path) {
  try {
    await access(path);
    return true;
  } catch (error) {
    if (error.code === "ENOENT") return false;
    throw error;
  }
}

async function prepareArchive(cache, arch, target, offline) {
  const name = `libreoffice-kit-darwin-${arch}`;
  const filename = `${name}-${release.version}.tgz`;
  const archive = join(cache, filename);
  if (await exists(archive)) {
    if (!(await validOfficeArchive(archive, target.integrity))) {
      throw new Error("prepared Office artifact checksum mismatch");
    }
    return archive;
  }
  if (offline) throw new Error(`missing prepared Office artifact: ${archive}`);
  await mkdir(cache, { recursive: true });
  const download = await mkdtemp(join(cache, ".office-download-"));
  try {
    const response = await fetch(
      `https://registry.npmjs.org/@deepseek-ai/${name}/-/${filename}`,
      { redirect: "error", signal: AbortSignal.timeout(120_000) },
    );
    if (!response.ok || !response.body) {
      throw new Error(`Office artifact download failed (${response.status})`);
    }
    const temporary = join(download, filename);
    await writeFile(temporary, response.body, { flag: "wx" });
    if (!(await validOfficeArchive(temporary, target.integrity))) {
      throw new Error("downloaded Office artifact checksum mismatch");
    }
    await rename(temporary, archive);
    return archive;
  } finally {
    await rm(download, { recursive: true, force: true });
  }
}

async function verify(directory, target) {
  const { executable } = await verifyOfficePackage(
    directory,
    target.manifestSha256,
    "installation",
  );
  await access(join(directory, executable), constants.X_OK);
  return executable;
}

/** Stages the selected macOS Office worker and returns its verified executable. */
export async function stageOffice({
  arch = process.arch,
  output,
  offline = false,
  cache = fileURLToPath(new URL("../out/office-artifacts", import.meta.url)),
}) {
  const target = release.targets[arch];
  if (!target) {
    throw new Error(`macOS Office has no selected artifact for ${arch}`);
  }
  if (!output || resolve(output) !== output) {
    throw new Error("Office output must be absolute");
  }
  await mkdir(output, { recursive: true });
  const destination = join(
    await realpath(output),
    `libreoffice-kit-${release.version}-darwin-${arch}`,
  );
  if (await exists(destination)) {
    return join(destination, await verify(destination, target));
  }
  const archive = await prepareArchive(cache, arch, target, offline);
  const stage = await mkdtemp(join(dirname(destination), ".office-stage-"));
  try {
    execFileSync("tar", [
      "-xzf",
      archive,
      "--no-same-owner",
      "--strip-components=1",
      "-C",
      stage,
    ]);
    const executable = await verify(stage, target);
    try {
      await rename(stage, destination);
    } catch (error) {
      if (error.code !== "EEXIST" && error.code !== "ENOTEMPTY") throw error;
      await verify(destination, target);
    }
    return join(destination, executable);
  } finally {
    await rm(stage, { recursive: true, force: true });
  }
}

if (import.meta.main) {
  const { values } = parseArgs({
    options: {
      arch: { type: "string" },
      output: { type: "string" },
      offline: { type: "boolean" },
    },
  });
  console.log(await stageOffice(values));
}
