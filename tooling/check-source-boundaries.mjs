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

const authored = run(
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
      /\.(?:[cm]?[jt]sx?|css)$/.test(file) &&
      !/\.test\.[cm]?[jt]sx?$/.test(file) &&
      existsSync(resolve(root, file)),
  )
  .map((file) => resolve(root, file));
const sources = new Set(authored.filter((file) => !file.endsWith(".css")));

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

// The marks of the library's parts and the variables behind its styles are its own. Others use
// its components, tokens and theme, and a level knows the marks of its own level and below.
const texts = await Promise.all(
  authored.map(async (file) => [file, await readFile(file, "utf8")]),
);
const uiTexts = texts.filter(([file]) => file.startsWith(uiSource));
const otherTexts = texts.filter(([file]) => !file.startsWith(uiSource));

function names(text, pattern) {
  return new Set(
    Array.from(text.matchAll(pattern), (match) => match.slice(1).find(Boolean)),
  );
}
const givenMark =
  /(?<!\[)data-slot["']?\s*[=:]\s*(?:(["'`])[\w-]+\1|\{[^}]*\}|[^,\n]*)/g;
const givenMarks = (text) =>
  Array.from(text.matchAll(givenMark), ([given]) => [
    ...names(given.replace("data-slot", ""), /["'`]([\w-]+)["'`]/g),
  ]).flat();
const soughtMarks = (text) =>
  names(text, /\[data-slot[~|^$*]?=\\?["']?([\w-]+)/g);
const usedVariables = (text) =>
  names(
    text,
    /var\(\s*(--[a-z][\w-]*)|["'`](--[a-z][\w-]*)["'`]|(?:^|[\s;{])(--[a-z][\w-]*)\s*:/gm,
  );

const markLevels = new Map();
for (const [file, text] of uiTexts) {
  for (const mark of givenMarks(text)) {
    const level = Math.min(markLevels.get(mark) ?? Infinity, uiLevel(file));
    markLevels.set(mark, level);
  }
}
const joined = (files) => files.map(([, text]) => text).join("\n");
const definedVariables = names(
  joined(uiTexts),
  /(?<!var\(\s*)(?<![\w-])(--[a-z][\w-]*)/g,
);
// What the theme and the document's own styles declare is there for everyone.
const sharedVariables = names(
  joined(
    uiTexts.filter(
      ([file]) => file.endsWith(".css") && uiLevels[uiLevel(file)] === ".",
    ),
  ),
  /(?:@property\s+|^\s*)(--[a-z][\w-]*)/gm,
);
// Base UI measures these for its parts, and Pierre reads the last ones.
const foreignVariable =
  /^--(?:anchor|available|collapsible-panel|drawer-swipe|scroll-area|toast-swipe|diffs)-|^--transform-origin$/;

const crossings = [];
for (const [file, text] of uiTexts) {
  for (const mark of soughtMarks(text)) {
    if (!(markLevels.get(mark) <= uiLevel(file))) {
      crossings.push(`${relative(root, file)}: no part below sets ${mark}`);
    }
  }
  for (const variable of usedVariables(text)) {
    if (!definedVariables.has(variable) && !foreignVariable.test(variable)) {
      crossings.push(`${relative(root, file)}: nothing here sets ${variable}`);
    }
  }
}
for (const [file, text] of otherTexts) {
  for (const mark of [...soughtMarks(text), ...givenMarks(text)]) {
    if (markLevels.has(mark)) {
      crossings.push(`${relative(root, file)}: ${mark} is a mark of @flame/ui`);
    }
  }
  for (const variable of usedVariables(text)) {
    if (
      definedVariables.has(variable) &&
      !sharedVariables.has(variable) &&
      !foreignVariable.test(variable)
    ) {
      crossings.push(
        `${relative(root, file)}: ${variable} is private to @flame/ui`,
      );
    }
  }
}
if (crossings.length > 0) throw new Error(crossings.join("\n"));

console.log(
  `Checked module cycles, UI levels, the insides of @flame/ui and Web feature boundaries in ${authored.length} authored files.`,
);
