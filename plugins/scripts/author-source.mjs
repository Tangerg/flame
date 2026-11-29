import { rm } from "node:fs/promises";
import { join } from "node:path";
import { root, run } from "../../tooling/repository.mjs";
import { nodeReleasePath } from "../../tooling/node-companion.mjs";

const authorDirectories = [
  "backend",
  "internal",
  "component",
  "contracts",
  "package",
];

export function freezeAuthorSource(plugin, requestedRevision) {
  const directory = `plugins/${plugin}`;
  const revision = run(
    "git",
    [
      "rev-parse",
      "--verify",
      "--end-of-options",
      `${requestedRevision}^{commit}`,
    ],
    root,
    process.env,
    true,
  )
    .toString()
    .trim();
  const inputs = [
    directory,
    "plugins/scripts",
    "plugins/tsconfig.json",
    "plugins/backend.tsconfig.json",
    "plugins/package.json",
    "assets/brand",
    "tooling",
    "packages/icons",
    "packages/ui",
    "packages/runtime-client",
    "packages/component-sdk",
    "packages/backend-sdk",
    nodeReleasePath,
    "package.json",
    "package-lock.json",
    "go.work",
    "module-candidates.json",
    "packages/go-sdk",
    "runtime",
    "plugins/go.mod",
    "plugins/go.sum",
    "examples/plugins/reviews/backend/go.mod",
  ];
  try {
    run(
      "git",
      ["diff", "--exit-code", "--quiet", revision, "--", ...inputs],
      root,
      process.env,
      true,
    );
  } catch (error) {
    if (error.status !== 1) throw error;
    throw new Error(
      "author export requires source frozen in the selected commit",
    );
  }
  if (
    run(
      "git",
      ["ls-files", "--others", "--exclude-standard", "--", ...inputs],
      root,
      process.env,
      true,
    )
      .toString()
      .trim()
  )
    throw new Error(
      "author export requires all maintained source to be frozen before packing",
    );

  const read = (path) =>
    run("git", ["show", `${revision}:${path}`], root, process.env, true);

  async function materialize(paths, output, stripComponents = 0) {
    const tarball = join(output, ".source.tar");
    run(
      "git",
      [
        "archive",
        "--format=tar",
        `--output=${tarball}`,
        revision,
        "--",
        ...paths,
      ],
      root,
      process.env,
      true,
    );
    run(
      "tar",
      ["-xf", tarball, "-C", output, `--strip-components=${stripComponents}`],
      root,
      process.env,
      true,
    );
    await rm(tarball);
  }

  async function materializePlugin(output) {
    const allowed = new Set(
      authorDirectories.map((name) => `${directory}/${name}`),
    );
    const paths = run(
      "git",
      ["ls-tree", "-d", "--name-only", revision, `${directory}/`],
      root,
      process.env,
      true,
    )
      .toString()
      .trim()
      .split("\n")
      .filter((path) => allowed.has(path));
    if (!paths.includes(`${directory}/package`))
      throw new Error(`the frozen commit has no package for ${plugin}`);
    await materialize(paths, output, 2);
  }

  return { revision, read, materialize, materializePlugin };
}
