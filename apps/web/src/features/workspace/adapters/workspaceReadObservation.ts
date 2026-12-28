import type { RuntimeAccess } from "@/features/connection/public/runtime";
import { workspaceFilePath } from "@/lib/path";

import { queryClient, replaceCachedRead } from "@/lib/queryClient";
import {
  WORKSPACE_CHECKOUT_KEY,
  WORKSPACE_LIST_FILES_KEY,
  WORKSPACE_READ_FILE_KEY,
  WORKSPACE_FILES_CHANGED_KEY,
} from "@/features/workspace/application/workspaceQueries";
import { type WorkspaceReadTarget } from "@/features/workspace/application/workspaceEventLoop";

const observedReads = new Set([
  WORKSPACE_READ_FILE_KEY,
  WORKSPACE_LIST_FILES_KEY,
  WORKSPACE_FILES_CHANGED_KEY,
  WORKSPACE_CHECKOUT_KEY,
]);

function workspaceReadTargets(): WorkspaceReadTarget[] {
  const scopes = new Map<string, Set<string>>();
  for (const query of queryClient.getQueryCache().getAll()) {
    const [key, value] = query.queryKey;
    if (typeof key !== "string" || !observedReads.has(key) || !query.isActive()) continue;
    const params = value as { workspaceId: string; cwd?: string; path?: string } | undefined;
    if (!params?.workspaceId) continue;
    const paths = scopes.get(params.workspaceId) ?? new Set<string>();
    const relative = workspaceFilePath(params.cwd, params.path ?? "");
    if (relative.startsWith("/") || relative.split("/").includes("..")) continue;
    paths.add(relative || ".");
    scopes.set(params.workspaceId, paths);
  }
  return [...scopes]
    .sort(([a], [b]) => a.localeCompare(b))
    .map(([workspaceId, paths]) => ({
      workspaceId,
      paths: paths.has(".") ? [] : [...paths].sort(),
    }));
}

// Capabilities and reads can both be present before this connection starts listening.
export function subscribeWorkspaceReadTargets(
  capabilities: RuntimeAccess["capabilities"],
  update: (reads: readonly WorkspaceReadTarget[]) => void,
): () => void {
  if (!capabilities.hasCapability("fileWatch")) return () => {};
  let previous: string | undefined;
  const publish = () => {
    const reads = workspaceReadTargets();
    const key = JSON.stringify(reads);
    if (previous === key) return;
    previous = key;
    update(reads);
  };
  publish();
  return queryClient.getQueryCache().subscribe(publish);
}

export function installWorkspaceFocusRefresh(): () => void {
  const refresh = () => {
    if (document.visibilityState === "hidden") return;
    void replaceCachedRead({
      predicate: (query) => observedReads.has(query.queryKey[0] as string),
    });
  };
  window.addEventListener("focus", refresh);
  document.addEventListener("visibilitychange", refresh);
  return () => {
    window.removeEventListener("focus", refresh);
    document.removeEventListener("visibilitychange", refresh);
  };
}
