import { existsSync } from "node:fs";
import { join, relative } from "node:path";
import { root, run } from "./repository.mjs";
import { goWorkspaceMembers } from "./go-modules.mjs";

const members = goWorkspaceMembers();
if (existsSync(join(root, "go.mod")) || existsSync(join(root, "go.sum")))
  throw new Error(
    "the repository root coordinates workspaces and must not own a Go module",
  );
const registered = new Set(
  members.map(({ directory }) => relative(root, directory) + "/go.mod"),
);
const manifests = run(
  "git",
  ["ls-files", "--cached", "--others", "--exclude-standard", "-z"],
  root,
  process.env,
  true,
)
  .toString()
  .split("\0")
  .filter((path) => path.endsWith("/go.mod") && existsSync(join(root, path)));
if (
  registered.size !== members.length ||
  new Set(manifests).size !== registered.size ||
  manifests.some((path) => !registered.has(path))
)
  throw new Error(
    "go.work must enumerate every maintained Go module exactly once",
  );
const sdk = "packages/go-sdk";
const local = "packages/local-runtime";
const allowedModules = new Map([
  [sdk, []],
  [local, []],
  ["plugins", [sdk]],
  ["examples/plugins/reviews/backend", [sdk]],
  ["runtime", [sdk, local]],
  ["apps/cli", [sdk, local]],
  ["apps/desktop", [sdk, local]],
  ["tooling", [sdk, local, "runtime"]],
]);
const directories = new Map(
  members.map(({ directory, manifest }) => [
    manifest.Module.Path,
    relative(root, directory),
  ]),
);
for (const { directory, manifest } of members) {
  if (manifest.Replace?.length)
    throw new Error(`${directory} uses a local dependency replacement`);
  const owner = relative(root, directory);
  const allowed = allowedModules.get(owner);
  if (!allowed)
    throw new Error(`declare the workspace dependency boundary for ${owner}`);
  for (const { Path } of manifest.Require ?? []) {
    const target = directories.get(Path);
    if (target && !allowed.includes(target))
      throw new Error(
        `workspace dependency crosses a module boundary: ${owner} -> ${target}`,
      );
  }
}

const coreOwners = ["runtime", "apps/cli"];
const allowedInternal = {
  domain: ["domain"],
  application: ["application", "domain"],
};
const imports = run(
  "go",
  [
    "list",
    "-f",
    '{{.Module.Path}} {{.ImportPath}} {{join .Imports " "}}',
    ...coreOwners.flatMap((owner) =>
      Object.keys(allowedInternal).map(
        (ring) => `./${owner}/internal/${ring}/...`,
      ),
    ),
  ],
  root,
  { ...process.env, GOWORK: join(root, "go.work") },
  true,
)
  .toString()
  .trim()
  .split("\n");

const wire =
  members.find(({ directory }) => relative(root, directory) === sdk).manifest
    .Module.Path + "/protocol";
for (const row of imports) {
  const [owner, source, ...dependencies] = row.split(" ");
  const internal = owner + "/internal/";
  const ring = source.slice(internal.length).split("/")[0];
  const runtime = directories.get(owner) === "runtime";
  for (const target of dependencies) {
    if (target === owner || target.startsWith(owner + "/")) {
      const destination =
        target.startsWith(internal) &&
        target.slice(internal.length).split("/")[0];
      const runtimeMechanism =
        runtime &&
        ring === "application" &&
        ["completion", "keylock", "telemetry"].includes(destination);
      if (!allowedInternal[ring].includes(destination) && !runtimeMechanism)
        throw new Error(
          `core dependency points outward: ${source} -> ${target}`,
        );
    }
    if (runtime && (target === wire || target.startsWith(wire + "/")))
      throw new Error(
        `Runtime core imports delivery protocol: ${source} -> ${target}`,
      );
  }
}
console.log(
  `Checked ${members.length} Go module boundaries and inward imports in ${imports.length} core packages.`,
);
