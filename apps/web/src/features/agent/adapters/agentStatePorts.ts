import { localUserMessage } from "@/features/agent/adapters/optimisticUserMessage";
import { installedViewProtocol } from "@flame/component-sdk/view-reference";
import { retiredSteerMessageId } from "@/features/agent/application/view/optimisticMessageIdentity";
import { type AgentSessionStore } from "@/features/agent/adapters/agentSessionStore";
import { WORKSPACE_SETTINGS_VIEW, type Navigator } from "@/lib/navigation";
import { closeOpenSession } from "@/features/agent/application/session/sessionSelectionModel";
import { createSessionDraft } from "@/features/agent/adapters/sessionDraft";
import {
  isEmptySession,
  type AgentSessionLifecycle,
  type AgentSessionStatePort,
  type AgentSessionViewPort,
} from "@/features/agent/application/session/sessionAccess";
import { createAgentViewSelectors } from "@/features/agent/adapters/agentViewSelectors";
import { type AgentStoreOwner } from "@/features/agent/adapters/agentStore";
import { ASYNC_OWNERSHIP_RETIRED, settleBeforeAbort } from "@/lib/asyncOwnership";
import { createPublicationSlot } from "@/lib/publicationSlot";
import { useSyncExternalStore } from "react";

const noCancellationSubscription = () => () => {};

export function createAgentState(
  navigation: Navigator,
  sessionStore: AgentSessionStore,
  projection: AgentStoreOwner,
) {
  const useAgentSessionStore = sessionStore.store;
  const useAgentStore = projection.store;
  const {
    getCurrentSessionView,
    useStopAction,
    useInputTarget,
    useCurrentRootRun,
    useToolCalls,
    usePlan,
    useOpenSet,
    useCurrentRootRunning,
    useRunOpening,
    subscribeAnySessionRunning,
    useHasPrecedingRootRun,
    useAgentProblem,
    useRootNarrativeMessages,
    useUnknownOutcomes,
    useSteerInputs,
    useTranscriptRows,
    useHistoryId,
    useEarlierHistoryCursor,
    useAgentSharedMaterial,
    useAgentOpeningCommands,
  } = createAgentViewSelectors(useAgentStore, navigation);
  function activeSessionId(): string {
    return navigation.get().session;
  }

  function getLifecycleSnapshot(): AgentSessionLifecycle {
    return {
      storeNamespace: sessionStore.namespace(),
      activeSessionId: activeSessionId(),
      openSessionIds: useAgentSessionStore.getState().openSessionIds,
    };
  }

  const lifecycleListeners = new Set<(snapshot: AgentSessionLifecycle) => void>();
  let lastLifecycle = getLifecycleSnapshot();
  let restoringStore = false;
  function publishLifecycle() {
    if (restoringStore) return;
    const next = getLifecycleSnapshot();
    if (
      next.storeNamespace === lastLifecycle.storeNamespace &&
      next.activeSessionId === lastLifecycle.activeSessionId &&
      next.openSessionIds === lastLifecycle.openSessionIds
    )
      return;
    lastLifecycle = next;
    for (const listener of lifecycleListeners) listener(next);
  }
  const stopLifecycle = useAgentSessionStore.subscribe(publishLifecycle);

  const pendingSessionOpen = createPublicationSlot<AbortController>();
  function retirePendingSessionOpen() {
    const pending = pendingSessionOpen.current();
    if (pending && pendingSessionOpen.withdraw(pending)) pending.abort();
  }
  const stopNavigation = navigation.subscribe((location, previous) => {
    if (location.session === previous.session) return;
    retirePendingSessionOpen();
    useAgentSessionStore.getState().rememberSelection(location.session);
  });

  function goToSession(id: string, options?: { replace?: boolean }): void {
    retirePendingSessionOpen();
    navigation.go({ session: id, view: null }, options);
  }

  function restoreRuntimeStore(namespace: string | null, previousStore: string | null): void {
    // The open set and the route must describe the same store when consumers prune their records.
    restoringStore = true;
    try {
      if (!sessionStore.activate(namespace)) return;
      const store = useAgentSessionStore.getState();
      const location = navigation.get();
      const current = location.session;
      const openingMaterial =
        location.target && location.view?.startsWith(installedViewProtocol.viewPrefix);
      const selected =
        previousStore === null && (current || openingMaterial) ? current : store.lastSessionId;
      if (selected === current) store.rememberSelection(selected);
      if (previousStore !== null || selected !== current) {
        retirePendingSessionOpen();
        navigation.go(
          {
            session: selected,
            view: location.view === WORKSPACE_SETTINGS_VIEW ? location.view : null,
            ...(previousStore !== null && { dock: null, subagent: null, target: null }),
          },
          { replace: true },
        );
      }
    } finally {
      restoringStore = false;
      publishLifecycle();
    }
  }

  const selectExistingSession: AgentSessionStatePort["selectExistingSession"] = async (
    id,
    source,
    verify,
  ) => {
    if (source.aborted) return "superseded";
    const opening = new AbortController();
    pendingSessionOpen.publish(opening, (previous) => previous.abort());
    const signal = AbortSignal.any([source, opening.signal]);
    try {
      const exists = await settleBeforeAbort(verify(signal), signal);
      if (exists === ASYNC_OWNERSHIP_RETIRED || signal.aborted) return "superseded";
      if (!exists) return "missing";
      pendingSessionOpen.withdraw(opening);
      goToSession(id);
      return "opened";
    } finally {
      pendingSessionOpen.withdraw(opening);
    }
  };

  const draft = createSessionDraft(navigation, sessionStore, goToSession);
  const refreshOwner = projection.refresh();
  const deletedSessionListeners = new Set<(id: string) => void>();
  const closeSession = (id: string, options?: { replace?: boolean }) => {
    const store = useAgentSessionStore.getState();
    const currentSessionId = activeSessionId();
    const next = closeOpenSession(
      { activeSessionId: currentSessionId, openSessionIds: store.openSessionIds },
      id,
    );
    store.release(id);
    if (next.activeSessionId !== currentSessionId) goToSession(next.activeSessionId, options);
  };
  const state: AgentSessionStatePort = {
    ...draft.port,
    useActiveSessionId: () => navigation.use((location) => location.session),
    useRunOutcomeReads: () => useAgentSessionStore((state) => state.readOutcomes),
    useChildFailureReads: () => useAgentSessionStore((state) => state.readChildFailures),
    useHiddenSessions: () => useAgentSessionStore((state) => state.hiddenSessions),
    getHiddenSessions: () => useAgentSessionStore.getState().hiddenSessions,
    setSessionHidden: (session, hidden) =>
      useAgentSessionStore.getState().setSessionHidden(session, hidden),
    reconcileSessionCatalog: (sessions) => {
      const store = useAgentSessionStore.getState();
      store.establishOutcomeReads(sessions);
      store.revealChangedSessions(sessions);
      store.suggestDraftPlace(sessions);
    },
    markRunOutcomeRead: (id, outcome) => {
      if (activeSessionId() === id) useAgentSessionStore.getState().markRunOutcomeRead(id, outcome);
    },
    markChildFailureRead: (id, failure) => {
      if (activeSessionId() === id)
        useAgentSessionStore.getState().markChildFailureRead(id, failure);
    },
    getActiveSessionId: activeSessionId,
    getLifecycleSnapshot,
    subscribeActiveSessionId: (onChange) =>
      navigation.subscribe((location, previous) => {
        if (location.session !== previous.session) onChange(location.session);
      }),
    subscribeLifecycle: (onChange) => {
      lifecycleListeners.add(onChange);
      return () => lifecycleListeners.delete(onChange);
    },
    selectSession: goToSession,
    selectExistingSession,
    closeSession,
    deleteSession: (id) => {
      closeSession(id, { replace: true });
      const store = useAgentSessionStore.getState();
      store.forgetOutcomeRead(id);
      store.forgetSessionVisibility(id);
      draft.forgetSession(id);
      for (const listener of deletedSessionListeners) listener(id);
    },
    subscribeDeletedSession: (listener) => {
      deletedSessionListeners.add(listener);
      return () => deletedSessionListeners.delete(listener);
    },
  };

  const view: AgentSessionViewPort = {
    useCurrentRootRun,
    useToolCalls,
    useActiveRun: (runId) => {
      const sessionId = navigation.use((location) => location.session);
      return useAgentStore((state) =>
        runId ? (state.sessions[sessionId]?.view.runsById.get(runId) ?? null) : null,
      );
    },
    useRunCancellationPending: (runId) => {
      const sessionId = navigation.use((location) => location.session);
      const cancellation = useAgentStore(
        (state) => state.sessions[sessionId]?.actions?.cancellation,
      );
      const run = useAgentStore((state) =>
        runId ? state.sessions[sessionId]?.view.runsById.get(runId) : undefined,
      );
      const pending = useSyncExternalStore(
        cancellation?.subscribe ?? noCancellationSubscription,
        () => runId !== null && cancellation?.isPending(runId) === true,
      );
      return !!run && run.status !== "finished" && (run.stopping || pending);
    },
    usePlan,
    useOpenSet,
    useCurrentRootRunning,
    useRunOpening,
    subscribeAnySessionRunning,
    useHasPrecedingRootRun,
    useRootNarrativeMessages,
    useUnknownOutcomes,
    useSteerInputs,
    useTranscriptRows,
    useHistoryId,
    useEarlierHistoryCursor,
    useSessionEmpty: (sessionId) =>
      useAgentStore((state) => isEmptySession(state.sessions[sessionId])),
    useProblem: useAgentProblem,
    useOpeningCommands: useAgentOpeningCommands,
    useSharedMaterial: useAgentSharedMaterial,
    useStopAction,
    useInputTarget,
    getCurrentView: getCurrentSessionView,
    getSessions: () => useAgentStore.getState().sessions,
    getSession: (sessionId) => useAgentStore.getState().sessions[sessionId],
    commitEarlierHistory: (sessionId, anchor, page) =>
      useAgentStore.getState().commitEarlierHistory(sessionId, anchor, page),
    dropMessage: (sessionId, messageId) =>
      useAgentStore.getState().dropMessage(sessionId, messageId),
    projectSteerDelivery: (sessionId, messageId, command) =>
      useAgentStore.getState().projectSteerDelivery(sessionId, messageId, command),
    appendRetiredSteer: (sessionId, { runId, userItemId, input }) =>
      useAgentStore.getState().appendLocalMessage(sessionId, {
        ...localUserMessage(retiredSteerMessageId(userItemId), input),
        steer: { runId, receipt: "retired" },
      }),
    reconcileMessageIdentity: (sessionId, fromId, toId, steer) =>
      useAgentStore.getState().reconcileMessageIdentity(sessionId, fromId, toId, steer),
    appendSteerInput: (sessionId, messageId, input, steer) =>
      useAgentStore.getState().appendLocalMessage(sessionId, {
        ...localUserMessage(messageId, input),
        steer,
      }),
    beginViewRefresh: (sessionId, history) => refreshOwner.begin(sessionId, history),
    commitViewRefresh: (sessionId, token, view, commands) =>
      refreshOwner.commit(sessionId, token, view, commands),
    retireProjectionGeneration: (sessionIds) => refreshOwner.retireProjectionGeneration(sessionIds),
    replaceServerScope: (sessionIds) => refreshOwner.replaceServerScope(sessionIds),
    dismissProblem: (target) => useAgentStore.getState().dismissProblem(target),
    subscribeSessions: (onChange) => useAgentStore.subscribe((state) => onChange(state.sessions)),
    subscribeRootRunSettlements: projection.subscribeRootRunSettlements,
  };
  return {
    state,
    view,
    restoreRuntimeStore,
    retirePendingSessionOpen,
    dispose() {
      stopNavigation();
      stopLifecycle();
      lifecycleListeners.clear();
      draft.dispose();
      retirePendingSessionOpen();
      deletedSessionListeners.clear();
      refreshOwner.dispose();
    },
  };
}
