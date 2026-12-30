import { mkdir, readFile, writeFile } from "node:fs/promises";
import { deflateSync } from "node:zlib";
import {
  ComponentPruningTransformer,
  ExpressFormat,
  FunctionPruningTransformer,
  Skill,
  SkillGenerator,
} from "@a2ui/agent";
import { CatalogSchemaInspector } from "@a2ui/agent/experimental";
import { validateBlock } from "../contracts/express.ts";
import { catalog, fieldValueSchemas } from "../contracts/catalog.ts";

const root = new URL("../package/skills/flame-genui/", import.meta.url);
const common = [
  "Column",
  "Row",
  "Grid",
  "Tabs",
  "Text",
  "Button",
  "resetDraft",
  "Slider",
  "NumberField",
  "TextField",
  "CheckBox",
  "Switch",
  "areComponentsValid",
  "Search",
  "search",
  "Plot",
  "aggregate",
  "records",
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
const records = ["DataTable", "groupBy", "sort", "filter", "derive"];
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
    goal: "Calendar dates, compound growth and nonlinear estimates",
    entries: [
      ...math,
      ...dates,
      "ButtonGroup",
      "Banner",
      "adjustValue",
      "numeric",
    ],
  },
  compare: {
    goal: "Compare alternatives, savings and decisions including cost curves",
    entries: [
      ...math,
      ...selected,
      "Disclosure",
      "DataTable",
      "sequence",
      "derive",
      "filter",
      "sort",
      "slice",
    ],
  },
  explore: {
    goal: "Standalone tables, selected rows, groups, filters and rankings",
    entries: [
      ...selected,
      ...records,
      "Evidence",
      "ChoicePicker",
      "slice",
      "contains",
      "formatDate",
    ],
  },
  plot: {
    goal: "Curves, trends or waves including live values and sortable sample tables",
    entries: [
      ...selected,
      ...records,
      "Sparkline",
      ...angles,
      "sequence",
      ...math,
    ],
  },
  explain: {
    goal: "Drawings, drag handles, rotating parts, tracks and dials",
    entries: [
      ...math,
      "Diagram",
      "angles",
      "slice",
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
    entries: ["Image", "Card", "Dialog", "Disclosure"],
  },
  collect: {
    goal: "Forms with choices, dates or extra checks (email, length, regex)",
    entries: [
      ...dates,
      "ChoicePicker",
      "email",
      "regex",
      "length",
      "numeric",
      "and",
      "or",
      "not",
      "contains",
    ],
  },
  checklist: {
    goal: "Editable rows, totals, checklists, progress, removal and reordering",
    entries: [
      "List",
      "ButtonGroup",
      "append",
      "remove",
      "move",
      "@index",
      "pluralize",
    ],
  },
  actions: {
    goal: "Query an installed plugin, use results or confirm a command",
    entries: [...selected, ...records, "OperationResult"],
  },
};

const names = [...catalog.components.keys(), ...catalog.functions.keys()];
const remaining = new Set(names);
if (remaining.size !== names.length)
  throw new Error("genui: duplicate catalog entry");

function section(entries) {
  const components = new ComponentPruningTransformer(entries).transform(
    catalog,
  );
  const allowed = new FunctionPruningTransformer(entries).transform(components);
  if (allowed.components.size + allowed.functions.size !== entries.length)
    throw new Error(
      `genui: unknown or repeated Skill entry in ${entries.join(", ")}`,
    );
  for (const name of entries) remaining.delete(name);
  return allowed;
}

// The SDK targets tagged whole answers. Flame passes one unwrapped block
// and allows neither synthetic clicks nor editing a previous answer.
function grammar(core) {
  const lines = core.content.split("\n").map((line) => line.trim());
  return ["Keyword arguments", "Variable names", "- Strings:"]
    .map((start) => {
      const [rule, duplicate] = lines.filter((line) => line.startsWith(start));
      if (!rule || duplicate)
        throw new Error(`genui: review the SDK's Express rules for ${start}`);
      return rule;
    })
    .join("\n");
}

// The public inspector exposes the compiler's ordered component properties
// without parsing the prose or bullets of the SDK's Markdown prompt.
function reference(entries) {
  const allowed = section(entries);
  const inspector = new CatalogSchemaInspector(allowed);
  const schema = allowed.toJson();
  const official = new ExpressFormat([
    allowed,
  ]).promptGenerator.generateCatalogInstructions(allowed);
  for (const name of entries) {
    const rules = name.startsWith("@") ? coreSkill.content : official;
    if (!rules.includes(name + "("))
      throw new Error(`genui: missing official signature for ${name}`);
  }
  const lines = [];
  for (const name of inspector.componentNames()) {
    const details = [];
    const args = inspector.componentPropertyInfos(name).map((property) => {
      const { name: key, required, kind, enumValues } = property;
      if (enumValues) details.push(choices(key, enumValues));
      const fixed =
        kind === "literal" || kind === "enum" || kind === "structured";
      return key + (required ? "" : "?") + (fixed ? "*" : "");
    });
    const children = inspector.allowedChildren(name);
    if (children.length) details.push("children=" + children.join("|"));
    if (fieldValueSchemas.has(name)) details.push("bind value");
    if (inspector.isCheckable(name)) details.push("?checks");
    lines.push([`${name}(${args.join(",")})`, ...details].join(" "));
  }
  for (const [name, fn] of allowed.functions) {
    if (name.startsWith("@")) continue;
    const { properties, required = [] } =
      schema.functions[name].properties.args;
    const details = [];
    const args = Object.entries(properties).map(([key, specification]) => {
      if (specification.enum) details.push(choices(key, specification.enum));
      return key + (required.includes(key) ? "" : "?");
    });
    // Express checks accept a trailing error message outside the function's
    // catalog arguments. Their result is a validation, never a display value.
    const check = fn.returnType === "validationResult";
    if (check) args.push("message?");
    if (fn.returnType === "void") details.push("action");
    lines.push(
      [`${check ? "?" : ""}${name}(${args.join(",")})`, ...details].join(" "),
    );
  }
  if (entries.some((name) => name.startsWith("@"))) {
    // Protocol functions live in the SDK rules, outside catalog.json.
    const start = coreSkill.content.indexOf("## System Functions");
    if (start < 0) throw new Error("genui: review the SDK's system functions");
    lines.push(coreSkill.content.slice(start).trim());
  }
  const diagram = schema.components.Diagram;
  if (diagram) {
    lines.push(
      "",
      "## Diagram shape fields",
      "",
      "Each shape is an object with a lowercase `kind`. Use only the fields on its line. A trailing ? means optional.",
      "",
    );
    const shapes = diagram.properties.shapes.items.anyOf;
    const literals = new Set();
    for (const { properties, required } of shapes) {
      const { kind, ...fields } = properties;
      const names = required.filter((key) => key !== "kind");
      for (const [key, field] of Object.entries(fields)) {
        if (!required.includes(key)) names.push(key + "?");
        if (field.enum) literals.add(choices(key, field.enum, ":"));
      }
      lines.push(
        `- ${kind.const ?? kind.enum.join(" or ")} → ${names.join(",")}`,
      );
    }
    lines.push(
      "",
      'Literal choices on shapes that accept the field. Only shapes with `fill` also accept `stroke:"none"`.',
      "",
      ...Array.from(literals, (rule) => `- ${rule}`),
    );
  }
  return lines.join("\n");
}

function choices(key, values, separator = "=") {
  return (
    key + separator + values.map((value) => JSON.stringify(value)).join("|")
  );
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
const format = new ExpressFormat([base], {
  allowedMessages: ["createSurface", "updateComponents", "updateDataModel"],
});
const coreSkill = new SkillGenerator(format).generateCoreSkill({
  name: "flame-genui",
  description:
    "Load first for interactive answers in this chat. Build forms, checklists, adjustable calculations, diagrams, playback, data explorers or reviews with A2UI Express. Use Markdown for fixed answers or to ask for missing facts. For supplied data go straight to this Skill. Skip workspace inspection, shell and scripts.",
});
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
const skill = new Skill({
  name: coreSkill.name,
  description: coreSkill.description,
  content:
    [
      await instructions("instructions", base),
      "## Choose by the main interaction\n\n" + directory.join("\n"),
      "## Express arguments\n\n" + grammar(coreSkill),
      "## Common signatures\n\nAn argument ending in `?` is optional. `*` marks literal structure. Omit argument markers. Keep the leading `?` on check rules.\n\n" +
        reference(common),
    ].join("\n\n") + "\n",
});
files.set("SKILL.md", skill.toMarkdown());
await writeFile(
  new URL("../component/catalog.generated.json", import.meta.url),
  JSON.stringify(
    {
      children: catalog.componentRefMap,
      deflatedDocument: deflateSync(JSON.stringify(catalog.toJson()), {
        level: 9,
      }).toString("base64"),
    },
    (_, value) => (value instanceof Set ? [...value] : value),
    2,
  ) + "\n",
);
await mkdir(new URL("references/", root), { recursive: true });
for (const [name, content] of files)
  await writeFile(new URL(name, root), content);
