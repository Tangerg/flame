import { mkdir, readFile, readdir, symlink } from "node:fs/promises";
import { existsSync } from "node:fs";
import { dirname, join, relative } from "node:path";
import { root, run } from "./repository.mjs";

const json = async (path) => JSON.parse(await readFile(path, "utf8"));
export async function workspaces(repository = root) {
  const manifest = await json(join(repository, "package.json"));
  return Promise.all(
    manifest.workspaces.map(async (directory) => ({
      directory: join(repository, directory),
      ...(await json(join(repository, directory, "package.json"))),
    })),
  );
}
export function dependencyOrder(packages) {
  const byName = new Map(
    packages.map((workspace) => [workspace.name, workspace]),
  );
  const result = [];
  const visiting = new Set();
  const seen = new Set();
  const add = (workspace) => {
    if (seen.has(workspace.name)) return;
    if (visiting.has(workspace.name)) {
      throw new Error(`workspace dependency cycle: ${workspace.name}`);
    }
    visiting.add(workspace.name);
    for (const name of new Set([
      ...Object.keys(workspace.dependencies ?? {}),
      ...Object.keys(workspace.peerDependencies ?? {}),
      ...(workspace.flame?.buildDependencies ?? []),
    ])) {
      if (byName.has(name)) add(byName.get(name));
    }
    visiting.delete(workspace.name);
    seen.add(workspace.name);
    result.push(workspace);
  };
  packages.forEach(add);
  return result;
}
// A library whose exports resolve into its own build output must be built
// before any consumer type-checks or bundles against it.
const exportsBuildOutput = (workspace) =>
  workspace.scripts?.build !== undefined &&
  JSON.stringify(workspace.exports ?? {}).includes('"./dist/');
export async function buildShared(repository = root) {
  for (const workspace of dependencyOrder(await workspaces(repository))) {
    if (exportsBuildOutput(workspace)) {
      run("npm", ["run", "build"], workspace.directory);
    }
  }
}

export async function linkDependencies(repository, packages) {
  packages ??= await workspaces(repository);
  const workspaceNames = new Set(packages.map((pkg) => pkg.name.split("/")[0]));
  const members = [
    "",
    ...packages.map((p) => relative(repository, p.directory)),
  ];
  for (const member of members) {
    const installed = join(root, member, "node_modules");
    if (!existsSync(installed)) continue;
    const destination = join(repository, member, "node_modules");
    await mkdir(destination, { recursive: true });
    for (const entry of await readdir(installed, { withFileTypes: true })) {
      if (workspaceNames.has(entry.name)) continue;
      await symlink(join(installed, entry.name), join(destination, entry.name));
    }
  }
  for (const p of packages) {
    const destination = join(repository, "node_modules", p.name);
    await mkdir(dirname(destination), { recursive: true });
    await symlink(p.directory, destination);
  }
}
