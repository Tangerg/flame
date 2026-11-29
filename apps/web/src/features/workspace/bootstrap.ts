import { type FlameClient } from "@flame/runtime-client";
import { registerWorkspaceDataProviders } from "@/features/workspace/adapters/runtimeDataProviders";
import { definePlugin } from "@/extensions/definePlugin";
import { type WorkspaceOwner } from "@/features/workspace/adapters/workspace";
import { AGENT_SESSIONS } from "@/features/agent/public/services";
import { RUNTIME_SERVER_SCOPE } from "@/features/connection/public/services";
export function createWorkspaceBootstrapPlugin(
  workspace: WorkspaceOwner,
  runtimeClient: () => FlameClient,
) {
  return definePlugin({
    name: "flame.builtin.workspace-bootstrap",
    requires: { serverScope: RUNTIME_SERVER_SCOPE, sessions: AGENT_SESSIONS },
    setup(ctx) {
      registerWorkspaceDataProviders(ctx.contributions, runtimeClient);
      workspace.start(ctx.dependencies.serverScope, ctx.dependencies.sessions);
      ctx.lifetime.defer(workspace.dispose);
    },
  });
}
