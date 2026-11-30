import {
  isWorkspaceResolving,
  resolvedWorkspaceCwd,
  useActiveSessionWorkspace,
} from "@/features/agent/public/session";
import { useRuntimeCapability } from "@/features/connection/public/capabilities";
import {
  type WorkspaceFileChange,
  useWorkspaceFileChanges,
} from "@/features/workspace/application/workspaceQueries";
export function useChangedFiles(): WorkspaceFileChange[] | undefined {
  const gitEnabled = useRuntimeCapability("git");
  const workspace = useActiveSessionWorkspace();
  const cwd = resolvedWorkspaceCwd(workspace);
  return useWorkspaceFileChanges(
    gitEnabled && !isWorkspaceResolving(workspace) ? { cwd } : undefined,
  ).data;
}
