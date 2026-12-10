import { execFileSync } from "node:child_process";
import {
  access,
  copyFile,
  lstat,
  mkdir,
  mkdtemp,
  readdir,
  rename,
  rm,
  unlink,
  writeFile,
} from "node:fs/promises";
import { basename, dirname, join, posix, relative, sep } from "node:path";
import { pathToFileURL } from "node:url";
import {
  readBuildPlan,
  resolvePackageResource,
  resourcePath,
} from "./build.mjs";

const capabilityFilename = "capability.generated.json";

async function exists(path) {
  try {
    await access(path);
    return true;
  } catch (error) {
    if (error.code === "ENOENT") return false;
    throw error;
  }
}

async function contractSources(project, plan) {
  const managed = new Set(plan.managed.map((backend) => backend.id));
  const native = new Set(plan.native.map((backend) => backend.id));
  const contracts = new Set();
  for (const contribution of plan.declaration.contributions ?? []) {
    if (managed.has(contribution.server))
      contracts.add(resourcePath(contribution.contract));
    else if (!native.has(contribution.server))
      throw new Error(
        "contract contribution requires its declared backend owner",
      );
  }
  const directories = new Set();
  for (const resource of contracts) {
    if (!resource.endsWith(".json"))
      throw new Error("published contract must be a JSON resource");
    const directory = dirname(resource);
    if (directories.has(directory))
      throw new Error(
        "independent contracts require separate projection directories",
      );
    directories.add(directory);
  }
  const componentContracts = new Set();
  if (plan.declaration.components?.length) {
    if (contracts.size === 1) {
      componentContracts.add(contracts.values().next().value);
    } else if (contracts.size > 1) {
      const contributions = new Map(
        plan.declaration.contributions.map((entry) => [entry.id, entry]),
      );
      for (const component of plan.declaration.components) {
        if (!component.contribution) continue;
        const contribution = contributions.get(component.contribution);
        if (contribution && managed.has(contribution.server))
          componentContracts.add(resourcePath(contribution.contract));
      }
      if (componentContracts.size !== 1)
        throw new Error(
          "component generation requires one contract projection owner",
        );
    }
  }
  return Promise.all(
    [...contracts].map(async (resource) => {
      const stem = basename(resource).replace(/(?:\.generated)?\.json$/, "");
      const json = join(project, "contracts", `${stem}.json`);
      const source = join(project, "contracts", `${stem}.ts`);
      const [hasJSON, hasSource] = await Promise.all([
        exists(json),
        exists(source),
      ]);
      if (hasJSON === hasSource)
        throw new Error(
          "each published contract requires exactly one JSON or TypeScript source",
        );
      return {
        resource,
        source: hasSource ? source : json,
        typescript: hasSource,
        componentProjection: componentContracts.has(resource),
      };
    }),
  );
}

async function compileDescriptor(source, temporary) {
  // Keep the descriptor and exact JSON codec in one bundle so ExactNumber has one runtime identity.
  const { rolldown } = await import("rolldown");
  const entry = join(temporary, "source.mjs");
  const compiled = join(temporary, "contract.mjs");
  const specifier = relative(temporary, source).split(sep).join("/");
  await writeFile(
    entry,
    `import descriptor from ${JSON.stringify(specifier)};\n` +
      'import { canonicalJSON } from "@frame/sdk/json";\n' +
      'if (!descriptor || typeof descriptor !== "object" || Array.isArray(descriptor))\n' +
      '  throw new Error("contract source must export its descriptor as default");\n' +
      "export default canonicalJSON(descriptor);\n",
  );
  const bundle = await rolldown({
    input: entry,
    platform: "node",
    resolve: { mainFields: ["module", "main"] },
    external: (id) => id.startsWith("node:"),
  });
  try {
    await bundle.write({ file: compiled, format: "esm" });
  } finally {
    await bundle.close();
  }
  const encoded = (await import(pathToFileURL(compiled).href)).default;
  const feature = join(temporary, "feature.json");
  await writeFile(feature, encoded);
  return feature;
}

async function stageContract(temporary, project, resources, tool, contract) {
  const { resource, source, typescript, componentProjection } = contract;
  const feature = typescript
    ? await compileDescriptor(source, temporary)
    : source;
  const output = join(temporary, "package");
  const component = componentProjection
    ? join(temporary, "component")
    : undefined;
  execFileSync(
    tool.command,
    [
      ...(tool.args ?? []),
      "feature",
      "--feature",
      feature,
      "--out",
      output,
      ...(component ? ["--ts", component] : []),
    ],
    {
      cwd: tool.cwd ?? project,
      stdio: "inherit",
      env: tool.env ?? process.env,
    },
  );
  const filename = basename(resource);
  if (filename !== capabilityFilename) {
    const target = join(output, filename);
    if (await exists(target))
      throw new Error(
        "contract resource collides with another generated projection",
      );
    await rename(join(output, capabilityFilename), target);
  }
  return [
    ...(await projectedFiles(output, resources, posix.dirname(resource))),
    ...(component ? await projectedFiles(component, project, "component") : []),
  ];
}

async function projectedFiles(staged, root, directory) {
  const files = [];
  for (const entry of await readdir(staged, { withFileTypes: true })) {
    if (!entry.isFile())
      throw new Error(`contract generator emitted a non-file: ${entry.name}`);
    files.push({
      staged: join(staged, entry.name),
      target: await resolvePackageResource(
        root,
        posix.join(directory, entry.name),
      ),
    });
  }
  return files;
}

async function preparePublication(staging, outputs) {
  const targets = new Set();
  const directories = new Set();
  for (const { target } of outputs) {
    if (targets.has(target))
      throw new Error(`multiple contract projections claim ${target}`);
    targets.add(target);
    for (
      let parent = dirname(target);
      !directories.has(parent);
      parent = dirname(parent)
    ) {
      directories.add(parent);
      if (dirname(parent) === parent) break;
    }
  }
  const backups = join(staging, "previous");
  await mkdir(backups);
  for (const [index, output] of outputs.entries()) {
    if (directories.has(output.target))
      throw new Error(
        `contract projection also names a directory: ${output.target}`,
      );
    let existing;
    try {
      existing = await lstat(output.target);
    } catch (error) {
      if (error.code !== "ENOENT") throw error;
      continue;
    }
    if (!existing.isFile())
      throw new Error(
        `contract projection requires a regular file: ${output.target}`,
      );
    output.previous = join(backups, String(index));
    await copyFile(output.target, output.previous);
  }
  for (const { target } of outputs)
    await mkdir(dirname(target), { recursive: true });
}

export async function generateContracts(project, tool) {
  const plan = await readBuildPlan(project);
  const contracts = await contractSources(project, plan);
  if (contracts.length === 0) return;
  const staging = await mkdtemp(join(project, ".flame-contract-"));
  let preserveStage = false;
  try {
    const outputs = [];
    for (const contract of contracts) {
      const temporary = await mkdtemp(join(staging, "feature-"));
      outputs.push(
        ...(await stageContract(
          temporary,
          project,
          plan.resources,
          tool,
          contract,
        )),
      );
    }
    await preparePublication(staging, outputs);
    const written = [];
    try {
      for (const output of outputs) {
        await rename(output.staged, output.target);
        written.push(output);
      }
    } catch (error) {
      const restoreErrors = [];
      for (const { target, previous } of written.reverse()) {
        try {
          if (previous) await rename(previous, target);
          else await unlink(target);
        } catch (restoreError) {
          restoreErrors.push(restoreError);
        }
      }
      if (restoreErrors.length) {
        preserveStage = true;
        throw new AggregateError(
          [error, ...restoreErrors],
          `could not restore all contract projections, inspect ${staging}`,
        );
      }
      throw error;
    }
  } finally {
    if (!preserveStage) await rm(staging, { recursive: true, force: true });
  }
}
