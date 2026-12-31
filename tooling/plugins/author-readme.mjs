const goVendor =
  "GOWORK=off GOTOOLCHAIN=local GOPROXY=off GONOPROXY=none GOFLAGS=-mod=vendor";

export function authorReadme({ plugin, revision, native, scripts }) {
  const paragraphs = [
    `# ${plugin} author project`,
    `Implementation source is frozen at ${revision}.`,
  ];
  const commands = [];
  if (native) {
    const { modulePath, sdk } = native;
    paragraphs.push(
      `The Go backend module is ${modulePath}. It consumes the immutable SDK artifact ${sdk.path}@${sdk.version} from ${sdk.revision}. Use the Go version in go.mod. The vendor directory contains the backend and generation tool dependencies.`,
      "Go generation refreshes package and UI projections from the published contract while preserving its schema names. Change existing contract definitions at their original publisher before regenerating the release.",
    );
    commands.push(`${goVendor} go test ./...`, `${goVendor} go generate ./...`);
  }
  if (scripts) {
    paragraphs.push(
      "Use the Node and npm versions in `package.json` under `devEngines`. Install JavaScript dependencies from the project lock, which references packed public SDKs and registry dependencies.",
    );
    commands.push(
      "npm ci --ignore-scripts",
      ...Object.keys(scripts)
        .filter((name) => name !== "package")
        .map((name) => `npm run ${name}`),
    );
    if (scripts.generate) {
      paragraphs.push(
        "Generation projects the feature contracts named in the package declaration and preserves their schema names. Runtime supplies the Node companion for the packaged backend.",
      );
    }
    if (scripts.test) {
      paragraphs.push("The included Node companion runs the exported tests.");
    }
  }
  const builder = scripts?.package
    ? "npm run package --"
    : "node build.mjs --source .";
  const target = native ? " --os darwin --arch arm64" : "";
  commands.push(
    `${builder} --output /absolute/new/release --archives /absolute/new/archives${target}`,
  );
  paragraphs.push(
    [
      "Run from this directory. Replace the output and archive paths with your own absolute paths.",
      "",
      "```sh",
      ...commands,
      "```",
    ].join("\n"),
    "Install the resulting ZIP through Runtime. After edits, build and explicitly select a new release. Preserve previous installations while they own pending work.",
  );
  return paragraphs.join("\n\n") + "\n";
}
