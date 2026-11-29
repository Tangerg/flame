import { join } from "node:path";
import { buildComponent } from "@flame/component-sdk/build";
import { readBuildPlan, resolvePackageResource } from "./build.mjs";

export async function buildDeclaredComponent({
  project,
  input = join(project, "component/component.tsx"),
  compiler,
  check = false,
}) {
  const { declaration, resources } = await readBuildPlan(project);
  const components = declaration.components ?? [];
  const entries = new Set(components.map(({ entry }) => entry));
  if (entries.size !== 1)
    throw new Error("component contributions must share one declared entry");
  const [entry] = entries;
  await buildComponent({
    compiler,
    input,
    output: await resolvePackageResource(resources, entry),
    expectedExports: components.map((component) => component.export),
    check,
  });
}

if (import.meta.main) {
  const { rolldown } = await import("rolldown");
  await buildDeclaredComponent({
    project: import.meta.dirname,
    compiler: rolldown,
  });
}
