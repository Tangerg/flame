import type { AgentDependencies } from "./agentDependencies";
import { invalidateAgentSessions } from "./session/sessionQueries";
import { openDraft } from "./session/openDraft";
import { sessionPlace } from "./session/sessionPlace";
import { startDraft } from "./session/startDraft";
import {
  activeAgentConversation,
  refreshAfterRollback,
  rollbackSessionFromMessage,
  resendRunMessage,
} from "./session/historyActions";
import { forkThroughRun } from "./session/forkSession";
import { synchronizeRewrittenSessionView } from "./session/synchronizeRewrittenSessionView";
import { refreshChangedSessions } from "./session/refreshChangedSessions";
import { synchronizeMountedAgentSessions } from "./session/refreshSessionProjection";
import { stepActiveAgentSession } from "./session/stepSession";
import { cancelSessionRun, stopCurrentRootRun } from "./run/runCommands";
import { retrySteerInput } from "./input/steering";
import { forgetRules, setApprovalMode } from "./approvalPolicy";
import { loadEarlierSessionHistory } from "./session/earlierHistory";

export function createAgentAccess(dependencies: AgentDependencies) {
  return {
    closeActiveAgentSession(): boolean {
      const id = dependencies.state.getActiveSessionId();
      if (!id) return false;
      dependencies.state.closeSession(id);
      return true;
    },
    async isActiveFolder(sessionId: string, workspaceId: string): Promise<boolean> {
      const { commands, state, runtime } = dependencies;
      if (state.getActiveSessionId() !== sessionId) return false;
      if (!sessionId) return state.getDraftPlace()?.folder?.workspaceId === workspaceId;

      // Another window can move a Session before its notification reaches this one.
      const session = await commands
        .current()
        .run((signal) => runtime.loadSessionSummary(sessionId, signal));
      return (
        !!session &&
        state.getActiveSessionId() === sessionId &&
        sessionPlace(session).folder?.workspaceId === workspaceId
      );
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
      if (opened === "opened" && options?.refreshHistory && !signal.aborted) {
        await synchronizeRewrittenSessionView(dependencies, id);
      }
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
    getDraftPlace: dependencies.state.getDraftPlace.bind(dependencies.state),
    startDraft: startDraft.bind(undefined, dependencies),
    openDraft: openDraft.bind(undefined, dependencies),
    conversationKey: dependencies.state.conversationKey.bind(dependencies.state),
    subscribeDraftOpened: dependencies.state.subscribeDraftOpened.bind(dependencies.state),
    activeAgentConversation: activeAgentConversation.bind(undefined, dependencies),
    loadEarlierSessionHistory: loadEarlierSessionHistory.bind(undefined, dependencies),
    forkAgentSession: forkThroughRun.bind(undefined, dependencies),
    pendingHistory(sessionId: string) {
      // Only what this window is not carrying out itself is left to recover.
      if (dependencies.commands.isChangingHistory(sessionId)) return [];
      const owner = dependencies.commands.current();
      return dependencies.runtime.pendingHistory(sessionId).map((original) => ({
        ...original,
        recover: async () => {
          owner.assertCurrent();
          const { restoredHistoryId, ...result } = await owner.run(original.recover);
          owner.assertCurrent();
          if (result.forkedId) {
            if (dependencies.state.getActiveSessionId() === sessionId) {
              dependencies.state.selectSession(result.forkedId);
            }
          } else {
            void refreshAfterRollback(dependencies, owner, sessionId, restoredHistoryId);
          }
          return result;
        },
      }));
    },
    subscribePending(notify: () => void) {
      const leave = [
        dependencies.runtime.subscribePending(notify),
        dependencies.commands.subscribe(notify),
      ];
      return () => leave.forEach((stop) => stop());
    },
    rollbackSessionFromMessage: rollbackSessionFromMessage.bind(undefined, dependencies),
    resendRunMessage: resendRunMessage.bind(undefined, dependencies),
    synchronizeRewrittenSessionView: synchronizeRewrittenSessionView.bind(undefined, dependencies),
    synchronizeMountedAgentSessions: synchronizeMountedAgentSessions.bind(undefined, dependencies),
    refreshChangedSessions: refreshChangedSessions.bind(undefined, dependencies),
    stepActiveAgentSession: stepActiveAgentSession.bind(undefined, dependencies),
    cancelSessionRun: cancelSessionRun.bind(undefined, dependencies),
    stopCurrentRootRun: stopCurrentRootRun.bind(undefined, dependencies),
    subscribeAnySessionRunning: dependencies.view.subscribeAnySessionRunning,
    subscribeRootRunSettlements: dependencies.view.subscribeRootRunSettlements,
    retrySteerInput: retrySteerInput.bind(undefined, dependencies),
    forgetRules: forgetRules.bind(undefined, dependencies),
    setApprovalMode: setApprovalMode.bind(undefined, dependencies),
    shownRequest: dependencies.shownRequest,
    registerAgentSessionSharedMaterial: dependencies.sharedMaterial.register,
    getAgentSessionSharedMaterial<T>(sessionId: string, path: string): T | undefined {
      return dependencies.view.getSession(sessionId)?.view.shared[path] as T | undefined;
    },
  } as const;
}
export type AgentAccess = ReturnType<typeof createAgentAccess>;
