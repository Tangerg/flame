import { access, readdir } from "node:fs/promises";
import { join, resolve } from "node:path";
import { parseArgs } from "node:util";
import { buildDeclaredComponent } from "./build.mjs";

const { values } = parseArgs({
  options: {
    project: { type: "string" },
    resources: { type: "string" },
  },
});
if (values.project || values.resources) {
  if (!values.project || !values.resources)
    throw new Error("--project and --resources are used together");
  await buildDeclaredComponent({
    project: resolve(values.project),
    resources: resolve(values.resources),
  });
} else {
  // The UI lab imports compiled components from their source packages.
  const repository = join(import.meta.dirname, "../..");
  for (const parent of ["plugins", "examples/plugins/composition"]) {
    const directory = join(repository, parent);
    for (const entry of await readdir(directory, { withFileTypes: true })) {
      if (!entry.isDirectory()) continue;
      const project = join(directory, entry.name);
      try {
        await access(join(project, "component/component.tsx"));
      } catch (error) {
        if (error.code === "ENOENT") continue;
        throw error;
      }
      await buildDeclaredComponent({
        project,
        resources: join(project, "package"),
      });
    }
  }
}
