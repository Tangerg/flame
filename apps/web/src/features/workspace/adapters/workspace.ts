import { EMPTY_LOCATION, type Navigator } from "@/lib/navigation";
import type { ClientHost } from "@/platform/host";
import type { AgentSessions } from "@/features/agent/public/services";
import type { WorkspaceAccess } from "@/features/workspace/application/workspaceAccess";
import { createContextDockStore } from "./contextDockStore";
import { createShellLayoutStore } from "./shellLayoutStore";
import { createWorkspaceNavigation } from "./navigationStatePort";
import { createLocalWorkspaceActions } from "./localWorkspaceActions";
import { runtimeWorkspaceErrorClassifier } from "./runtimeWorkspaceErrorClassifier";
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
    host.kind === "desktop" ? undefined : new URL(navigation.href(EMPTY_LOCATION)),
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
