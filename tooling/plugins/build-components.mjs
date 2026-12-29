import { glob } from "node:fs/promises";
import { dirname, join, resolve } from "node:path";
import { parseArgs } from "node:util";
import {
  buildDeclaredComponent,
  pluginManifestName,
  readBuildPlan,
} from "./build.mjs";

const { values } = parseArgs({
  options: {
    project: { type: "string" },
    resources: { type: "string" },
  },
});
if (values.project || values.resources) {
  if (!values.project || !values.resources) {
    throw new Error("--project and --resources are used together");
  }
  const plan = await readBuildPlan(resolve(values.project));
  await buildDeclaredComponent(plan, resolve(values.resources));
} else {
  // The UI lab imports compiled components from their source packages.
  const repository = join(import.meta.dirname, "../..");
  for (const parent of ["plugins", "examples/plugins/composition"]) {
    const directory = join(repository, parent);
    for await (const file of glob(`*/package/${pluginManifestName}`, {
      cwd: directory,
    })) {
      const project = dirname(dirname(join(directory, file)));
      const plan = await readBuildPlan(project);
      await buildDeclaredComponent(plan, plan.resources);
    }
  }
}
