import type { RuntimeAccess } from "@/features/connection/public/runtime";
import { paramsInUse, refreshChangedData } from "@/extensions/dataQuery";
import { workspaceFilePath } from "@/lib/path";
import { queryClient } from "@/lib/queryClient";
import type { WorkspaceReadTarget } from "@/features/workspace/application/workspaceEventLoop";

interface FilesInUse {
  workspaceId: string;
  cwd?: string;
  path?: string;
}

function workspaceReadTargets(): WorkspaceReadTarget[] {
  const scopes = new Map<string, Set<string>>();
  for (const { workspaceId, cwd, path = "" } of paramsInUse("workspace") as FilesInUse[]) {
    const paths = scopes.get(workspaceId) ?? new Set<string>();
    const relative = workspaceFilePath(cwd, path);
    if (relative.startsWith("/") || relative.split("/").includes("..")) continue;
    paths.add(relative || ".");
    scopes.set(workspaceId, paths);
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
    refreshChangedData({ topics: ["workspace"] });
  };
  window.addEventListener("focus", refresh);
  document.addEventListener("visibilitychange", refresh);
  return () => {
    window.removeEventListener("focus", refresh);
    document.removeEventListener("visibilitychange", refresh);
  };
}
