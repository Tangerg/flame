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
  "Tabs",
  "Text",
  "Button",
  "Slider",
  "NumberField",
  "TextField",
  "Metric",
  "Facts",
  "Sentence",
  "Flow",
  "Meter",
  "ProgressIndicator",
  "Diff",
  "required",
  "add",
  "subtract",
  "multiply",
  "divide",
  "round",
  "floor",
  "ceil",
  "mod",
  "min",
  "max",
  "abs",
  "clamp",
  "lerp",
  "compare",
  "equals",
  "select",
  "formatString",
  "formatNumber",
  "formatCurrency",
];
const math = ["power", "sqrt"];
const angles = ["sinDeg", "cosDeg", "atan2Deg"];
const selected = ["lookup", "get"];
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
    goal: "Search, filter, sort, group, copy or inspect table rows",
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
    goal: "Data plots, trends, intervals and waveforms",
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
    goal: "Custom geometry, drag handles, angles and motion tracks",
    entries: [
      ...math,
      "Diagram",
      ...selected,
      ...angles,
      "sequence",
      "derive",
      "ButtonGroup",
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
    goal: "Recorded images or code revisions",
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
    ],
  },
  checklist: {
    goal: "Editable checklists and reordering",
    entries: [
      "List",
      "CheckBox",
      "ButtonGroup",
      "append",
      "remove",
      "move",
      "@index",
      "aggregate",
      "pluralize",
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
    "Load first for interactive answers in chat. When readers want to adjust, vary, select, drag, play or try values, give them controls even for a simple calculation. Covers live totals and recommendations, sortable tables, plots, selectable paths, diagrams, playback, checklists, forms, switchable revisions and installed plugin buttons. Write A2UI Express directly without shell or workspace tools. Keep fixed answers in Markdown.",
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
  const parts = [line.replaceAll(" (static)", "*")];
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

// Design advice travels with the signatures it needs. Reading the Skill
// never requires a separate design resource or an extra model round trip.
const [core, ...sections] = (
  await readFile(new URL("./DESIGN.md", import.meta.url), "utf8")
)
  .trim()
  .split(/^## /m);
const design = new Map([["instructions", core.trim()]]);
for (const section of sections) {
  const [task, ...lines] = section.split("\n");
  if (!Object.hasOwn(tasks, task) || design.has(task))
    throw new Error(`genui: unexpected DESIGN section ${task}`);
  design.set(task, lines.join("\n").trim());
}

async function instructions(name, catalog) {
  const prose = (
    await readFile(new URL(`./${name}.md`, import.meta.url), "utf8")
  ).trim();
  const guidance = design.get(name);
  if (!guidance) throw new Error(`genui: missing DESIGN section ${name}`);
  let content = guidance + "\n\n" + prose;
  if (name !== "instructions") {
    const [title, ...body] = prose.split("\n");
    if (!title.startsWith("# ") || !body.length)
      throw new Error(`genui: missing task heading or body in ${name}.md`);
    content = [title, guidance, body.join("\n").trim()].join("\n\n");
  }
  for (const [, source] of content.matchAll(
    /^```a2ui render\n([\s\S]*?)^```$/gm,
  )) {
    try {
      validateBlock(source, catalog);
    } catch (cause) {
      throw new Error(`genui: invalid example in ${name}.md`, { cause });
    }
  }
  return content;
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
