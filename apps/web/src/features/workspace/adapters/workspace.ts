import { type Navigator } from "@/lib/navigation";
import { installedViewReference } from "@flame/component-sdk/view-reference";
import { type ClientHost } from "@/platform/host";
import { type AgentSessions } from "@/features/agent/public/services";
import { type WorkspaceAccess } from "@/features/workspace/application/workspaceAccess";
import { createContextDockStore } from "@/features/workspace/adapters/contextDockStore";
import { createShellLayoutStore } from "@/features/workspace/adapters/shellLayoutStore";
import { createWorkspaceNavigation } from "@/features/workspace/adapters/navigationStatePort";
import { createLocalWorkspaceActions } from "@/features/workspace/adapters/localWorkspaceActions";
import { runtimeWorkspaceErrorClassifier } from "@/features/workspace/adapters/runtimeWorkspaceErrorClassifier";
export function createWorkspace(
  navigation: Navigator,
  host: Pick<
    ClientHost,
    "kind" | "openPath" | "revealPath" | "openTerminal" | "openBrowserPreview"
  >,
  canAccessLocalWorkspace: () => boolean,
) {
  const dock = createContextDockStore();
  const layout = createShellLayoutStore();
  const navigationState = createWorkspaceNavigation(
    navigation,
    dock,
    layout,
    (view, target, source) =>
      host.kind === "desktop"
        ? installedViewReference(view, target, source)
        : navigation.href({
            session: "",
            view,
            dock: null,
            settings: null,
            subagent: null,
            target,
            source: source ?? null,
          }),
  );
  const access: WorkspaceAccess = {
    navigation: navigationState,
    local: createLocalWorkspaceActions(host, canAccessLocalWorkspace),
    errors: runtimeWorkspaceErrorClassifier,
  };
  let unbindSessions: (() => void) | null = null;
  let disposed = false;
  return {
    access,
    dock,
    layout,
    start(sessions: AgentSessions) {
      if (disposed) throw new Error("Workspace is disposed");
      if (!unbindSessions) unbindSessions = navigationState.bindSessions(sessions);
    },
    dispose() {
      if (disposed) return;
      disposed = true;
      navigationState.dispose();
      unbindSessions?.();
      unbindSessions = null;
      dock.store.setState({ inspection: null });
    },
  };
}
export type WorkspaceOwner = ReturnType<typeof createWorkspace>;
