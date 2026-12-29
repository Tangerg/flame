import { createHash } from "node:crypto";
import { execFileSync } from "node:child_process";
import { createReadStream } from "node:fs";
import {
  access,
  lstat,
  mkdir,
  mkdtemp,
  readFile,
  realpath,
  rename,
  rm,
  writeFile,
} from "node:fs/promises";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { parseArgs } from "node:util";

const root = fileURLToPath(new URL("../", import.meta.url));
export const nodeReleasePath = "packages/local-runtime/node-release.json";
const cache = join(root, "out/node-artifacts");

async function fileDigest(path) {
  const digest = createHash("sha256");
  for await (const chunk of createReadStream(path)) {
    digest.update(chunk);
  }
  return digest.digest("hex");
}

async function exists(path) {
  try {
    await access(path);
    return true;
  } catch (error) {
    if (error.code === "ENOENT") return false;
    throw error;
  }
}

async function verifyNode(directory, target) {
  const executable = join(directory, target.executable);
  const info = await lstat(executable);
  if ((await realpath(executable)) !== executable) {
    throw new Error("Node deployment executable path is redirected");
  }
  if (!info.isFile() || (info.mode & 0o111) === 0) {
    throw new Error("Node deployment requires a regular executable file");
  }
  if ((await fileDigest(executable)) !== target.executableSha256) {
    throw new Error("Node deployment executable checksum mismatch");
  }
  return executable;
}

async function verifiedArchive({ version, target }, offline) {
  const archive = join(cache, target.archive);
  if (await exists(archive)) {
    if ((await fileDigest(archive)) === target.archiveSha256) return archive;
    if (offline) throw new Error("prepared Node artifact checksum mismatch");
  } else if (offline) {
    throw new Error(
      `missing prepared Node artifact ${target.archive}; run make setup`,
    );
  }
  await mkdir(cache, { recursive: true });
  const stage = await mkdtemp(join(cache, ".node-download-"));
  try {
    const response = await fetch(
      `https://nodejs.org/dist/v${version}/${target.archive}`,
      { redirect: "error", signal: AbortSignal.timeout(60_000) },
    );
    if (!response.ok || !response.body) {
      throw new Error(`Node artifact download failed (${response.status})`);
    }
    const temporary = join(stage, "archive");
    await writeFile(temporary, response.body);
    if ((await fileDigest(temporary)) !== target.archiveSha256) {
      throw new Error("downloaded Node artifact checksum mismatch");
    }
    await rename(temporary, archive);
    return archive;
  } finally {
    await rm(stage, { recursive: true, force: true });
  }
}

async function nodeRelease() {
  return JSON.parse(await readFile(join(root, nodeReleasePath), "utf8"));
}

async function selectNode({ os, arch, release }) {
  const { version, targets } = release ?? (await nodeRelease());
  const key = `${os}-${arch}`;
  const target = targets[key];
  if (!target) {
    throw new Error(`managed Node has no selected artifact for ${key}`);
  }
  return { version, key, target };
}

// Fresh distributions need the archive even if a development executable exists.
export async function prepareNodeArchive(host) {
  return verifiedArchive(await selectNode(host), false);
}

export async function stageDevelopmentNode({ os, arch }) {
  const release = await nodeRelease();
  return stageNode({
    os,
    arch,
    release,
    offline: true,
    output: join(root, "out/toolchains", `node-${release.version}`),
  });
}

export async function stageNode(options) {
  const { output, offline = false } = options;
  const node = await selectNode(options);
  const { key, target } = node;
  if (!output || resolve(output) !== output) {
    throw new Error("companion output must be absolute");
  }
  await mkdir(output, { recursive: true });
  const distribution = await realpath(output);
  const runtimes = join(distribution, "runtimes");
  for (const directory of [runtimes, join(runtimes, "node")]) {
    await mkdir(directory, { recursive: true });
    if ((await realpath(directory)) !== directory) {
      throw new Error("Node deployment directory is redirected");
    }
  }
  const destination = join(runtimes, "node", key);
  if (await exists(destination)) return verifyNode(destination, target);
  const archive = await verifiedArchive(node, offline);
  const stage = await mkdtemp(join(dirname(destination), ".node-stage-"));
  try {
    execFileSync("tar", [
      "-xzf",
      archive,
      "--no-same-owner",
      "--strip-components=1",
      "-C",
      stage,
    ]);
    await verifyNode(stage, target);
    try {
      await rename(stage, destination);
      return join(destination, target.executable);
    } catch (error) {
      if (error.code !== "EEXIST" && error.code !== "ENOTEMPTY") throw error;
      return verifyNode(destination, target);
    }
  } finally {
    await rm(stage, { recursive: true, force: true });
  }
}
if (import.meta.main) {
  const { values } = parseArgs({
    options: {
      os: { type: "string" },
      arch: { type: "string" },
      output: { type: "string" },
      offline: { type: "boolean" },
    },
  });
  await stageNode(values);
}
