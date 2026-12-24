import { type FlameClient } from "@flame/runtime-client";
import { installWorkspaceFocusRefresh } from "@/features/workspace/adapters/workspaceReadObservation";
import { registerWorkspaceDataProviders } from "@/features/workspace/adapters/runtimeDataProviders";
import { definePlugin } from "@/extensions/definePlugin";
import { type WorkspaceOwner } from "@/features/workspace/adapters/workspace";
import { AGENT_SESSIONS } from "@/features/agent/public/services";
export function createWorkspaceBootstrapPlugin(
  workspace: WorkspaceOwner,
  runtimeClient: () => FlameClient,
) {
  return definePlugin({
    name: "flame.builtin.workspace-bootstrap",
    requires: { sessions: AGENT_SESSIONS },
    setup(ctx) {
      registerWorkspaceDataProviders(ctx.contributions, runtimeClient);
      workspace.start(ctx.dependencies.sessions);
      ctx.lifetime.defer(workspace.dispose);
      ctx.lifetime.defer(installWorkspaceFocusRefresh());
    },
  });
}
