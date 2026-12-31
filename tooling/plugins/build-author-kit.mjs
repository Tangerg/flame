import {
  access,
  mkdir,
  mkdtemp,
  readFile,
  readdir,
  realpath,
  rm,
  writeFile,
} from "node:fs/promises";
import { tmpdir } from "node:os";
import { isAbsolute, join, relative, sep } from "node:path";
import { parseArgs } from "node:util";
import {
  createConsumerLock,
  packConsumerDependency,
} from "../npm-consumer.mjs";
import { moduleArtifacts } from "../go-modules.mjs";
import { root, run } from "../repository.mjs";
import { linkDependencies } from "../npm-workspaces.mjs";
import { prepareGoKit, prepareDevelopmentTools } from "./build-go-kit.mjs";
import {
  isManaged,
  isNative,
  readBuildPlan,
  validateDestination,
} from "./build.mjs";
import { authorDependencies } from "./author-dependencies.mjs";
import { contractSources } from "./contracts.mjs";
import { authorReadme } from "./author-readme.mjs";
import { freezeAuthorSource } from "./author-source.mjs";
import { nodeReleasePath, stageNode } from "../node-companion.mjs";

const { values } = parseArgs({
  options: {
    output: { type: "string" },
    plugin: { type: "string" },
    "module-path": { type: "string" },
    revision: { type: "string", default: "HEAD" },
    offline: { type: "boolean", default: false },
  },
});
const { output, plugin, offline } = values,
  modulePath = values["module-path"];
if (!plugin || !/^[a-z][a-z0-9-]*$/.test(plugin)) {
  throw new Error("a source plugin name is required");
}
if (!output || !isAbsolute(output)) {
  throw new Error("--output must be an absolute new directory");
}
const source = join(root, "plugins", plugin);
await validateDestination(source, output);
const exists = async (path) => {
  try {
    await access(path);
    return true;
  } catch (error) {
    if (error.code === "ENOENT") return false;
    throw error;
  }
};
await mkdir(output);
const proxyRoot = await mkdtemp(join(tmpdir(), "flame-author-proxy-"));
try {
  const frozen = freezeAuthorSource(plugin, values.revision);
  const { revision } = frozen;
  await frozen.materializePlugin(output);
  const plan = await readBuildPlan(output);
  const managed = isManaged(plan);
  const native = isNative(plan);
  if (
    native &&
    (!modulePath ||
      modulePath === "github.com/Tangerg/flame" ||
      modulePath.startsWith("github.com/Tangerg/flame/") ||
      !/^[-a-zA-Z0-9.]+\.[-a-zA-Z0-9.]+\/[a-zA-Z0-9._~/-]+$/.test(modulePath) ||
      modulePath
        .split("/")
        .some((part) => part === "." || part === ".." || part === ""))
  ) {
    throw new Error(
      "native backends require --module-path in the author's namespace",
    );
  }
  if (!native && modulePath !== undefined) {
    throw new Error("--module-path is available for native backend exports");
  }
  const artifacts = await moduleArtifacts({
    revision,
    offline,
    output: join(proxyRoot, "proxy"),
  });
  const writeScript = (source, destination = source) =>
    writeFile(
      join(output, destination),
      frozen.read(`tooling/plugins/${source}`),
    );
  await writeScript("build.mjs");
  const tools = new Set(["github.com/Tangerg/flame/sdk/go/cmd/flame-sdk"]);
  async function rewrite(directory) {
    for (const entry of await readdir(directory, { withFileTypes: true })) {
      const path = join(directory, entry.name);
      if (entry.isDirectory()) {
        await rewrite(path);
      } else if (entry.name.endsWith(".go")) {
        let text = await readFile(path, "utf8");
        text = text.replaceAll(
          `github.com/Tangerg/flame/plugins/${plugin}/`,
          `${modulePath}/`,
        );
        text = text.replaceAll(
          /go run (github\.com\/Tangerg\/flame\/sdk\/go\/cmd\/[a-zA-Z0-9_-]+)/g,
          (_, tool) => {
            tools.add(tool);
            return `go tool ${tool}`;
          },
        );
        if (/go run github\.com\/Tangerg\/flame\//.test(text)) {
          throw new Error(
            `author source retains an unsupported Flame command: ${path}`,
          );
        }
        await writeFile(path, text);
      }
    }
  }
  if (native) {
    await rewrite(join(output, "backend"));
    if (await exists(join(output, "internal"))) {
      await rewrite(join(output, "internal"));
    }
    await prepareGoKit({
      repository: root,
      output,
      artifacts,
      offline,
      modulePath,
      tools: [...tools],
    });
  }
  await prepareDevelopmentTools({
    repository: root,
    output,
    artifacts,
    offline,
  });
  if (managed) {
    await writeScript("author-generate.mjs", "generate.mjs");
    await writeScript("contracts.mjs");
  }
  const component = Boolean(plan.inputs.component);
  let scripts;
  if (component || managed) {
    const builder = "sdk/typescript/build";
    const packageDirectories = [
      "sdk/typescript/client",
      ...(component
        ? [
            "assets/brand",
            "packages/icons",
            "packages/ui",
            "sdk/typescript/component",
          ]
        : []),
      ...(managed ? ["sdk/typescript/backend"] : []),
    ];
    // Ignored build residue is invisible to the Git comparison. Packing in the
    // frozen tree keeps it outside the SDK artifacts.
    const frozenTree = join(output, ".frozen");
    await mkdir(frozenTree);
    await frozen.materialize(
      [
        ...packageDirectories,
        builder,
        "package.json",
        "package-lock.json",
        "plugins/package.json",
        "plugins/tsconfig.json",
        "plugins/backend.tsconfig.json",
      ],
      frozenTree,
    );
    const candidates = await Promise.all(
      packageDirectories.map(async (directory) => ({
        directory: join(frozenTree, directory),
        manifest: JSON.parse(
          await readFile(join(frozenTree, directory, "package.json"), "utf8"),
        ),
      })),
    );
    await linkDependencies(
      frozenTree,
      candidates.map(({ directory, manifest }) => ({ directory, ...manifest })),
    );
    const lock = JSON.parse(
      await readFile(join(frozenTree, "package-lock.json"), "utf8"),
    );
    const rootManifest = JSON.parse(
      await readFile(join(frozenTree, "package.json"), "utf8"),
    );
    const contracts = await contractSources(output, plan);
    const { dependencies, devDependencies, packages, hasTests } =
      await authorDependencies({
        source: output,
        entries: [
          ...Object.values(plan.inputs),
          ...contracts.map(({ source }) => source),
        ],
        manifest: JSON.parse(
          await readFile(join(frozenTree, "plugins/package.json"), "utf8"),
        ),
        lock,
        packages: candidates,
        required: [
          ...(component ? ["@flame/component-sdk"] : []),
          ...(managed ? ["@flame/backend-sdk"] : []),
        ],
      });
    const compiler = await packConsumerDependency(
      join(frozenTree, builder),
      output,
    );
    devDependencies[compiler.manifest.name] = compiler.resolved;
    const packedDependencies = [compiler];
    for (const {
      directory: packageDirectory,
      manifest,
      development,
    } of packages) {
      if (manifest.scripts?.build) {
        run("npm", ["run", "build"], packageDirectory, process.env, true);
      }
      const artifact = await packConsumerDependency(packageDirectory, output);
      (development ? devDependencies : dependencies)[manifest.name] =
        artifact.resolved;
      packedDependencies.push(artifact);
    }
    const version = (name) => {
      const entry = lock.packages[`node_modules/${name}`];
      if (!entry?.version) throw new Error(`root lock has no selected ${name}`);
      return entry.version;
    };
    for (const name of [
      "typescript",
      "@types/react",
      "@types/react-dom",
      "@types/node",
      "rolldown",
      ...(hasTests ? ["vitest"] : []),
    ]) {
      devDependencies[name] = version(name);
    }
    scripts = {
      ...(managed ? { generate: "node generate.mjs" } : {}),
      typecheck:
        managed && component
          ? "tsc --noEmit && tsc -p backend.tsconfig.json"
          : "tsc --noEmit",
      ...(hasTests ? { test: "node test-sources.mjs" } : {}),
      package: "node build.mjs --source .",
    };
    const consumer = {
      name: `${plugin}-author`,
      private: true,
      type: "module",
      scripts,
      dependencies,
      devDependencies,
      overrides: rootManifest.overrides,
      devEngines: rootManifest.devEngines,
    };
    await writeFile(join(output, ".npmrc"), frozen.read(".npmrc"));
    await writeFile(
      join(output, "package.json"),
      JSON.stringify(consumer, null, 2) + "\n",
    );
    await writeFile(
      join(output, "package-lock.json"),
      JSON.stringify(
        createConsumerLock(lock, consumer, packedDependencies),
        null,
        2,
      ) + "\n",
    );
    for (const [source, destination, include] of [
      [
        component ? "tsconfig.json" : "backend.tsconfig.json",
        "tsconfig.json",
        component ? "component" : "backend",
      ],
      ...(managed && component
        ? [["backend.tsconfig.json", "backend.tsconfig.json", "backend"]]
        : []),
    ]) {
      const config = JSON.parse(
        await readFile(join(frozenTree, "plugins", source), "utf8"),
      );
      config.include = [include];
      await writeFile(
        join(output, destination),
        JSON.stringify(config, null, 2) + "\n",
      );
    }
    // Every packing input has been consumed; drop the frozen tree before the
    // author project's own install so it never ships inside the release.
    await rm(frozenTree, { recursive: true, force: true });
    run(
      "npm",
      ["install", "--ignore-scripts", ...(offline ? ["--offline"] : [])],
      output,
    );
    const author = await realpath(output);
    for (const name of Object.keys(dependencies)) {
      if (
        !(await realpath(join(output, "node_modules", name))).startsWith(
          author + sep,
        )
      ) {
        throw new Error(`author dependency escapes its own project: ${name}`);
      }
    }
    run("npm", ["run", "typecheck"], output);
    if (managed) run("npm", ["run", "generate"], output);
    if (hasTests) {
      const node = await stageNode({
        os: process.platform,
        arch: process.arch === "x64" ? "amd64" : process.arch,
        output: join(output, "tools"),
        offline,
        release: JSON.parse(frozen.read(nodeReleasePath)),
      });
      await writeFile(
        join(output, "test-sources.mjs"),
        `import { execFileSync } from "node:child_process";\nimport { fileURLToPath } from "node:url";\nexecFileSync(fileURLToPath(new URL(${JSON.stringify(relative(author, node).split(sep).join("/"))}, import.meta.url)), [fileURLToPath(new URL("./node_modules/vitest/vitest.mjs", import.meta.url)), "run", "backend", "contracts", "component"], { cwd: fileURLToPath(new URL("./", import.meta.url)), stdio: "inherit" });\n`,
      );
      run("npm", ["test"], output);
    }
  }
  await writeFile(
    join(output, "README.md"),
    authorReadme({
      plugin,
      revision,
      scripts,
      native: native ? { modulePath, sdk: artifacts.sdk } : undefined,
    }),
  );
  console.log(output);
} catch (error) {
  await rm(output, { recursive: true, force: true });
  throw error;
} finally {
  await rm(proxyRoot, { recursive: true, force: true });
}
