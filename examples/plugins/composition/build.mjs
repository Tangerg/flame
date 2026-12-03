import { readFile, writeFile } from "node:fs/promises";
import { join } from "node:path";
import { rolldown } from "rolldown";
import { buildDeclaredComponent } from "../../../tooling/plugins/author-component.mjs";

const root = import.meta.dirname;
const ns = "io.github.tangerg.flame";
const check = process.argv.includes("--check");
for (const name of ["consumer", "provider"])
  await buildDeclaredComponent({
    project: join(root, name),
    compiler: rolldown,
    check,
  });

for (const name of ["panels", "frames", "summary", "details"]) {
  const owner = name === "details" ? "provider" : "consumer";
  const consumer = owner === "consumer" ? "provider" : "consumer";
  const bytes = await readFile(
    join(root, owner, "package", ns, "contracts", `${name}.json`),
  );
  const target = join(
    root,
    consumer,
    "package",
    ns,
    "contracts",
    `${name}.json`,
  );
  if (check) {
    if (!bytes.equals(await readFile(target)))
      throw new Error(`Contract projection differs: ${name}`);
  } else await writeFile(target, bytes);
}
