import type { DiffLineRange } from "@flame/ui";
import type { ChangedFile } from "./operations";

/** GitHub gives the hunks of a file alone. A review reads whole Git patches. */
export function gitPatch({
  path,
  previousPath = path,
  status,
  patch,
}: ChangedFile): string | undefined {
  if (!patch) return;
  const added = status === "added";
  const removed = status === "removed";
  return [
    `diff --git a/${previousPath} b/${path}`,
    ...(added ? ["new file mode 100644"] : []),
    ...(removed ? ["deleted file mode 100644"] : []),
    ...(status === "renamed"
      ? [`rename from ${previousPath}`, `rename to ${path}`]
      : []),
    `--- ${added ? "/dev/null" : `a/${previousPath}`}`,
    `+++ ${removed ? "/dev/null" : `b/${path}`}`,
    patch,
    "",
  ].join("\n");
}

const HUNK = /^@@ -(\d+)(?:,(\d+))? \+(\d+)(?:,(\d+))? @@/gm;

/** Whether one of the hunks holds the line. */
export function showsLine(
  patch: string,
  side: DiffLineRange["side"],
  line: number,
): boolean {
  return [...patch.matchAll(HUNK)].some((hunk) => {
    const [start, count = "1"] =
      side === "before" ? hunk.slice(1, 3) : hunk.slice(3, 5);
    const offset = line - Number(start);
    return offset >= 0 && offset < Number(count);
  });
}
