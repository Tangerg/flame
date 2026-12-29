import { createHash, hash } from "node:crypto";
import { lstat, open, readFile, realpath } from "node:fs/promises";
import { join } from "node:path";

interface OfficeManifest {
  version: string;
  source: { version: string };
  engine: { executable: string; programDirectory: string };
  files: Record<string, string>;
}

const chunkBytes = 512 * 1024;

async function fileDigest(
  path: string,
  algorithm: "sha256" | "sha512",
  buffer: Uint8Array,
  signal?: AbortSignal,
): Promise<Buffer> {
  await using file = await open(path);
  const digest = createHash(algorithm);
  for (;;) {
    signal?.throwIfAborted();
    const { bytesRead } = await file.read(buffer);
    if (bytesRead === 0) return digest.digest();
    digest.update(buffer.subarray(0, bytesRead));
  }
}

/** Checks the archive against the integrity value published by npm. */
export async function validOfficeArchive(path: string, integrity: string) {
  const digest = await fileDigest(path, "sha512", new Uint8Array(chunkBytes));
  return `sha512-${digest.toString("base64")}` === integrity;
}

/** Staging verifies the entire package. Each invocation verifies the worker. */
export async function verifyOfficePackage(
  directory: string,
  checksum: string,
  scope: "installation" | "worker",
  signal?: AbortSignal,
) {
  const path = join(directory, "prebuilds.json");
  if (
    (await realpath(directory)) !== directory ||
    !(await lstat(path)).isFile()
  ) {
    throw new Error("invalid Office installation layout");
  }
  const bytes = await readFile(path, { signal });
  if (hash("sha256", bytes) !== checksum) {
    throw new Error("Office release manifest checksum mismatch");
  }
  // Only the bytes authenticated above can name files and their expected digests.
  const { version, source, engine, files }: OfficeManifest = JSON.parse(
    bytes.toString("utf8"),
  );
  const program = join(directory, engine.programDirectory);
  if (
    (await realpath(program)) !== program ||
    !(await lstat(program)).isDirectory()
  ) {
    throw new Error("invalid Office program directory");
  }

  const buffer = new Uint8Array(chunkBytes);
  const names =
    scope === "installation" ? Object.keys(files) : [engine.executable];
  for (const name of names) {
    const file = join(directory, name);
    if ((await realpath(file)) !== file || !(await lstat(file)).isFile()) {
      throw new Error(`invalid Office installation file: ${name}`);
    }
    const digest = await fileDigest(file, "sha256", buffer, signal);
    if (digest.toString("hex") !== files[name]) {
      throw new Error(`Office installation checksum mismatch: ${name}`);
    }
  }
  return {
    executable: engine.executable,
    program,
    version: `LibreOfficeKit ${source.version} (@deepseek-ai/libreoffice-kit ${version})`,
  };
}
