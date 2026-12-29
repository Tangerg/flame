import { readFile, writeFile } from "node:fs/promises";
import { join } from "node:path";

// The archive promises a verbatim report. Bind its public result to the
// generated Runtime schema so a change of its figures has one owner.
export async function publish(repository) {
  const schema = JSON.parse(
    await readFile(join(repository, "runtime/contract/schema.json"), "utf8"),
  );
  const contract = JSON.parse(
    await readFile(
      join(repository, "plugins/usagereports/contracts/report.template.json"),
      "utf8",
    ),
  );
  const { output } = contract.methods.find(
    (method) => method.output.properties.summary,
  );
  const definitions = {};
  function include(value) {
    if (!value || typeof value !== "object") return;
    if (value.unevaluatedProperties === false) {
      value.additionalProperties = false;
      delete value.unevaluatedProperties;
    }
    if (value.$ref) {
      const name = value.$ref.slice("#/$defs/".length);
      if (!Object.hasOwn(schema.$defs, name)) {
        throw new Error(`unresolved report type ${name}`);
      }
      if (Object.hasOwn(definitions, name)) return;
      definitions[name] = schema.$defs[name];
      include(definitions[name]);
    }
    for (const child of Object.values(value)) {
      include(child);
    }
  }
  include(output.properties.summary);
  output.$defs = definitions;
  const path = join(
    repository,
    "plugins/usagereports/contracts/capability.json",
  );
  await writeFile(path, JSON.stringify(contract, null, 2) + "\n");
  return path;
}
