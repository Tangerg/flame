import type { DiffFile, FileChange } from "@flame/runtime-client/wire";
import type { ReviewFile } from "@flame/ui";
import type { Translate } from "./translate";

function statusOf(
  { kind, nonUtf8, binary }: FileChange,
  isReadable: boolean,
  t: Translate,
) {
  if (kind === "conflict") return t("common.file.conflict");
  if (kind === "deleted") return t("common.file.deleted");
  if (nonUtf8) return t("common.file.unreadable");
  if (binary) return t("common.file.binary");
  if (kind === "added" || kind === "untracked") return t("common.file.added");
  if (!isReadable && kind === "modified") return t("common.file.sameLines");
}

export function workspaceReviewFile(
  { change, text }: DiffFile,
  t: Translate,
): ReviewFile {
  const { path, oldPath, kind, addedLines, deletedLines } = change;
  const patch = text?.includes("\n@@ ") ? text : undefined;
  return {
    path,
    patch,
    onlySide:
      kind === "deleted"
        ? "before"
        : kind === "added" || kind === "untracked"
          ? "after"
          : undefined,
    collapsed: kind === "deleted",
    status: statusOf(change, patch !== undefined, t),
    added: addedLines,
    removed: deletedLines,
    previous: oldPath
      ? { path: oldPath, label: t("common.file.renamed") }
      : undefined,
  };
}
