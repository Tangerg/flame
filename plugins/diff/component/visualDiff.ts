import { processFile, type FileDiffMetadata } from "@pierre/diffs";
import { readDiff, type WorkspaceRuntime } from "@flame/runtime-client";
import type { ComparisonMode } from "@flame/runtime-client/wire";

export type Query = {
  mode: Extract<ComparisonMode, "all" | "base">;
  path?: string;
};

type RenderedFile = {
  readonly source: string;
  readonly file: FileDiffMetadata;
};

let nextRead = 0;

export async function readVisualDiff(
  runtime: Pick<WorkspaceRuntime<"changes">, "content" | "changes">,
  workspaceId: string,
  { mode, path }: Query,
  signal: AbortSignal,
) {
  const listing = runtime.changes.list({ workspaceId, mode }, signal);
  const { comparison } = await listing;
  const changeIds =
    path === undefined
      ? undefined
      : (await listing.autoPagingToArray())
          .filter((change) => change.path === path || change.oldPath === path)
          .map((change) => change.id);
  return readDiff(
    runtime,
    { comparison, changeIds, format: "unified" },
    signal,
  );
}

export function parseVisualDiff(
  diff: Awaited<ReturnType<typeof readVisualDiff>>,
) {
  const rendered = new Map<string, RenderedFile>();
  const readKey = ++nextRead;
  const patches: string[] = [];
  for (const [
    index,
    { change, text: source, reason },
  ] of diff.files.entries()) {
    if (reason) continue;
    if (!source?.startsWith("diff --git "))
      throw new Error("workspace diff: expected a Git file patch");
    const file = processFile(source, {
      cacheKey: `workspace-diff:${readKey}:${index}`,
      isGitDiff: true,
      throwOnError: true,
      disableLineMatching: true,
    });

    if (
      !file ||
      file.name !== change.path ||
      file.prevName !== change.oldPath ||
      rendered.has(file.name)
    )
      throw new Error(
        `workspace diff: patch and change disagree for ${change.path}`,
      );
    rendered.set(file.name, { source, file });
    patches.push(source);
  }
  return {
    comparison: diff.comparison,
    files: diff.files.map(({ change }) => change),
    rendered,
    clipboardPatch: patches.join(""),
    clipboardPartial: patches.length !== diff.files.length,
  };
}
