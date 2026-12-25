import { registerAgentDataProviders } from "@/features/agent/adapters/runtimeDataProviders";
import { type FlameClient } from "@flame/runtime-client";
import { contributeLayout } from "@/extensions/contributeHelpers";
import { type Contributor, definePlugin } from "@/extensions/definePlugin";
import { SteerInputs } from "@/features/agent/ui/SteerInputs";
import { UnconfirmedOpenings } from "@/features/agent/ui/UnconfirmedOpenings";
import { type AgentOwner } from "@/features/agent/adapters/agent";
import { AGENT_SESSIONS } from "@/features/agent/public/services";
import { RUNTIME_STREAM, RUNTIME_SERVER_SCOPE } from "@/features/connection/public/services";
export function createAgentBootstrapPlugin(agent: AgentOwner, runtimeClient: () => FlameClient) {
  return definePlugin({
    name: "flame.builtin.agent-bootstrap",
    requires: { runtime: RUNTIME_STREAM, scope: RUNTIME_SERVER_SCOPE },
    provides: { sessions: AGENT_SESSIONS },
    setup(ctx) {
      contributeAgentSurfaces(ctx.contributions);
      registerAgentDataProviders(ctx.contributions, runtimeClient, ctx.dependencies.runtime.connectionGeneration);
      agent.start();
      ctx.lifetime.defer(agent.dispose);
      return {
        sessions: {
          getActiveSessionId: agent.access.getActiveSessionId,
          getLifecycleSnapshot: agent.access.getAgentSessionLifecycleSnapshot,
          subscribeActiveSessionId: agent.access.subscribeActiveSessionId,
          subscribeLifecycle: agent.access.subscribeAgentSessionLifecycle,
          subscribeDeleted: agent.access.subscribeDeletedAgentSession,
          subscribeDraftOpened: agent.access.subscribeDraftOpened,
          conversationKey: agent.access.conversationKey,
        },
      };
    },
  });
}

// The UI lab composes its own Runtime wiring around these same surfaces.
export function contributeAgentSurfaces(contributions: Contributor) {
  contributeLayout(contributions, "composer.overlay.top", {
    id: "unconfirmed-openings",
    order: 0,
    component: UnconfirmedOpenings,
  });
  contributeLayout(contributions, "composer.overlay.top", {
    id: "steer-inputs",
    order: 1,
    component: SteerInputs,
  });
}
