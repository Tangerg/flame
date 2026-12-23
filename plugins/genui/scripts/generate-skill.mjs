import { mkdir, readFile, writeFile } from "node:fs/promises";
import { ExpressFormat, SkillGenerator } from "@a2ui/agent";
import { validateBlock } from "../contracts/express.ts";
import {
  catalog,
  createCatalog,
  catalogFunctions,
  trustedComponentApis,
} from "../contracts/catalog.ts";

const root = new URL("../package/skills/flame-genui/", import.meta.url);
const common = [
  "Column",
  "Row",
  "Grid",
  "Text",
  "Button",
  "Slider",
  "NumberField",
  "TextField",
  "Metric",
  "Meter",
  "Diff",
  "required",
  "add",
  "subtract",
  "multiply",
  "divide",
  "round",
  "compare",
  "equals",
  "select",
  "formatNumber",
  "formatCurrency",
];
const math = ["power", "sqrt", "clamp", "abs", "min", "max", "mod", "lerp"];
const angles = ["sinDeg", "cosDeg", "atan2Deg"];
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
    goal: "Calendar dates, compound growth, advanced estimates",
    entries: [
      ...math,
      ...dates,
      "ButtonGroup",
      "Banner",
      "adjustValue",
      "aggregate",
      "numeric",
    ],
  },
  compare: {
    goal: "Compare alternatives, rank savings or plot costs",
    entries: [
      ...math,
      ...selected,
      "Disclosure",
      "DataTable",
      "Plot",
      "sequence",
      "derive",
      "aggregate",
      "filter",
      "sort",
      "slice",
    ],
  },
  explore: {
    goal: "Search, filter, sort exact numbers, group or inspect table rows",
    entries: [
      ...selected,
      "DataTable",
      "Evidence",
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
      "formatDate",
    ],
  },
  plot: {
    goal: "Trends, intervals, draggable curves or waveforms",
    entries: [
      ...selected,
      "Plot",
      "Sparkline",
      ...angles,
      "sequence",
      "derive",
      "groupBy",
      "aggregate",
      "sort",
      "filter",
      "power",
      "sqrt",
    ],
  },
  explain: {
    goal: "Draw, drag or animate diagrams and steps",
    entries: [
      ...math,
      "Diagram",
      ...angles,
      "sequence",
      "derive",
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
    goal: "Review recorded images or code",
    entries: ["Image", "Switch", "Card", "Dialog", "Disclosure"],
  },
  collect: {
    goal: "Forms, choices, validation and submission",
    entries: [
      ...dates,
      "ChoicePicker",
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
    goal: "Editable checklists, ordering, progress or totals",
    entries: [
      "List",
      "CheckBox",
      "ProgressIndicator",
      "ButtonGroup",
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
    goal: "Query an installed plugin, use results or confirm a command",
    entries: [
      ...selected,
      "DataTable",
      "OperationResult",
      "filter",
      "search",
      "Search",
      "areComponentsValid",
    ],
  },
};

const components = Object.values(trustedComponentApis);
const functions = catalogFunctions();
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

const skill = new SkillGenerator(new ExpressFormat([catalog])).generateSkill({
  name: "flame-genui",
  description:
    "Give users controls directly in the reply when they want to adjust values, compare options, filter, search, sort or select records, switch views, explore charts, animate a diagram, step through a process, edit checklists or fill in forms. Use this even if they never mention UI. A2UI Express requires no code execution or workspace. Use Markdown for static answers.",
});

// The SDK's short signatures omit literal choices. Read them from its JSON
// catalog without having to parse the surrounding English descriptions.
const schema = catalog.toJson();
const signatures = new Map();
for (const [line, name] of skill.content.matchAll(/^• ([\w@]+)\(.*\)$/gm)) {
  if (signatures.has(name))
    throw new Error(`genui: duplicate Express signature for ${name}`);
  const properties =
    schema.components[name]?.properties ??
    schema.functions[name]?.properties.args.properties;
  const parts = [line];
  for (const [key, { enum: values }] of Object.entries(properties ?? {})) {
    if (values)
      parts.push(
        `${key}=${values.map((value) => JSON.stringify(value)).join("|")}`,
      );
  }
  signatures.set(name, parts.join("  "));
}

function reference(names) {
  return names
    .map((name) => {
      const line = signatures.get(name);
      if (!line)
        throw new Error(`genui: missing Express signature for ${name}`);
      return line;
    })
    .join("\n");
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
const directory = [];
const files = new Map();
for (const [name, { goal, entries }] of Object.entries(tasks)) {
  const path = `references/${name}.md`;
  directory.push(`- ${goal} → \`${path}\``);
  // Validate against exactly what a reader of the core and one task can see.
  const prose = await instructions(name, section([...common, ...entries]));
  files.set(
    path,
    `${prose}\n\n## Additional signatures\n\n${reference(entries)}\n`,
  );
}
if (remaining.size)
  throw new Error(`genui: missing Skill entries ${[...remaining].join(", ")}`);
skill.content = `${await instructions("instructions", base)}\n\n${reference(common)}\n\n## Task references\n\n${directory.join("\n")}\n`;
files.set("SKILL.md", skill.toMarkdown());
await mkdir(new URL("references/", root), { recursive: true });
for (const [name, content] of files)
  await writeFile(new URL(name, root), content);
