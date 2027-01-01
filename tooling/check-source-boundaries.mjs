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

// A plugin would get a copy of its own of what the app provides here, and nothing would fill it.
const hostEntry = "@flame/component-sdk/host";
const appSource = resolve(root, "apps/web/src/app") + sep;
function checkHostEntry(filename, id) {
  if (id !== hostEntry || filename.startsWith(appSource)) return;
  throw new Error(`${relative(root, filename)}: ${id} is for the app`);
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
    checkHostEntry(filename, id);
    checkAdapter(filename, id);
    if (!id.endsWith("?raw")) imports.add(id);
  });
  return [...imports].map((id) => `import ${JSON.stringify(id)};`).join("\n");
}

const webSource = resolve(root, "apps/web/src") + sep;
const featureRoot = webSource + "features" + sep;
function featurePath(id) {
  return id.startsWith(featureRoot)
    ? id.slice(featureRoot.length).split(sep, 2)
    : [];
}

// The folders of the app that stand between an outside library and everyone else.
const adapters = [
  [/^(?:@pierre\/|shiki(?:\/|$))/, "lib"],
  [/^@wailsio\//, "platform"],
  [/^(?:lexical$|@lexical\/)/, "features/composer"],
];
function checkAdapter(filename, id) {
  if (!filename.startsWith(webSource)) return;
  const folder = adapters.find(([library]) => library.test(id))?.[1];
  if (!folder || filename.startsWith(resolve(webSource, folder) + sep)) return;
  throw new Error(`${relative(root, filename)}: only ${folder} knows ${id}`);
}

// The folders of the app from the lowest up. Those of one level know nothing of each other.
const webLevels = [
  ["foundation", "styles"],
  ["lib"],
  ["ui", "platform"],
  ["extensions"],
  ["features"],
  ["pages"],
  ["app"],
];
function webPlace(id) {
  if (!id.startsWith(webSource)) return undefined;
  const [folder, file] = id.slice(webSource.length).split(sep, 2);
  // The files beside the folders start the app.
  if (file === undefined) return { folder: ".", level: webLevels.length };
  const level = webLevels.findIndex((folders) => folders.includes(folder));
  if (level < 0) throw new Error(`${relative(root, id)}: unknown Web level`);
  return { folder, level };
}

// Inside a feature, what draws is above what decides, and so are the files that put it together.
const featureLevels = {
  domain: 0,
  application: 1,
  presentation: 2,
  adapters: 2,
};
const drawing = 3;
const graph = new Map();
const reached = new Map();
function featureLevel(id) {
  if (!id.startsWith(featureRoot)) return -1;
  if (reached.has(id)) return reached.get(id);
  const [feature, ...folders] = id
    .slice(featureRoot.length)
    .split(sep)
    .slice(0, -1);
  const folder = folders.find(
    (name) => name === "public" || name in featureLevels,
  );
  let level = featureLevels[folder] ?? drawing;
  if (folder === "public") {
    const imports = graph.get(id) ?? [];
    const levels = imports.map((next) => {
      const below = featureLevel(next);
      return below === drawing || featurePath(next)[0] === feature ? below : -1;
    });
    level =
      id.endsWith(".tsx") && imports.includes(uiIndex)
        ? drawing
        : Math.max(-1, ...levels);
  }
  reached.set(id, level);
  return level;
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
        graph.set(id, importedIds);
        const level = id === uiIndex ? undefined : uiLevel(id);
        for (const dependency of importedIds) {
          if (uiLevel(dependency) > level) {
            throw new Error(
              `UI level above its own: ${relative(root, id)} -> ${relative(root, dependency)}`,
            );
          }
        }
        const place = webPlace(id);
        for (const dependency of place ? importedIds : []) {
          const other = webPlace(dependency);
          if (!other || other.folder === place.folder) continue;
          if (other.level >= place.level) {
            throw new Error(
              `Web level not below its own: ${relative(root, id)} -> ${relative(root, dependency)}`,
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

for (const [id, imports] of graph) {
  const level = featureLevel(id);
  if (level < 0 || level === drawing) continue;
  const [owner, area] = featurePath(id);
  if (area === "public") continue;
  for (const dependency of imports) {
    const other = featureLevel(dependency);
    const isOwn = featurePath(dependency)[0] === owner;
    if (other === drawing || (isOwn && other > level)) {
      throw new Error(
        `feature level above its own: ${relative(root, id)} -> ${relative(root, dependency)}`,
      );
    }
  }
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
// Every other `data-` attribute is a mark by its name, which a Markdown tree writes as `dataName`.
const attributeRead =
  /\[(data-(?!slot\b)[\w-]+)|\b(?:get|has)Attribute\(\s*["'`](data-(?!slot\b)[\w-]+)/g;
// Base UI and the Markdown parser set these.
const foreignAttribute = /^data-(?:disabled|footnotes|footnote-ref)$/;
const soughtAttributes = (text) =>
  [...names(text, attributeRead)].filter(
    (name) => !foreignAttribute.test(name),
  );
const givenAttributes = (text) =>
  Array.from(
    names(
      text.replace(attributeRead, ""),
      /(?<![\w-])(data-(?!slot\b)[a-z][\w-]*)|\b(data[A-Z]\w*)/g,
    ),
    (name) => name.replace(/[A-Z]/g, (letter) => `-${letter.toLowerCase()}`),
  );
const usedVariables = (text) =>
  names(
    text,
    /var\(\s*(--[a-z][\w-]*)|["'`](--[a-z][\w-]*)["'`]|(?:^|[\s;{])(--[a-z][\w-]*)\s*:/gm,
  );

const mentionedVariables = (text) => names(text, /(?<![\w-])(--[a-z][\w-]*)/g);
const readVariables = (text) => names(text, /var\(\s*(--[a-z][\w-]*)/g);
const setVariables = (text) =>
  names(
    text,
    /["'`](--[a-z][\w-]*)["'`]\]?\s*:|setProperty\(\s*["'`](--[a-z][\w-]*)/g,
  );

// A component is the files of its name, and a module that no other component uses is a part of it.
const users = new Map();
for (const [id, imports] of graph) {
  if (id === entry) continue;
  for (const dependency of imports) {
    if (!users.has(dependency)) users.set(dependency, new Set());
    users.get(dependency).add(id);
  }
}
const components = new Map();
function componentOf(file) {
  const known = components.get(file);
  if (known) return known;
  const name = file.replace(/(?:\.(?:styles|stylex))?\.(?:tsx?|css)$/, "");
  const [only, ...others] = new Set(
    Array.from(users.get(file) ?? [], componentOf),
  );
  const isPart = only && others.length === 0 && !existsSync(`${name}.tsx`);
  const component = isPart ? only : name;
  components.set(file, component);
  return component;
}

const markLevels = new Map();
for (const [file, text] of uiTexts) {
  for (const mark of givenMarks(text)) {
    const level = Math.min(markLevels.get(mark) ?? Infinity, uiLevel(file));
    markLevels.set(mark, level);
  }
}
const attributeLevels = new Map();
for (const [file, text] of uiTexts) {
  for (const name of givenAttributes(text)) {
    const level = Math.min(
      attributeLevels.get(name) ?? Infinity,
      uiLevel(file),
    );
    attributeLevels.set(name, level);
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
// Base UI gives these to its parts, which only the basic level is made of.
const primitiveVariable =
  /^--(?:anchor|available|collapsible-panel|drawer-swipe|scroll-area|toast-swipe)-|^--transform-origin$/;
const primitiveState =
  /\bdata-(?:popup-open|panel-open|highlighted|hovering|scrolling|anchor-hidden|(?:starting|ending)-style|has-overflow-[xy]|overflow-[xy]-(?:start|end))\b/g;
// Pierre reads these.
const foreignVariable = (name) =>
  primitiveVariable.test(name) || name.startsWith("--diffs-");

// Files that start with the same word are one family. What families share is declared in a
// `.stylex.ts` file, which TypeScript follows to every use.
const family = (file) => relative(root, file).replace(/[-.][^/]*$/, "");
const variableFamilies = new Map();

const crossings = [];
for (const [file, text] of texts) {
  if (uiLevels[uiLevel(file)] === "basic") continue;
  if (file === import.meta.filename) continue;
  const primitive = [
    ...[...mentionedVariables(text)].filter((name) =>
      primitiveVariable.test(name),
    ),
    ...(text.match(primitiveState) ?? []),
  ];
  for (const name of primitive) {
    crossings.push(
      `${relative(root, file)}: ${name} is for the basic level of @flame/ui`,
    );
  }
}
for (const [file, text] of uiTexts) {
  for (const mark of soughtMarks(text)) {
    if (!(markLevels.get(mark) <= uiLevel(file))) {
      crossings.push(`${relative(root, file)}: no part below sets ${mark}`);
    }
  }
  for (const name of soughtAttributes(text)) {
    // The files at the root define what every level and its callers may set.
    if (uiLevel(file) > 0 && attributeLevels.get(name) > uiLevel(file)) {
      crossings.push(
        `${relative(root, file)}: only a level above sets ${name}`,
      );
    }
  }
  for (const variable of usedVariables(text)) {
    if (!definedVariables.has(variable) && !foreignVariable(variable)) {
      crossings.push(`${relative(root, file)}: nothing here sets ${variable}`);
    }
  }
  if (file.endsWith(".stylex.ts")) continue;
  for (const variable of mentionedVariables(text)) {
    if (sharedVariables.has(variable) || foreignVariable(variable)) continue;
    const families = variableFamilies.get(variable) ?? new Set();
    variableFamilies.set(variable, families.add(family(file)));
  }
}
for (const [variable, families] of variableFamilies) {
  if (families.size > 1) {
    crossings.push(`${variable} is shared by ${[...families].join(" and ")}`);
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
      !foreignVariable(variable)
    ) {
      crossings.push(
        `${relative(root, file)}: ${variable} is private to @flame/ui`,
      );
    }
  }
}

const productScript = /^(?:apps\/web\/src|plugins|sdk)\/.*[jt]sx?$/;
const productTexts = otherTexts.filter(([file]) =>
  productScript.test(relative(root, file)),
);

// A component is placed with a class. Merging the styles of a caller into its own would open
// what it is made of to everyone.
for (const [file, text] of [...uiTexts, ...productTexts]) {
  if (file.endsWith(".tsx") && /\bStyleX(?:Styles|Array)\b/.test(text)) {
    crossings.push(
      `${relative(root, file)}: take a className in place of styles`,
    );
  }
}

// In the app and in plugins, the theme is read through its tokens, which only the preferences of
// the reader look behind. Any other variable belongs to the files that set it.
const settingFamilies = new Map();
for (const [file, text] of productTexts) {
  for (const name of setVariables(text)) {
    const families = settingFamilies.get(name) ?? new Set();
    settingFamilies.set(name, families.add(family(file)));
  }
}
for (const [file, text] of productTexts) {
  const path = relative(root, file);
  if (path.startsWith("apps/web/src/features/theme/")) continue;
  if (path.endsWith(".stylex.ts")) continue;
  for (const name of readVariables(text)) {
    const owners = settingFamilies.get(name);
    if (sharedVariables.has(name)) {
      crossings.push(`${path}: read ${name} through the tokens of @flame/ui`);
    } else if (owners && !owners.has(family(file)) && !foreignVariable(name)) {
      crossings.push(`${path}: ${name} belongs to ${[...owners].join(", ")}`);
    }
  }
}

// Who sets a mark also answers for it, with a function for what others ask about the page. In the
// library a style can wait for it by a constant or a marker of the owner's `.stylex.ts`. Only style
// sheets, which set the type of whole texts, name the marks of other components.
const setters = new Map();
for (const [file, text] of uiTexts) {
  for (const name of [...givenMarks(text), ...givenAttributes(text)]) {
    if (!setters.has(name)) setters.set(name, new Set());
    setters.get(name).add(componentOf(file));
  }
}
const publicAttributes = new Set(
  uiTexts
    .filter(([file]) => uiLevels[uiLevel(file)] === ".")
    .flatMap(([, text]) => [
      ...soughtAttributes(text),
      ...givenAttributes(text),
    ]),
);
for (const [file, text] of uiTexts) {
  if (file.endsWith(".css") || uiLevels[uiLevel(file)] === ".") continue;
  for (const name of [...soughtMarks(text), ...soughtAttributes(text)]) {
    const owners = setters.get(name);
    if (!owners || owners.has(componentOf(file))) continue;
    if (!publicAttributes.has(name)) {
      crossings.push(
        `${relative(root, file)}: ask the component that sets ${name}`,
      );
    }
  }
}

// Only `lib/highlight` knows what Pierre draws.
const exportedMark =
  /^export const (\w+)[^=\n]*=\s*(["'`])(?:(?!\2).)*\bdata-[a-z]/gm;
for (const [file, text] of productTexts) {
  const path = relative(root, file);
  if (path.startsWith("apps/web/src/lib/highlight/")) continue;
  const given = new Set(givenAttributes(text));
  for (const name of soughtAttributes(text)) {
    if (!given.has(name) && attributeLevels.get(name) !== 0) {
      crossings.push(`${path}: ask the file that sets ${name}`);
    }
  }
}
for (const [file, text] of [...uiTexts, ...productTexts]) {
  for (const name of names(text, exportedMark)) {
    crossings.push(
      `${relative(root, file)}: ${name} gives away a mark, not an answer`,
    );
  }
}
if (crossings.length > 0) throw new Error(crossings.join("\n"));

console.log(
  `Checked module cycles, the levels of the Web app and of @flame/ui, and what each keeps to itself in ${authored.length} authored files.`,
);
