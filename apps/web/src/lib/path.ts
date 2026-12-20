export function basename(path: string): string {
  return path.replace(/\/+$/, "").split("/").at(-1) || path;
}

export function splitFilePath(path: string): { directory: string; name: string } {
  const trimmed = path.replace(/\/+$/, "");
  const cut = trimmed.lastIndexOf("/");
  if (cut < 0) return { directory: "", name: trimmed || path };
  return { directory: trimmed.slice(0, cut), name: trimmed.slice(cut + 1) };
}

export function fileExtension(path: string): string {
  const name = path.slice(path.lastIndexOf("/") + 1);
  const dot = name.lastIndexOf(".");
  return dot > 0 ? name.slice(dot + 1).toLowerCase() : "";
}

export function absoluteWorkspacePath(cwd: string, path: string): string {
  return path.startsWith("/") ? path : `${cwd.replace(/\/+$/, "")}/${path}`;
}

export function workspaceFilePath(root: string | undefined, path: string): string {
  if (!root || !path.startsWith("/")) return path;
  const prefix = absoluteWorkspacePath(root, "");
  return path.startsWith(prefix) ? path.slice(prefix.length) : path;
}
