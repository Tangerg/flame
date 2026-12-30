import { existsSync } from "node:fs";
import { readFile } from "node:fs/promises";
import { dirname, isAbsolute, relative, resolve, sep } from "node:path";
import { rolldown } from "rolldown";
import { parseSync } from "rolldown/utils";
import { visitModuleRequests } from "@flame/plugin-build/imports";
import { STYLEX_CONDITIONS } from "../apps/web/stylex.vite.mjs";
import { workspaces } from "./npm-workspaces.mjs";
import { root, run } from "./repository.mjs";

const members = await workspaces();
const packages = new Set(members.map(({ name }) => name));
const uiPackage = resolve(root, "packages/ui/package.json");
const uiSource = resolve(root, "packages/ui/src") + sep;
const uiIndex = uiSource + "index.ts";
const primitives =
  /^(?:@base-ui\/|@base-ui-components\/|@floating-ui\/|react-aria-components(?:\/|$))/;

// Each folder of the library is a level, and its imports only point down.
const uiLevels = [".", "basic", "advanced"];
function uiLevel(id) {
  if (!id.startsWith(uiSource)) return undefined;
  const folder = dirname(id.slice(uiSource.length));
  const level = uiLevels.indexOf(folder);
  if (level < 0) throw new Error(`${relative(root, id)}: unknown UI level`);
  return level;
}

function checkControlDependency(filename, id) {
  if (!primitives.test(id) || filename === uiPackage) return;
  const level = uiLevel(filename);
  if (uiLevels[level] === "basic") return;
  const owner = level === undefined ? "@flame/ui" : "a basic component";
  throw new Error(`${relative(root, filename)}: use ${owner} instead of ${id}`);
}

for (const member of members) {
  for (const group of [
    "dependencies",
    "devDependencies",
    "peerDependencies",
    "optionalDependencies",
  ]) {
    for (const name of Object.keys(member[group] ?? {})) {
      checkControlDependency(resolve(member.directory, "package.json"), name);
    }
  }
}

const sources = new Set(
  run(
    "git",
    ["ls-files", "--cached", "--others", "--exclude-standard", "-z"],
    root,
    process.env,
    true,
  )
    .toString()
    .split("\0")
    .filter(
      (file) =>
        !/(?:^|\/)(?:package|test|tests|testdata|fixtures)\//.test(file) &&
        /\.[cm]?[jt]sx?$/.test(file) &&
        !/\.test\.[cm]?[jt]sx?$/.test(file) &&
        existsSync(resolve(root, file)),
    )
    .map((file) => resolve(root, file)),
);

// Turn each authored import into an edge before TypeScript erasure or tree shaking.
function importsOnly(filename, source) {
  const { program, errors } = parseSync(filename, source);
  if (errors.length) throw new Error(`${filename}: ${errors[0].message}`);
  const imports = new Set();
  visitModuleRequests(program, (id) => {
    if (id === undefined) return;
    checkControlDependency(filename, id);
    if (!id.endsWith("?raw")) imports.add(id);
  });
  return [...imports].map((id) => `import ${JSON.stringify(id)};`).join("\n");
}

const featureRoot = resolve(root, "apps/web/src/features") + sep;
function featurePath(id) {
  return id.startsWith(featureRoot)
    ? id.slice(featureRoot.length).split(sep, 2)
    : [];
}

const entry = "\0flame-source-graph";
const bundle = await rolldown({
  cwd: root,
  resolve: { conditionNames: STYLEX_CONDITIONS },
  input: entry,
  external(id, _importer, resolved) {
    if (id === entry) return false;
    if (resolved) return !sources.has(id);
    if (isAbsolute(id) || id.startsWith(".") || id.startsWith("@/")) {
      return false;
    }
    const name = id
      .split("/")
      .slice(0, id.startsWith("@") ? 2 : 1)
      .join("/");
    return !packages.has(name);
  },
  checks: { circularDependency: true },
  onLog(level, log, logDefault) {
    if (
      log.code === "CIRCULAR_DEPENDENCY" ||
      log.code === "UNRESOLVED_IMPORT"
    ) {
      throw new Error(log.message);
    }
    logDefault(level, log);
  },
  plugins: [
    {
      name: "flame-source-imports",
      resolveId(id) {
        if (id === entry) return entry;
      },
      moduleParsed({ id, importedIds }) {
        const level = id === uiIndex ? undefined : uiLevel(id);
        for (const dependency of importedIds) {
          if (uiLevel(dependency) > level) {
            throw new Error(
              `UI level above its own: ${relative(root, id)} -> ${relative(root, dependency)}`,
            );
          }
        }
        const [owner] = featurePath(id);
        if (!owner) return;
        for (const dependency of importedIds) {
          const [feature, area] = featurePath(dependency);
          if (feature && feature !== owner && area !== "public") {
            throw new Error(
              `private feature import: ${relative(root, id)} -> ${relative(root, dependency)}`,
            );
          }
        }
      },
      async load(id) {
        if (id === entry) {
          return (
            [...sources]
              .map((path) => `import ${JSON.stringify(path)};`)
              .join("\n") + "\nexport default true;"
          );
        }
        return {
          code: importsOnly(id, await readFile(id, "utf8")),
          moduleType: "js",
        };
      },
    },
  ],
});
try {
  await bundle.generate();
} finally {
  await bundle.close();
}
console.log(
  `Checked module cycles, UI levels and Web feature boundaries in ${sources.size} authored modules.`,
);
