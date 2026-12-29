import { processFile, type FileDiffMetadata } from "@pierre/diffs";
import { readDiff, type WorkspaceRuntime } from "@flame/runtime-client";
import type { ComparisonMode } from "@flame/runtime-client/wire";

interface FilePatch extends Pick<
  FileDiffMetadata,
  "hunks" | "deletionLines" | "additionLines"
> {
  readonly source: string;
}

function readPatch(source: string): FilePatch {
  const parsed = processFile(source, {
    isGitDiff: true,
    throwOnError: true,
    disableLineMatching: true,
  });
  if (!parsed) throw new Error("workspace diff: patch has no file");
  const { hunks, deletionLines, additionLines } = parsed;
  return { source, hunks, deletionLines, additionLines };
}

export type VisualDiff = ReturnType<typeof parseVisualDiff>;

export const readVisualDiff = (
  runtime: Pick<WorkspaceRuntime<"changes">, "content" | "changes">,
  workspaceId: string,
  mode: ComparisonMode,
  signal: AbortSignal,
) => readDiff(runtime, { workspaceId, mode, format: "unified" }, signal);

export function parseVisualDiff(
  diff: Awaited<ReturnType<typeof readVisualDiff>>,
  previous?: { readonly patches: ReadonlyMap<string, FilePatch> },
) {
  const patches = new Map<string, FilePatch>();
  for (const { change, text: source, reason } of diff.files) {
    if (reason) continue;
    if (!source?.startsWith("diff --git ")) {
      throw new Error("workspace diff: expected a Git file patch");
    }
    const read = previous?.patches.get(change.path);
    patches.set(
      change.path,
      read?.source === source ? read : readPatch(source),
    );
  }
  return {
    comparison: diff.comparison,
    files: diff.files.map(({ change }) => change),
    patches,
    /** The text patches as Git writes them, ready to apply. */
    patch: [...patches.values()].map(({ source }) => source).join(""),
  };
}
