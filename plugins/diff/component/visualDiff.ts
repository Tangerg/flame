import { processFile, type FileDiffMetadata } from "@pierre/diffs";
import { readDiff, type WorkspaceRuntime } from "@flame/runtime-client";
import type { ComparisonMode } from "@flame/runtime-client/wire";

interface FilePatch {
  readonly source: string;
  readonly file: FileDiffMetadata;
}

export type VisualDiff = ReturnType<typeof parseVisualDiff>;

export async function readVisualDiff(
  runtime: Pick<WorkspaceRuntime<"changes">, "content" | "changes">,
  workspaceId: string,
  mode: ComparisonMode,
  signal: AbortSignal,
) {
  const { comparison } = await runtime.changes.list(
    { workspaceId, mode },
    signal,
  );
  return readDiff(runtime, { comparison, format: "unified" }, signal);
}

export function parseVisualDiff(
  diff: Awaited<ReturnType<typeof readVisualDiff>>,
  previous?: { readonly patches: ReadonlyMap<string, FilePatch> },
) {
  const patches = new Map<string, FilePatch>();
  for (const { change, text: source, reason } of diff.files) {
    if (reason) continue;
    if (!source?.startsWith("diff --git "))
      throw new Error("workspace diff: expected a Git file patch");
    const read = previous?.patches.get(change.path);
    const file =
      read?.source === source
        ? read.file
        : processFile(source, {
            isGitDiff: true,
            throwOnError: true,
            disableLineMatching: true,
          });
    if (
      !file ||
      file.name !== change.path ||
      file.prevName !== change.oldPath ||
      patches.has(file.name)
    )
      throw new Error(
        `workspace diff: patch and change disagree for ${change.path}`,
      );
    patches.set(file.name, { source, file });
  }
  return {
    comparison: diff.comparison,
    files: diff.files.map(({ change }) => change),
    patches,
    /** The text patches as Git writes them, ready to apply. */
    patch: [...patches.values()].map(({ source }) => source).join(""),
  };
}
