import { processFile, type FileDiffMetadata } from "@pierre/diffs";
import { splitGitFilePatches } from "@flame/component-sdk/git-patch";
import type { Diff } from "@flame/runtime-client/wire";

type RenderedFile = {
  readonly source: string;
  readonly file: FileDiffMetadata;
};

let nextRead = 0;

function renderPatches(sources: readonly string[]): Map<string, RenderedFile> {
  const rendered = new Map<string, RenderedFile>();
  const readKey = ++nextRead;
  for (const [index, source] of sources.entries()) {
    if (!source.startsWith("diff --git "))
      throw new Error("workspace diff: expected a Git file patch");
    const file = processFile(source, {
      cacheKey: `workspace-diff:${readKey}:${index}`,
      isGitDiff: true,
      throwOnError: true,
      disableLineMatching: true,
    });
    if (!file)
      throw new Error("workspace diff: file patch produced no metadata");
    if (rendered.has(file.name))
      throw new Error(`workspace diff: patch repeats ${file.name}`);
    rendered.set(file.name, { source, file });
  }
  return rendered;
}

// Manifests retain changes whose patches cannot cross the UTF-8 boundary.
function assertManifestMatches(
  manifest: Extract<Diff, { type: "visual" }>["visual"]["manifest"],
  rendered: ReadonlyMap<string, RenderedFile>,
): void {
  const previewable = manifest.filter((file) => !file.nonUtf8Patch);
  if (rendered.size !== previewable.length)
    throw new Error("workspace diff: patch and manifest cover different files");
  const paths = new Set<string>();
  for (const file of previewable) {
    const parsed = rendered.get(file.path);
    if (
      !parsed ||
      paths.has(file.path) ||
      parsed.file.prevName !== file.previousPath
    )
      throw new Error(
        `workspace diff: patch and manifest disagree for ${file.path}`,
      );
    paths.add(file.path);
  }
}

export function parseVisualDiff(diff: Diff) {
  if (diff.type !== "visual")
    throw new Error("workspace diff: expected the visual projection");
  const { patch, manifest, truncated } = diff.visual;
  if (patch !== "" && manifest.length === 0)
    throw new Error("workspace diff: nonempty patch has no manifest");
  const rendered = renderPatches(splitGitFilePatches(patch));
  assertManifestMatches(manifest, rendered);

  // A visual binary marker cannot recreate its bytes. Copy only complete text patches.
  const copyable = manifest.filter(
    (file) => !file.binary && !file.nonUtf8Patch,
  );
  const allCopyable = copyable.length === manifest.length;
  const clipboardPatch = allCopyable
    ? patch
    : copyable.map((file) => rendered.get(file.path)!.source).join("");
  return {
    diff,
    rendered,
    clipboardPatch,
    clipboardPartial: truncated || !allCopyable,
  };
}
