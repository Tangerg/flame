import { copyFile } from "node:fs/promises";
import { join } from "node:path";

// Each contract has one publisher; the other example package carries its copy.
const root = import.meta.dirname;
const ns = "io.github.tangerg.flame";
for (const name of ["panels", "frames", "summary", "details"]) {
  const owner = name === "details" ? "provider" : "consumer";
  const consumer = owner === "consumer" ? "provider" : "consumer";
  await copyFile(
    join(root, owner, "package", ns, "contracts", `${name}.json`),
    join(root, consumer, "package", ns, "contracts", `${name}.json`),
  );
}
