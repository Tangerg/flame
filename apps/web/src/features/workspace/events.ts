import type { AgentAccess } from "@/features/agent/public/agent";
import type { RuntimeAccess } from "@/features/connection/public/runtime";
import type { FlameClient } from "@flame/runtime-client";
import { definePlugin } from "@/extensions/definePlugin";
import { READY_HANDLER } from "@/extensions/lifecycle";
import {
  refreshWorkspaceReadModels,
  replaceWorkspaceReadModels,
  replaceWorkspaceServerScope,
  retireWorkspaceReadModels,
} from "@/features/workspace/adapters/queryInvalidation";
import { subscribeRuntimeWorkspaceEvents } from "@/features/workspace/adapters/runtimeWorkspaceEvents";
import { startWorkspaceEventSubscription } from "@/features/workspace/application/workspaceEventLoop";
import { subscribeWorkspaceReadTargets } from "@/features/workspace/adapters/workspaceReadObservation";
import { RUNTIME_SERVER_SCOPE, RUNTIME_STREAM } from "@/features/connection/public/services";

export function createWorkspaceEventsPlugin(
  agentAccess: AgentAccess,
  capabilities: RuntimeAccess["capabilities"],
  runtimeClient: () => FlameClient,
) {
  return definePlugin({
    name: "flame.builtin.workspace-events",
    requires: {
      runtime: RUNTIME_STREAM,
      serverScope: RUNTIME_SERVER_SCOPE,
    },
    setup(ctx) {
      ctx.lifetime.defer(
        ctx.dependencies.serverScope.subscribeReplacement(
          replaceWorkspaceServerScope.bind(null, agentAccess),
        ),
      );
      ctx.contributions.add(READY_HANDLER, () => {
        ctx.lifetime.defer(
          startWorkspaceEventSubscription({
            stream: ctx.dependencies.runtime,
            retireReadModels: retireWorkspaceReadModels.bind(null, agentAccess),
            subscribeReadTargets: (update) => subscribeWorkspaceReadTargets(capabilities, update),
            subscribeRuntime: (reads, signal) =>
              subscribeRuntimeWorkspaceEvents(runtimeClient, reads, signal),
            refreshChanged: refreshWorkspaceReadModels.bind(null, agentAccess),
            invalidateAll: replaceWorkspaceReadModels.bind(null, agentAccess),
            reportWatchFailure: (error) =>
              console.warn("[workspace-events] file observation failed:", error),
          }),
        );
      });
    },
  });
}
