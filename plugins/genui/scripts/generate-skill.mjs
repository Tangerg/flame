import { readFile, writeFile } from "node:fs/promises";
import { ExpressFormat, SkillGenerator } from "@a2ui/agent";
import { catalog } from "../contracts/catalog.ts";

const generator = new SkillGenerator(new ExpressFormat([catalog]));
const skill = generator.generateCatalogSkill({
  name: "flame-genui",
  description:
    "Use A2UI Express in an answer when an interactive form, adjustable comparison, chart or evidence view helps the user decide or act.",
  includeExamples: false,
});
const instructions = await readFile(
  new URL("./instructions.md", import.meta.url),
  "utf8",
);
skill.content = `${instructions.trim()}\n\n${skill.content}`;
await writeFile(
  new URL(`../package/skills/${skill.filename}`, import.meta.url),
  skill.toMarkdown(),
);
