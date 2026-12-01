import { chmod, readdir, rm } from "node:fs/promises";
import { join } from "node:path";

export async function reclaimFixtureDirectory(directory: string) {
  // Plugin distribution directories are sealed read-only before installation.
  const entries = await readdir(directory, { recursive: true, withFileTypes: true });
  await Promise.all(
    entries
      .filter((entry) => entry.isDirectory())
      .map((entry) => chmod(join(entry.parentPath, entry.name), 0o700)),
  );
  await rm(directory, { recursive: true, force: true });
}
