import { lstat, mkdir, mkdtemp, rename, rm } from "node:fs/promises";
import { dirname, extname, join } from "node:path";

async function existingDirectory(destination) {
  try {
    if (!(await lstat(destination)).isDirectory()) {
      throw new Error(`replacement requires a directory at ${destination}`);
    }
    return true;
  } catch (error) {
    if (error.code === "ENOENT") return false;
    throw error;
  }
}

export async function publishDirectory(
  destination,
  { prepare, admitReplacement = existingDirectory },
) {
  const parent = dirname(destination);
  await mkdir(parent, { recursive: true });
  const staging = await mkdtemp(join(parent, ".flame-directory-"));
  let retainPrevious = false;
  try {
    const candidate = join(staging, `candidate${extname(destination)}`);
    await prepare(candidate);
    if (!(await lstat(candidate)).isDirectory()) {
      throw new Error(
        `prepared publication requires a directory at ${candidate}`,
      );
    }
    const previous = (await admitReplacement(destination))
      ? join(staging, "previous")
      : undefined;
    if (previous) await rename(destination, previous);
    try {
      await rename(candidate, destination);
    } catch (error) {
      if (previous) {
        try {
          await rename(previous, destination);
        } catch (restoreError) {
          retainPrevious = true;
          throw new AggregateError(
            [error, restoreError],
            `previous publication retained at ${previous}`,
          );
        }
      }
      throw error;
    }
  } finally {
    if (!retainPrevious) await rm(staging, { recursive: true, force: true });
  }
}
