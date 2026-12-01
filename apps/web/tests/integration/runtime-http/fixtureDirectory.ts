import { chmod, readdir, rm } from "node:fs/promises";
import { join } from "node:path";

export async function removeFixtureDirectory(root: string) {
  // Installed releases have read-only directories, including in private Runtime data.
  const entries = await readdir(root, { recursive: true, withFileTypes: true });
  await Promise.all(
    entries
      .filter((entry) => entry.isDirectory())
      .map((entry) => chmod(join(entry.parentPath, entry.name), 0o700)),
  );
  await rm(root, { recursive: true, force: true });
}
