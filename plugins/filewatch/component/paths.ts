export const MAX_PATHS = 32;

export type PathProblem =
  { kind: "outside"; path: string } | { kind: "many"; count: number };

// The backend takes clean paths inside the folder. A pasted absolute path counts
// when it leads there.
function relativePath(entered: string, folder: string): string | undefined {
  const inside =
    entered === folder || entered.startsWith(`${folder}/`)
      ? entered.slice(folder.length + 1)
      : entered;
  if (inside.startsWith("/")) return;
  const parts: string[] = [];
  for (const part of inside.split("/")) {
    if (part === "..") {
      if (parts.pop() === undefined) return;
    } else if (part && part !== ".") {
      parts.push(part);
    }
  }
  return parts.join("/") || ".";
}

/** One path a line. */
export function readPaths(
  text: string,
  folder: string,
): { paths: string[] } | { problem: PathProblem } {
  const paths = new Set<string>();
  for (const line of text.split("\n")) {
    const entered = line.trim();
    if (!entered) continue;
    const path = relativePath(entered, folder);
    if (path === undefined) {
      return { problem: { kind: "outside", path: entered } };
    }
    paths.add(path);
  }
  if (paths.size > MAX_PATHS) {
    return { problem: { kind: "many", count: paths.size } };
  }
  return { paths: [...paths] };
}
