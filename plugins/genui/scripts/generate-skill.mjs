import { mkdir, readFile, writeFile } from "node:fs/promises";
import { ExpressFormat, SkillGenerator } from "@a2ui/agent";
import { validateBlock } from "../contracts/express.ts";
import {
  createCatalog,
  functions,
  trustedComponentApis,
} from "../contracts/catalog.ts";

const root = new URL("../package/skills/flame-genui/", import.meta.url);
const common = [
  "Column",
  "Row",
  "Text",
  "Button",
  "Slider",
  "Metric",
  "required",
  "multiply",
  "round",
  "equals",
  "select",
];
const math = ["add", "subtract", "divide", "compare", "power", "sqrt", "clamp"];
const selected = ["Facts", "lookup", "get"];
const dates = [
  "DateTimeInput",
  "dateEquals",
  "dateIsBefore",
  "dateIsBeforeOrEqual",
  "addDays",
  "daysBetween",
  "formatDate",
];
const tasks = {
  estimate: {
    goal: "Adjust an estimate, rate, deadline or budget",
    entries: [
      ...math,
      ...dates,
      "NumberField",
      "TextField",
      "ButtonGroup",
      "Banner",
      "ProgressIndicator",
      "formatNumber",
      "formatCurrency",
      "adjustValue",
      "aggregate",
      "numeric",
    ],
  },
  compare: {
    goal: "Compare costs and savings or recalculate a ranking (includes sliders, math and charts)",
    entries: [
      ...math,
      ...selected,
      "Grid",
      "NumberField",
      "Disclosure",
      "DataTable",
      "Plot",
      "sequence",
      "derive",
      "aggregate",
      "filter",
      "sort",
      "slice",
      "formatCurrency",
    ],
  },
  explore: {
    goal: "Search, filter, group, rank or inspect records and evidence (includes row calculations and totals)",
    entries: [
      ...selected,
      "DataTable",
      "Evidence",
      "NumberField",
      "Search",
      "ChoicePicker",
      "search",
      "filter",
      "sort",
      "slice",
      "contains",
      "derive",
      "groupBy",
      "aggregate",
      "divide",
      "formatNumber",
      "formatCurrency",
      "formatDate",
    ],
  },
  plot: {
    goal: "Plot trends, intervals or a function with adjustable parameters (includes sampling and powers)",
    entries: [
      ...selected,
      "Plot",
      "Sparkline",
      "sequence",
      "derive",
      "groupBy",
      "aggregate",
      "sort",
      "filter",
      "add",
      "subtract",
      "divide",
      "power",
      "sqrt",
    ],
  },
  explain: {
    goal: "Illustrate a relationship or step through a process",
    entries: [
      ...math,
      "Diagram",
      "ButtonGroup",
      "Tabs",
      "Divider",
      "Icon",
      "Badge",
      "setValue",
      "toggleValue",
      "adjustValue",
      "not",
    ],
  },
  review: {
    goal: "Review prose, code revisions or recorded images",
    entries: [
      "Diff",
      "Image",
      "Switch",
      "Grid",
      "Card",
      "Dialog",
      "Disclosure",
    ],
  },
  collect: {
    goal: "Collect and validate choices, contacts, dates or other fields",
    entries: [
      ...dates,
      "TextField",
      "ChoicePicker",
      "NumberField",
      "CheckBox",
      "Switch",
      "email",
      "regex",
      "length",
      "numeric",
      "and",
      "or",
      "not",
      "contains",
      "areComponentsValid",
      "formatString",
    ],
  },
  checklist: {
    goal: "Edit, reorder and total list items",
    entries: [
      "List",
      "TextField",
      "CheckBox",
      "NumberField",
      "ProgressIndicator",
      "Grid",
      "append",
      "remove",
      "move",
      "@index",
      "aggregate",
      "pluralize",
      "formatString",
    ],
  },
  actions: {
    goal: "Invoke an installed method with explicit user approval",
    entries: [
      ...selected,
      "TextField",
      "DataTable",
      "filter",
      "areComponentsValid",
    ],
  },
};

const components = Object.values(trustedComponentApis);
const entries = [...components, ...functions];
const remaining = new Set(entries.map((entry) => entry.name));
if (remaining.size !== entries.length)
  throw new Error("genui: duplicate catalog entry");

function section(names) {
  const selected = new Set(names);
  const views = components.filter((entry) => selected.has(entry.name));
  const calls = functions.filter((entry) => selected.has(entry.name));
  if (views.length + calls.length !== names.length)
    throw new Error(
      `genui: unknown or repeated Skill entry in ${names.join(", ")}`,
    );
  for (const name of names) remaining.delete(name);
  return createCatalog(views, calls);
}

function generate(catalog) {
  return new SkillGenerator(new ExpressFormat([catalog])).generateCatalogSkill({
    name: "flame-genui",
    description:
      "Use A2UI Express for an interactive answer in chat. Let readers adjust inputs and dates, compare costs, explore records and plots, step through diagrams, review revisions, fill out forms or take actions. No app, script or workspace files needed. Use Markdown for static facts.",
    includeExamples: false,
  });
}

async function instructions(name, catalog) {
  const prose = (
    await readFile(new URL(`./${name}.md`, import.meta.url), "utf8")
  ).trim();
  for (const [, source] of prose.matchAll(
    /^```a2ui render\n([\s\S]*?)^```$/gm,
  )) {
    try {
      validateBlock(source, catalog);
    } catch (cause) {
      throw new Error(`genui: invalid example in ${name}.md`, { cause });
    }
  }
  return prose;
}

const base = section(common);
const core = generate(base);
const directory = [];
const files = new Map();
for (const [name, { goal, entries }] of Object.entries(tasks)) {
  const path = `references/${name}.md`;
  directory.push(`- ${goal} → \`${path}\``);
  // Validate against exactly what a reader of the core and one task can see.
  const prose = await instructions(name, section([...common, ...entries]));
  files.set(path, `${prose}\n\n${generate(section(entries)).content}`);
}
if (remaining.size)
  throw new Error(`genui: missing Skill entries ${[...remaining].join(", ")}`);
core.content = `${await instructions("instructions", base)}\n\n${directory.join("\n")}\n\n${core.content}`;
files.set("SKILL.md", core.toMarkdown());
await mkdir(new URL("references/", root), { recursive: true });
for (const [name, content] of files)
  await writeFile(new URL(name, root), content);
