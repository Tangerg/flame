import { mkdir, readFile } from "node:fs/promises";
import { join } from "node:path";
import { run } from "./repository.mjs";

export async function packConsumerDependency(directory, consumer) {
  const manifest = JSON.parse(
    await readFile(join(directory, "package.json"), "utf8"),
  );
  const archives = "artifacts/npm";
  const destination = join(consumer, archives);
  await mkdir(destination, { recursive: true });
  const report = JSON.parse(
    run(
      "npm",
      ["pack", "--ignore-scripts", "--json", "--pack-destination", destination],
      directory,
      process.env,
      true,
    ),
  )[manifest.name];
  if (report.files.some((file) => /\.test\.[cm]?[jt]sx?$/.test(file.path)))
    throw new Error(`${manifest.name} ships ordinary test source`);
  return {
    manifest,
    resolved: `file:./${archives}/${report.filename}`,
    integrity: report.integrity,
  };
}

export function createConsumerLock(rootLock, consumer, artifacts) {
  // npm ci caches tarballs without registry metadata. Seed the consumer from
  // the frozen root selections; npm prunes unused entries during installation.
  // Workspace links cannot escape into the independent consumer.
  const packages = Object.fromEntries(
    Object.entries(rootLock.packages).filter(
      ([name, entry]) => name.startsWith("node_modules/") && !entry.link,
    ),
  );
  for (const { manifest, resolved, integrity } of artifacts) {
    packages[`node_modules/${manifest.name}`] = {
      version: manifest.version,
      resolved,
      integrity,
      dependencies: manifest.dependencies,
      peerDependencies: manifest.peerDependencies,
    };
  }
  return {
    name: consumer.name,
    version: consumer.version,
    lockfileVersion: rootLock.lockfileVersion,
    requires: true,
    packages: { "": consumer, ...packages },
  };
}
