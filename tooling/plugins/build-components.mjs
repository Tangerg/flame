import { access, readdir } from "node:fs/promises";
import { join } from "node:path";
import { rolldown } from "rolldown";
import { buildDeclaredComponent } from "./author-component.mjs";

const root = join(import.meta.dirname, "../../plugins");
const check = process.argv.includes("--check");
for (const entry of await readdir(root, { withFileTypes: true })) {
  if (!entry.isDirectory()) continue;
  const project = join(root, entry.name);
  const input = join(project, "component/component.tsx");
  try {
    await access(input);
  } catch (error) {
    if (error.code === "ENOENT") continue;
    throw error;
  }
  await buildDeclaredComponent({ project, input, compiler: rolldown, check });
  console.log(`${entry.name}: prebuilt ESM`);
}
