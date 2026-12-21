import type { DraftPart } from "@/features/agent/public/contentBlock";
import { resolveAgentRunStartOptions } from "@/features/agent/public/runOptions";
import { type AgentDependencies } from "./agentDependencies";
import { invalidateAgentSessions } from "./session/sessionQueries";
import { createSession } from "./session/createSession";
import {
  activeAgentConversation,
  rollbackSessionFromMessage,
  regenerateSessionRun,
} from "./session/historyActions";
import { forkSession } from "./session/forkSession";
import { synchronizeRewrittenSessionView } from "./session/synchronizeRewrittenSessionView";
import { synchronizeMountedAgentSessions } from "./session/refreshSessionProjection";
import { stepActiveAgentSession } from "./session/stepSession";
import { cancelSessionRun, stopCurrentRootRun } from "./run/runCommands";
import { retrySteerInput } from "./input/steering";
import { forgetRules, setApprovalMode, setPlanMode } from "./approvalPolicy";
import { submitPendingApproval } from "./hitl/submitPendingApproval";
import { loadEarlierSessionHistory } from "./session/earlierHistory";

export function createAgentAccess(dependencies: AgentDependencies) {
  const selectStarted = (sessionId: string, origin: string) => {
    invalidateAgentSessions([sessionId]);
    if (dependencies.state.getActiveSessionId() === origin)
      dependencies.state.selectSession(sessionId);
  };
  return {
    closeActiveAgentSession(): boolean {
      const id = dependencies.state.getActiveSessionId();
      if (!id) return false;
      dependencies.state.closeSession(id);
      return true;
    },
    async openExistingAgentSession(
      id: string,
      signal: AbortSignal,
      options?: { readonly refreshHistory?: boolean },
    ) {
      if (signal.aborted) return "superseded";
      if (options?.refreshHistory) invalidateAgentSessions([id]);
      const opened = await dependencies.state.selectExistingSession(
        id,
        signal,
        async (reading) => (await dependencies.runtime.loadSessionSummary(id, reading)) !== null,
      );
      if (opened === "opened" && options?.refreshHistory && !signal.aborted)
        await synchronizeRewrittenSessionView(dependencies, id);
      return opened;
    },
    getAgentSessionLifecycleSnapshot: dependencies.state.getLifecycleSnapshot.bind(
      dependencies.state,
    ),
    getActiveSessionId: dependencies.state.getActiveSessionId.bind(dependencies.state),
    selectAgentSession: dependencies.state.selectSession.bind(dependencies.state),
    subscribeAgentSessionLifecycle: dependencies.state.subscribeLifecycle.bind(dependencies.state),
    subscribeDeletedAgentSession: dependencies.state.subscribeDeletedSession.bind(
      dependencies.state,
    ),
    subscribeActiveSessionId: dependencies.state.subscribeActiveSessionId.bind(dependencies.state),
    createSession: createSession.bind(undefined, dependencies),
    activeAgentConversation: activeAgentConversation.bind(undefined, dependencies),
    loadEarlierSessionHistory: loadEarlierSessionHistory.bind(undefined, dependencies),
    forkAgentSession: (sessionId: string, fromRunId?: string) =>
      forkSession(dependencies, { sessionId, fromRunId }),
    pendingHistory(sessionId: string) {
      const owner = dependencies.commands.current();
      return dependencies.runtime.pendingHistory(sessionId).map((original) => ({
        ...original,
        recover: async () => {
          owner.assertCurrent();
          const result = await owner.run(original.recover);
          owner.assertCurrent();
          if (result.forkedId) {
            invalidateAgentSessions([result.forkedId]);
            if (dependencies.state.getActiveSessionId() === sessionId)
              dependencies.state.selectSession(result.forkedId);
          } else {
            void synchronizeRewrittenSessionView(dependencies, sessionId).catch(
              (error: unknown) => {
                if (owner.isCurrent())
                  console.error("Unable to refresh the recovered session", error);
              },
            );
          }
          return result;
        },
      }));
    },
    subscribePending: dependencies.runtime.subscribePending.bind(dependencies.runtime),
    captureFirstInput(input: DraftPart[]) {
      const owner = dependencies.commands.current();
      const options = resolveAgentRunStartOptions("");
      return (workspaceId: string) => {
        if (!owner.isCurrent() || dependencies.state.getActiveSessionId()) return null;
        return owner
          .run(() => dependencies.runtime.startInWorkspace(workspaceId, input, options))
          .then((result) => {
            if (result.status === "accepted" && owner.isCurrent())
              selectStarted(result.sessionId, "");
            return result;
          });
      };
    },
    pendingStarts() {
      const owner = dependencies.commands.current();
      return dependencies.runtime.pendingStarts().map((original) => ({
        ...original,
        recover: async () => {
          owner.assertCurrent();
          const origin = dependencies.state.getActiveSessionId();
          const sessionId = await owner.runSessionCreate(original.key, original.recover);
          owner.assertCurrent();
          selectStarted(sessionId, origin);
        },
      }));
    },
    rollbackSessionFromMessage: rollbackSessionFromMessage.bind(undefined, dependencies),
    regenerateSessionRun: regenerateSessionRun.bind(undefined, dependencies),
    synchronizeRewrittenSessionView: synchronizeRewrittenSessionView.bind(undefined, dependencies),
    synchronizeMountedAgentSessions: synchronizeMountedAgentSessions.bind(undefined, dependencies),
    stepActiveAgentSession: stepActiveAgentSession.bind(undefined, dependencies),
    cancelSessionRun: cancelSessionRun.bind(undefined, dependencies),
    stopCurrentRootRun: stopCurrentRootRun.bind(undefined, dependencies),
    subscribeAnySessionRunning: dependencies.view.subscribeAnySessionRunning,
    subscribeRootRunSettlements: dependencies.view.subscribeRootRunSettlements,
    retrySteerInput: retrySteerInput.bind(undefined, dependencies),
    forgetRules: forgetRules.bind(undefined, dependencies),
    setApprovalMode: setApprovalMode.bind(undefined, dependencies),
    setPlanMode: setPlanMode.bind(undefined, dependencies),
    submitPendingApproval: submitPendingApproval.bind(undefined, dependencies),
    sessionUsageQueryKey: dependencies.usage.queryKey,
    ownsSessionUsageQuery: dependencies.usage.ownsQuery,
    registerAgentSessionSharedMaterial: dependencies.sharedMaterial.register,
    getAgentSessionSharedMaterial<T>(sessionId: string, path: string): T | undefined {
      return dependencies.view.getSession(sessionId)?.view.shared[path] as T | undefined;
    },
  } as const;
}
export type AgentAccess = ReturnType<typeof createAgentAccess>;
