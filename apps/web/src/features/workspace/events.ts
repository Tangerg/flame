import { type AgentAccess } from "@/features/agent/public/agent";
import { type RuntimeAccess } from "@/features/connection/public/runtime";
import { type FlameClient } from "@flame/runtime-client";
import { definePlugin } from "@/extensions/definePlugin";
import { READY_HANDLER } from "@/extensions/lifecycle";
import { AGENT_SESSIONS } from "@/features/agent/public/services";
import { installFolderIndexRefresh } from "@/features/workspace/adapters/folderIndexRefresh";
import {
  invalidateWorkspaceEvent,
  replaceWorkspaceReadModels,
  replaceWorkspaceServerScope,
  retireWorkspaceReadModels,
} from "@/features/workspace/adapters/queryInvalidation";
import {
  canSubscribeWorkspaceEvents,
  resolveRuntimeWorkspaceWatch,
  subscribeRuntimeWorkspaceEvents,
} from "@/features/workspace/adapters/runtimeWorkspaceEvents";
import {
  resolveActiveSessionWorkspaceCwd,
  subscribeWorkspaceCwdInputs,
} from "@/features/workspace/adapters/sessionWorkspaceCwd";
import { createWorkspaceEventLoop } from "@/features/workspace/application/workspaceEventLoop";
import { startWorkspaceEventSubscription } from "@/features/workspace/application/workspaceEventSubscription";
import {
  installWorkspaceFocusRefresh,
  subscribeWorkspaceReadTargets,
  workspaceReadTargets,
} from "@/features/workspace/adapters/workspaceReadObservation";
import { RUNTIME_SERVER_SCOPE, RUNTIME_STREAM } from "@/features/connection/public/services";
export function createWorkspaceEventsPlugin(
  agentAccess: AgentAccess,
  runtimeAccess: RuntimeAccess,
  runtimeClient: () => FlameClient,
) {
  return definePlugin({
    name: "flame.builtin.workspace-events",
    requires: {
      runtime: RUNTIME_STREAM,
      serverScope: RUNTIME_SERVER_SCOPE,
      sessions: AGENT_SESSIONS,
    },
    setup(ctx) {
      const loop = createWorkspaceEventLoop({
        subscribeRuntime: (signal) =>
          subscribeRuntimeWorkspaceEvents(runtimeAccess, runtimeClient, signal),
        resolveWatch: (target, signal) =>
          resolveRuntimeWorkspaceWatch(runtimeAccess, runtimeClient, target, signal),
        handleEvent: invalidateWorkspaceEvent.bind(null, agentAccess),
        invalidateAll: replaceWorkspaceReadModels.bind(null, agentAccess),
        reportDisconnect: (connectionGeneration) => {
          ctx.dependencies.runtime.reportConnectionLoss(connectionGeneration);
        },
        reportWatchFailure: (error) =>
          console.warn("[workspace-events] file observation failed:", error),
      });

      ctx.lifetime.defer(installFolderIndexRefresh());
      ctx.lifetime.defer(installWorkspaceFocusRefresh());
      ctx.lifetime.defer(
        ctx.dependencies.serverScope.subscribeReplacement(
          replaceWorkspaceServerScope.bind(null, agentAccess),
        ),
      );
      ctx.contributions.add(READY_HANDLER, () => {
        ctx.lifetime.defer(
          startWorkspaceEventSubscription({
            canSubscribe: canSubscribeWorkspaceEvents.bind(null, runtimeAccess),
            connectionGeneration: ctx.dependencies.runtime.connectionGeneration,
            subscribeConnection: ctx.dependencies.runtime.subscribeConnection,
            retireReadModels: retireWorkspaceReadModels.bind(null, agentAccess),
            resolveWorkspaceCwd: (signal) =>
              resolveActiveSessionWorkspaceCwd(ctx.dependencies.sessions, signal),
            reportResolutionError: (error) =>
              console.warn("[workspace-events] target resolution failed:", error),
            subscribeWorkspaceCwdInputs: (onChange) =>
              subscribeWorkspaceCwdInputs(ctx.dependencies.sessions, onChange),
            readTargets: workspaceReadTargets,
            subscribeReadTargets: subscribeWorkspaceReadTargets,
            loop,
          }),
        );
      });
    },
  });
}
