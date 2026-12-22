import { readFile, writeFile } from "node:fs/promises";
import {
  ExpressFormat,
  ExpressParser,
  RendererState,
  SkillGenerator,
} from "@a2ui/agent";
import { MessageProcessor, STRICT_VALIDATION } from "@a2ui/web_core";
import { admitSurface } from "../contracts/policy.ts";
import { ExpressSource } from "../contracts/capacity.ts";
import {
  A2UI_VERSION,
  catalog,
  createCatalog,
  functions,
  trustedComponentApis as components,
} from "../contracts/catalog.ts";

const root = new URL("../package/skills/flame-genui/", import.meta.url);
const parser = new ExpressParser(catalog);
const remaining = new Map(Object.entries(components));
const remainingFunctions = new Map(functions.map((fn) => [fn.name, fn]));
if (remainingFunctions.size !== functions.length)
  throw new Error("genui: duplicate function name");

function take(entries, name) {
  const entry = entries.get(name);
  if (!entries.delete(name))
    throw new Error(`genui: unknown or repeated Skill entry ${name}`);
  return entry;
}

function section(names, calls) {
  return createCatalog(
    names.map((name) => take(remaining, name)),
    calls.map((name) => take(remainingFunctions, name)),
  );
}

function generate(catalog) {
  return new SkillGenerator(new ExpressFormat([catalog])).generateCatalogSkill({
    name: "flame-genui",
    description:
      "Use A2UI Express for interactive forms, adjustable estimates, editable lists, plots, diagrams, revisions and image comparisons in an answer.",
    includeExamples: false,
  });
}

async function instructions(name) {
  const prose = (
    await readFile(new URL(`./${name}.md`, import.meta.url), "utf8")
  ).trim();
  for (const [, source] of prose.matchAll(
    /^```a2ui render\n([\s\S]*?)^```$/gm,
  )) {
    const processor = new MessageProcessor([catalog], undefined, {
      version: A2UI_VERSION,
      validationConfig: STRICT_VALIDATION,
    });
    try {
      new ExpressSource().extend(source);
      parser.parseResponse(source, {
        wrapped: false,
        state: RendererState.of(processor),
      });
      admitSurface(processor.model.surfacesMap, true);
    } catch (cause) {
      throw new Error(`genui: invalid example in ${name}.md`, { cause });
    } finally {
      processor.dispose();
    }
  }
  return prose;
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

const pages = {
  forms: section(
    [
      "choicePicker",
      "dateTimeInput",
      "search",
      "switch",
      "buttonGroup",
      "numberField",
    ],
    ["dateEquals", "dateIsBefore", "dateIsBeforeOrEqual", "email", "regex"],
  ),
  data: section(
    ["dataTable", "facts", "evidence"],
    [
      "search",
      "filter",
      "sort",
      "slice",
      "lookup",
      "get",
      "contains",
      "formatCurrency",
      "formatDate",
    ],
  ),
  visualization: section(["plot", "sparkline"], []),
  diagram: section(["diagram"], []),
  comparison: section(["diff", "image"], []),
  layout: section(
    [
      "grid",
      "list",
      "tabs",
      "dialog",
      "divider",
      "disclosure",
      "icon",
      "banner",
      "badge",
    ],
    ["@index", "pluralize", "append", "remove", "move"],
  ),
  calculations: section(
    ["metric", "progressIndicator"],
    [
      "add",
      "subtract",
      "multiply",
      "divide",
      "round",
      "clamp",
      "aggregate",
      "compare",
      "equals",
      "select",
      "and",
      "or",
      "not",
      "setValue",
      "adjustValue",
      "toggleValue",
    ],
  ),
};
const missing = [...remaining.keys(), ...remainingFunctions.keys()];
if (missing.length)
  throw new Error(`genui: missing Skill entries ${missing.join(", ")}`);

core.content = `${await instructions("instructions")}\n\n${core.content}`;
const files = new Map([["SKILL.md", core.toMarkdown()]]);
for (const [name, section] of Object.entries(pages)) {
  const page = generate(section);
  files.set(
    `references/${name}.md`,
    `${await instructions(name)}\n\n${page.content}`,
  );
}
for (const [name, content] of files)
  await writeFile(new URL(name, root), content);
