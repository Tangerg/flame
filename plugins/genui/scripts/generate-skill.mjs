import { readFile, writeFile } from "node:fs/promises";
import { ExpressFormat, SkillGenerator } from "@a2ui/agent";
import {
  createCatalog,
  functions,
  trustedComponentApis as components,
} from "../contracts/catalog.ts";

const root = new URL("../package/skills/flame-genui/", import.meta.url);
const remaining = new Set(Object.values(components));
const remainingFunctions = new Set(functions);

function section(names, calls) {
  const entries = names.map((name) => components[name]);
  const selected = functions.filter((fn) => calls.includes(fn.name));
  for (const entry of entries) remaining.delete(entry);
  for (const fn of selected) remainingFunctions.delete(fn);
  return createCatalog(entries, selected);
}

function generate(catalog) {
  return new SkillGenerator(new ExpressFormat([catalog])).generateCatalogSkill({
    name: "flame-genui",
    description:
      "Use A2UI Express in an answer when an interactive form, adjustable comparison, chart or evidence view helps the user decide or act.",
    includeExamples: false,
  });
}

async function instructions(name) {
  return (
    await readFile(new URL(`./${name}.md`, import.meta.url), "utf8")
  ).trim();
}

const core = generate(
  section(
    [
      "column",
      "row",
      "text",
      "card",
      "button",
      "textField",
      "checkbox",
      "slider",
    ],
    [
      "required",
      "length",
      "numeric",
      "areComponentsValid",
      "formatNumber",
      "formatString",
    ],
  ),
);
core.content = `${await instructions("instructions")}\n\n${core.content}`;
await writeFile(new URL("SKILL.md", root), core.toMarkdown());

const pages = {
  forms: section(
    ["choicePicker", "dateTimeInput", "search", "switch", "buttonGroup"],
    ["dateEquals", "dateIsBefore", "dateIsBeforeOrEqual", "email", "regex"],
  ),
  data: section(
    ["dataTable", "barChart", "lineChart", "sparkline", "evidence"],
    ["formatCurrency", "formatDate"],
  ),
  layout: section(
    [
      "grid",
      "list",
      "tabs",
      "dialog",
      "divider",
      "disclosure",
      "icon",
      "image",
      "banner",
      "badge",
    ],
    ["@index", "pluralize"],
  ),
  calculations: createCatalog([...remaining], [...remainingFunctions]),
};
for (const [name, catalog] of Object.entries(pages)) {
  const page = generate(catalog);
  await writeFile(
    new URL(`references/${name}.md`, root),
    `${await instructions(name)}\n\n${page.content}`,
  );
}
