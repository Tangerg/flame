/** Files of workspaces that were read: one file, or the listing of a folder. */
interface FilesRead {
  readonly workspaceId: string;
  readonly cwd?: string;
  readonly path?: string;
}

/** Where files have changed. A list that is empty or missing leaves it open. */
interface ChangedFiles {
  readonly workspaceIds?: readonly string[];
  readonly paths?: readonly string[];
}

export function isWorkspaceAffected(
  { workspaceId }: Pick<FilesRead, "workspaceId">,
  { workspaceIds }: ChangedFiles,
): boolean {
  return !workspaceIds?.length || workspaceIds.includes(workspaceId);
}

/** A file changes with itself and with the folders around it. */
export function isFileAffected(read: FilesRead, changed: ChangedFiles): boolean {
  return isWorkspaceAffected(read, changed) && isNear(read, changed, isAtOrBelow);
}

/** A listing changes with what lies below it too. */
export function isListingAffected(read: FilesRead, changed: ChangedFiles): boolean {
  return (
    isWorkspaceAffected(read, changed) &&
    isNear(read, changed, (path, change) => isAtOrBelow(path, change) || isAtOrBelow(change, path))
  );
}

function isNear(
  { path = ".", cwd }: FilesRead,
  { paths }: ChangedFiles,
  isAffected: (path: string, change: string) => boolean,
): boolean {
  if (!paths?.length) return true;
  const read = relativePath(path, cwd);
  const changes = paths.map((change) => relativePath(change, cwd));
  // What lies outside the folder cannot be compared with it.
  if (read === undefined || changes.includes(undefined)) return true;
  return changes.some((change) => change !== undefined && isAffected(read, change));
}

function relativePath(path: string, root?: string): string | undefined {
  if (root && path.startsWith(`${root}/`)) path = path.slice(root.length + 1);
  if (path.startsWith("/") || path.split("/").includes("..")) return undefined;
  return (
    path
      .split("/")
      .filter((part) => part && part !== ".")
      .join("/") || "."
  );
}

function isAtOrBelow(path: string, parent: string): boolean {
  return parent === "." || path === parent || path.startsWith(`${parent}/`);
}
