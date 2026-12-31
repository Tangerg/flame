import { existsSync } from "node:fs";
import { join, relative } from "node:path";
import { root, run } from "./repository.mjs";
import { goWorkspaceMembers } from "./go-modules.mjs";

const members = goWorkspaceMembers();
if (existsSync(join(root, "go.mod")) || existsSync(join(root, "go.sum"))) {
  throw new Error(
    "the repository root coordinates workspaces and must not own a Go module",
  );
}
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
) {
  throw new Error(
    "go.work must enumerate every maintained Go module exactly once",
  );
}
const sdk = "sdk/go";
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
  const owner = relative(root, directory);
  // In-repo modules build from this checkout; nothing else is replaced.
  const required = new Set(
    (manifest.Require ?? [])
      .map(({ Path }) => Path)
      .filter((path) => directories.has(path)),
  );
  const replaced = new Set();
  for (const { Old, New } of manifest.Replace ?? []) {
    const target = directories.get(Old.Path);
    if (
      !target ||
      Old.Version ||
      New.Version ||
      join(root, owner, New.Path) !== join(root, target)
    ) {
      throw new Error(
        `${owner} replaces ${Old.Path} with something other than its checkout directory`,
      );
    }
    replaced.add(Old.Path);
  }
  for (const path of required) {
    if (!replaced.has(path)) {
      throw new Error(
        `${owner} must replace ${path} with its checkout directory`,
      );
    }
  }
  const allowed = allowedModules.get(owner);
  if (!allowed) {
    throw new Error(`declare the workspace dependency boundary for ${owner}`);
  }
  for (const { Path } of manifest.Require ?? []) {
    const target = directories.get(Path);
    if (target && !allowed.includes(target)) {
      throw new Error(
        `workspace dependency crosses a module boundary: ${owner} -> ${target}`,
      );
    }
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

// What the terminal's screens are built from may use Oolong, and nothing of Flame
// but the parts listed here.
const terminalParts = { reading: [], control: ["reading"] };
const parts = run(
  "go",
  [
    "list",
    "-f",
    '{{.ImportPath}} {{join .Imports " "}}',
    ...Object.keys(terminalParts).map(
      (part) => `./apps/cli/internal/delivery/${part}/...`,
    ),
  ],
  root,
  { ...process.env, GOWORK: join(root, "go.work") },
  true,
)
  .toString()
  .trim()
  .split("\n");
for (const row of parts) {
  const [source, ...dependencies] = row.split(" ");
  const [delivery, part] = source.split(/(?<=\/internal\/delivery\/)/);
  const allowed = [part, ...terminalParts[part]].map((name) => delivery + name);
  for (const target of dependencies) {
    if (
      [...directories.keys()].some((path) => target.startsWith(path + "/")) &&
      !allowed.includes(target)
    ) {
      throw new Error(`terminal part points outward: ${source} -> ${target}`);
    }
  }
}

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
        ["completion", "dependency", "keylock", "telemetry"].includes(
          destination,
        );
      if (!allowedInternal[ring].includes(destination) && !runtimeMechanism) {
        throw new Error(
          `core dependency points outward: ${source} -> ${target}`,
        );
      }
    }
    if (runtime && (target === wire || target.startsWith(wire + "/"))) {
      throw new Error(
        `Runtime core imports delivery protocol: ${source} -> ${target}`,
      );
    }
  }
}
console.log(
  `Checked ${members.length} Go module boundaries and inward imports in ${imports.length} core packages and ${parts.length} terminal parts.`,
);
