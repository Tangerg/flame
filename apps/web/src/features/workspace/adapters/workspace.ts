import { type FlameClient } from "@flame/runtime-client";
import { type Navigator } from "@/lib/navigation";
import { type ClientHost } from "@/platform/host";
import { type AgentSessions } from "@/features/agent/public/services";
import { type RuntimeServerScope } from "@/features/connection/public/services";
import { type WorkspaceAccess } from "@/features/workspace/application/workspaceAccess";
import { createContextDockStore } from "@/features/workspace/adapters/contextDockStore";
import { createShellLayoutStore } from "@/features/workspace/adapters/shellLayoutStore";
import { createWorkspaceNavigation } from "@/features/workspace/adapters/navigationStatePort";
import { createLocalWorkspaceActions } from "@/features/workspace/adapters/localWorkspaceActions";
import { runtimeWorkspaceErrorClassifier } from "@/features/workspace/adapters/runtimeWorkspaceErrorClassifier";
import { TaskWorktreeCommands } from "@/features/workspace/application/taskWorktreeCommands";
export function createWorkspace(
  client: () => FlameClient,
  navigation: Navigator,
  host: Pick<ClientHost, "openPath" | "revealPath">,
  canAccessLocalWorkspace: () => boolean,
) {
  const dock = createContextDockStore();
  const layout = createShellLayoutStore();
  const navigationState = createWorkspaceNavigation(navigation, dock, layout);
  const worktrees = () => client().workspaces.tasks;
  const taskWorktreeCommands = new TaskWorktreeCommands(worktrees);
  const access: WorkspaceAccess = {
    navigation: navigationState,
    local: createLocalWorkspaceActions(host, canAccessLocalWorkspace),
    errors: runtimeWorkspaceErrorClassifier,
    taskWorktreeCommands,
    taskWorktrees: worktrees,
  };
  let unbindRuntime: (() => void) | null = null;
  let disposed = false;
  return {
    access,
    dock,
    layout,
    start(scope: RuntimeServerScope, sessions: AgentSessions) {
      if (disposed) throw new Error("Workspace is disposed");
      if (unbindRuntime) return;
      const unbindSessions = navigationState.bindSessions(sessions);
      taskWorktreeCommands.replaceTarget();
      const unsubscribe = scope.subscribeReplacement(taskWorktreeCommands.replaceTarget);
      unbindRuntime = () => {
        unbindSessions();
        unsubscribe();
        taskWorktreeCommands.retireTarget();
      };
    },
    dispose() {
      if (disposed) return;
      disposed = true;
      navigationState.dispose();
      unbindRuntime?.();
      unbindRuntime = null;
      dock.store.setState({ inspection: null });
    },
  };
}
export type WorkspaceOwner = ReturnType<typeof createWorkspace>;
