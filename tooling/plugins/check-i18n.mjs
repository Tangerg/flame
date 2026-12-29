#!/usr/bin/env node
import { parseSync } from "rolldown/utils";
import { readFileSync, readdirSync, existsSync } from "node:fs";
import { join } from "node:path";
import { fileURLToPath } from "node:url";

const root =
  process.argv[2] ?? fileURLToPath(new URL("../../plugins/", import.meta.url));
const LOCALES = ["en", "zh", "zh-TW", "ja", "ko", "es", "fr", "de"];
const PLACEHOLDER_PATTERN = /\{\{(\w+)\}\}/g;
const PLURAL_SUFFIX = /_(zero|one|two|few|many|other)$/;
function syntax(file) {
  const result = parseSync(file, readFileSync(file, "utf8"), {
    lang: file.endsWith(".tsx") ? "tsx" : "ts",
  });
  if (result.errors.length) {
    throw new Error(`invalid component syntax: ${file}`, {
      cause: result.errors,
    });
  }
  return result.program;
}

function walk(node, visit) {
  if (node === null || typeof node !== "object") return;
  if (node.type) visit(node);
  for (const child of Object.values(node)) {
    if (child !== null && typeof child === "object") walk(child, visit);
  }
}

const pluralBase = (key) => {
  const m = PLURAL_SUFFIX.exec(key);
  return m ? key.slice(0, -m[0].length) : null;
};
const pluralForms = (locale) =>
  new Intl.PluralRules(locale).resolvedOptions().pluralCategories;
const placeholders = (value) =>
  [...value.matchAll(PLACEHOLDER_PATTERN)]
    .map((m) => m[1])
    .sort()
    .join(",");

const failures = [];

function entries(file, label) {
  const map = new Map();
  walk(syntax(file), (node) => {
    if (
      node.type !== "Property" ||
      node.value.type !== "Literal" ||
      typeof node.value.value !== "string"
    ) {
      return;
    }
    const key = node.key.name ?? node.key.value;
    if (map.has(key)) failures.push(`${label}: "${key}" declared twice`);
    map.set(key, node.value.value);
  });
  return map;
}

const plugins = readdirSync(root, { withFileTypes: true })
  .filter(
    (d) =>
      d.isDirectory() &&
      existsSync(join(root, d.name, "component", "locales", "en.ts")),
  )
  .map((d) => d.name)
  .sort();

const catalogs = plugins.map((name) => [
  name,
  join(root, name, "component", "locales"),
]);
if (!process.argv[2]) {
  for (const [name, path] of [
    ["common", "locales"],
    ["recorded-result", "recorded-result/locales"],
  ]) {
    catalogs.push([
      name,
      fileURLToPath(
        new URL(`../../sdk/typescript/component/src/${path}/`, import.meta.url),
      ),
    ]);
  }
}
for (const [plugin, dir] of catalogs) {
  const present = readdirSync(dir)
    .filter((n) => n.endsWith(".ts"))
    .map((n) => n.replace(/\.ts$/, ""));
  for (const loc of LOCALES) {
    if (!present.includes(loc)) {
      failures.push(`${plugin}: missing locale ${loc}.ts`);
    }
  }
  for (const loc of present) {
    if (!LOCALES.includes(loc)) {
      failures.push(`${plugin}: unexpected locale ${loc}.ts`);
    }
  }

  const en = entries(join(dir, "en.ts"), `${plugin}/en`);
  const enKeys = new Set(en.keys());
  const enFamilies = new Set();
  for (const k of enKeys) {
    const base = pluralBase(k);
    if (base !== null) enFamilies.add(base);
  }

  for (const loc of LOCALES) {
    if (loc === "en" || !existsSync(join(dir, `${loc}.ts`))) continue;
    const cat = entries(join(dir, `${loc}.ts`), `${plugin}/${loc}`);
    const catKeys = new Set(cat.keys());
    const need = pluralForms(loc);

    for (const k of catKeys) {
      if (enKeys.has(k)) continue;
      const base = pluralBase(k);
      if (base !== null && enFamilies.has(base)) continue;
      failures.push(`${plugin}/${loc}: "${k}" is not in en`);
    }
    for (const k of enKeys) {
      if (pluralBase(k) !== null) continue;
      if (!catKeys.has(k)) failures.push(`${plugin}/${loc}: missing "${k}"`);
    }
    for (const base of enFamilies) {
      for (const form of need) {
        if (!catKeys.has(`${base}_${form}`)) {
          failures.push(`${plugin}/${loc}: missing plural "${base}_${form}"`);
        }
      }
    }

    for (const [k, v] of cat) {
      const base = pluralBase(k);
      const enVal =
        en.get(k) ?? (base !== null ? en.get(`${base}_other`) : undefined);
      if (enVal === undefined) continue;
      if (placeholders(v) !== placeholders(enVal)) {
        failures.push(`${plugin}/${loc}: "${k}" placeholders differ from en`);
      }
    }
  }
}

const languages = LOCALES.slice(1).sort().join();
const inEveryLanguage = (texts) =>
  Object.keys(texts).sort().join() === languages;

// A title without translations is a name that no language changes.
function checkLabel(label, { title, localizedTitles, localizedDescriptions }) {
  if (!title) failures.push(`${label}: no title`);
  if (localizedTitles && !inEveryLanguage(localizedTitles)) {
    failures.push(`${label}: "${title}" is not in every language`);
  }
  if (localizedDescriptions && !inEveryLanguage(localizedDescriptions)) {
    failures.push(`${label}: the description is not in every language`);
  }
}

let declarations = 0;
for (const { name } of readdirSync(root, { withFileTypes: true })) {
  const file = join(
    root,
    name,
    "package/io.github.tangerg.flame/declaration.json",
  );
  if (!existsSync(file)) continue;
  declarations++;
  const declaration = JSON.parse(readFileSync(file, "utf8"));
  const described = [[name, declaration]].concat(
    (declaration.inputs ?? []).map((input) => [`${name}/${input.id}`, input]),
  );
  for (const [label, item] of described) {
    checkLabel(label, item);
    if (!item.localizedDescriptions) {
      failures.push(`${label}: no description in other languages`);
    }
  }
  for (const component of declaration.components ?? []) {
    checkLabel(`${name}/${component.id}`, component);
  }
}

if (failures.length) {
  console.error(
    "check-i18n: plugin catalog problems\n" +
      failures.map((f) => `  - ${f}`).join("\n"),
  );
  process.exit(1);
}
console.log(
  `check-i18n: ${catalogs.length} component catalog(s) and ${declarations} declaration(s) complete across ${LOCALES.length} locales`,
);
