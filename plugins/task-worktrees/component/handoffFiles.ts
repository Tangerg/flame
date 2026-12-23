import { splitGitFilePatches } from "@flame/component-sdk/git-patch";
import { processFile, type FileDiffMetadata } from "@pierre/diffs";

type FilePatch = {
  source: string;
  type: FileDiffMetadata["type"];
  binary: boolean;
  added: number;
  removed: number;
  hasLines: boolean;
};

export type HandoffFile = {
  path: string;
  previousPath?: string;
  patches: FilePatch[];
};

export function readHandoffFiles(patch: string): HandoffFile[] {
  const files = new Map<string, HandoffFile>();
  for (const source of splitGitFilePatches(patch)) {
    if (!source.startsWith("diff --git "))
      throw new Error("invalid handoff patch");
    const parsed = processFile(source, {
      isGitDiff: true,
      throwOnError: true,
      disableLineMatching: true,
    });
    if (!parsed?.name) throw new Error("handoff patch has no file name");
    const entry: FilePatch = {
      source,
      type: parsed.type,
      binary: source.includes("\nGIT binary patch\n"),
      added: parsed.hunks.reduce(
        (total, hunk) => total + hunk.additionLines,
        0,
      ),
      removed: parsed.hunks.reduce(
        (total, hunk) => total + hunk.deletionLines,
        0,
      ),
      hasLines: parsed.hunks.length > 0,
    };
    const previous = files.get(parsed.name);
    if (previous) {
      // Git describes a file type change as a deletion followed by an addition.
      if (
        previous.patches.length !== 1 ||
        previous.patches[0]?.type !== "deleted" ||
        entry.type !== "new"
      )
        throw new Error("handoff patch repeats a file");
      previous.patches.push(entry);
    } else {
      files.set(parsed.name, {
        path: parsed.name,
        previousPath: parsed.prevName,
        patches: [entry],
      });
    }
  }
  return [...files.values()];
}
