import type { SessionPreview } from "./sessionPreviews";
import { selectCurrentRootRun } from "@/features/agent/application/view/runTree";
import {
  projectRootRunSettlement,
  type RootRunSettlement,
} from "@/features/agent/application/run/rootAttention";
import {
  type AgentSessionViewEntry,
  type AgentViewCommit,
  type AgentViewRefreshToken,
  type AgentSessionActions,
  type SynchronizeSessionAction,
  type HistoryRefresh,
} from "@/features/agent/application/session/sessionAccess";
import {
  type AgentProblem,
  type AgentSessionView,
  type Message,
} from "@/features/agent/public/sessionView";
import { create } from "zustand";
import { createPublicationSlot } from "@/lib/publicationSlot";
import { EMPTY_AGENT_SESSION_VIEW } from "@/features/agent/public/sessionView";
import {
  dropMessage,
  reconcileMessageIdentity,
  projectSteerDelivery,
} from "@/features/agent/application/view/viewMutations";
import {
  type DisplayedSessionProblem,
  ProblemPresentation,
} from "@/features/agent/application/view/problemPresentation";
import { type AgentSessionStore } from "@/features/agent/adapters/agentSessionStore";
import { type AgentOpeningCommand } from "@/features/agent/application/runtimeGateway";
interface SessionEntry extends AgentSessionViewEntry {
  // problem is presentation the user and local commands own; an authoritative
  // refresh replaces view but never this.
  problem: ProblemPresentation;
  /** What was read as it was written stays until the next watch has it, too. */
  previews: readonly SessionPreview[];
  refreshSequence: bigint;
}

interface AgentStore {
  sessions: Record<string, SessionEntry>;
  projectionGenerationSequence: bigint;

  setPreviews: (sessionId: string, previews: readonly SessionPreview[]) => void;
  appendLocalMessage: (sessionId: string, message: Message) => void;
  ensureSession: (sessionId: string) => void;
  beginViewRefresh: (sessionId: string, history: HistoryRefresh) => AgentViewRefreshToken | null;
  commitViewRefresh: (
    sessionId: string,
    token: AgentViewRefreshToken,
    view: AgentSessionView,
    openingCommands?: readonly AgentOpeningCommand[],
  ) => AgentViewCommit;
  retireProjectionGeneration: (sessionIds: readonly string[]) => void;
  replaceServerScope: (sessionIds: readonly string[]) => void;
  reconcileMessageIdentity: (
    sessionId: string,
    fromId: string,
    toId: string,
    steer?: Required<Pick<NonNullable<Message["steer"]>, "runId" | "receipt">>,
  ) => void;
  dropMessage: (sessionId: string, id: string) => void;
  projectSteerDelivery: (
    sessionId: string,
    messageId: string,
    command: Pick<NonNullable<Message["steer"]>, "runId" | "delivery">,
  ) => void;
  dropSession: (sessionId: string) => void;
  setActions: (sessionId: string, actions: AgentSessionActions | null) => void;
  setSynchronize: (sessionId: string, action: SynchronizeSessionAction | null) => void;
  /** A command that is on its way again, or answered, waits for nobody's word. */
  withdrawOpeningCommand: (sessionId: string, idempotencyKey: string) => void;
  dismissProblem: (target: DisplayedSessionProblem) => void;
  setCommandError: (sessionId: string, error: AgentProblem | null) => void;
}

const initialProjectionCounter = 0n;

function advanceProjectionCounter(current: bigint): bigint {
  return current + 1n;
}

const emptyEntry = (generation: bigint): SessionEntry => ({
  previews: [],
  view: EMPTY_AGENT_SESSION_VIEW,
  problem: ProblemPresentation.empty,
  generation,
  viewRevision: initialProjectionCounter,
  refreshSequence: initialProjectionCounter,
  actions: null,
  synchronize: null,
  openingCommands: [],
});

function patchSession(
  sessions: Record<string, SessionEntry>,
  sessionId: string,
  next: Partial<SessionEntry>,
): Record<string, SessionEntry> {
  const prev = sessions[sessionId];
  if (!prev) return sessions;
  return { ...sessions, [sessionId]: { ...prev, ...next } };
}

function patchSessionState(
  state: AgentStore,
  sessionId: string,
  next: Partial<SessionEntry>,
): AgentStore | Pick<AgentStore, "sessions"> {
  const sessions = patchSession(state.sessions, sessionId, next);
  return sessions === state.sessions ? state : { sessions };
}

function patchView(
  state: AgentStore,
  sessionId: string,
  update: (view: AgentSessionView) => AgentSessionView,
): AgentStore | Pick<AgentStore, "sessions"> {
  const entry = state.sessions[sessionId];
  if (!entry) return state;
  const view = update(entry.view);
  if (view === entry.view) return state;
  return patchSessionState(state, sessionId, {
    view,
    viewRevision: advanceProjectionCounter(entry.viewRevision),
  });
}

/** Moves the sessions to one new generation, which supersedes the reads under way. */
function startGeneration(
  state: AgentStore,
  sessionIds: readonly string[],
  change?: (entry: SessionEntry) => Partial<SessionEntry>,
): AgentStore | Pick<AgentStore, "sessions" | "projectionGenerationSequence"> {
  const generation = advanceProjectionCounter(state.projectionGenerationSequence);
  let sessions = state.sessions;
  for (const sessionId of new Set(sessionIds)) {
    const entry = sessions[sessionId];
    if (!entry) continue;
    sessions = patchSession(sessions, sessionId, {
      generation,
      refreshSequence: advanceProjectionCounter(entry.refreshSequence),
      openingCommands: [],
      ...change?.(entry),
    });
  }
  return sessions === state.sessions
    ? state
    : { sessions, projectionGenerationSequence: generation };
}

export function createAgentStore(sessionStore: AgentSessionStore) {
  const useAgentSessionStore = sessionStore.store;
  const settlementListeners = new Set<(settlement: RootRunSettlement) => void>();
  let disposed = false;
  function publishSettlements(generation: bigint, settlements: RootRunSettlement[]): void {
    for (const settlement of settlements) {
      for (const listener of [...settlementListeners]) {
        if (
          disposed ||
          useAgentStore.getState().sessions[settlement.sessionId]?.generation !== generation
        )
          return;
        if (settlementListeners.has(listener)) listener(settlement);
      }
    }
  }
  const useAgentStore = create<AgentStore>((set) => ({
    sessions: {},
    projectionGenerationSequence: initialProjectionCounter,
    setPreviews: (sessionId, previews) =>
      set((state) => patchSessionState(state, sessionId, { previews })),
    appendLocalMessage: (sessionId, message) =>
      set((state) =>
        patchView(state, sessionId, (view) =>
          view.messages.some((existing) => existing.id === message.id)
            ? view
            : { ...view, messages: [...view.messages, message] },
        ),
      ),
    ensureSession: (sessionId) =>
      set((state) => {
        if (state.sessions[sessionId]) return state;
        const generation = advanceProjectionCounter(state.projectionGenerationSequence);
        return {
          sessions: { ...state.sessions, [sessionId]: emptyEntry(generation) },
          projectionGenerationSequence: generation,
        };
      }),
    beginViewRefresh: (sessionId, history) => {
      let token: AgentViewRefreshToken | null = null;
      set((state) => {
        const entry = state.sessions[sessionId];
        if (!entry) return state;
        const refreshSequence = advanceProjectionCounter(entry.refreshSequence);
        const generation =
          history === "invalidate"
            ? advanceProjectionCounter(state.projectionGenerationSequence)
            : entry.generation;
        token = { generation, refreshSequence, viewRevision: entry.viewRevision };
        return {
          sessions: patchSession(state.sessions, sessionId, { refreshSequence, generation }),
          ...(history === "invalidate" ? { projectionGenerationSequence: generation } : {}),
        };
      });
      return token;
    },
    commitViewRefresh: (sessionId, token, view, openingCommands) => {
      const settlements: RootRunSettlement[] = [];
      let commit = "superseded" as AgentViewCommit;
      set((state) => {
        const entry = state.sessions[sessionId];
        if (
          !entry ||
          entry.generation !== token.generation ||
          entry.refreshSequence !== token.refreshSequence
        )
          return state;
        if (entry.viewRevision !== token.viewRevision) {
          commit = "outdated";
          return state;
        }
        commit = "committed";
        const previous = entry.view;
        if (previous.session && previous.session.historyId === view.session?.historyId) {
          const roots = new Set([
            selectCurrentRootRun(previous)?.id,
            selectCurrentRootRun(view)?.id,
          ]);
          for (const id of roots) {
            if (!id) continue;
            const settlement = projectRootRunSettlement(previous, view, id);
            if (settlement) settlements.push(settlement);
          }
        }
        return patchSessionState(state, sessionId, {
          view,
          ...(openingCommands ? { openingCommands } : {}),
          viewRevision: advanceProjectionCounter(entry.viewRevision),
        });
      });
      if (commit === "committed") publishSettlements(token.generation, settlements);
      return commit;
    },
    retireProjectionGeneration: (sessionIds) => set((state) => startGeneration(state, sessionIds)),
    replaceServerScope: (sessionIds) =>
      set((state) =>
        startGeneration(state, sessionIds, (entry) => ({
          previews: [],
          view: EMPTY_AGENT_SESSION_VIEW,
          viewRevision: advanceProjectionCounter(entry.viewRevision),
          problem: ProblemPresentation.empty,
        })),
      ),
    reconcileMessageIdentity: (sessionId, fromId, toId, steer) =>
      set((state) =>
        patchView(state, sessionId, (view) => reconcileMessageIdentity(view, fromId, toId, steer)),
      ),
    dropMessage: (sessionId, id) =>
      set((state) => patchView(state, sessionId, (view) => dropMessage(view, id))),
    projectSteerDelivery: (sessionId, messageId, command) =>
      set((state) =>
        patchView(state, sessionId, (view) => projectSteerDelivery(view, messageId, command)),
      ),
    dropSession: (sessionId) =>
      set((state) => {
        if (!(sessionId in state.sessions)) return state;
        const next = { ...state.sessions };
        delete next[sessionId];
        return { sessions: next };
      }),
    setActions: (sessionId, actions) =>
      set((state) => patchSessionState(state, sessionId, { actions })),
    withdrawOpeningCommand: (sessionId, idempotencyKey) =>
      set((state) => {
        const entry = state.sessions[sessionId];
        const left = entry?.openingCommands.filter(
          (command) => command.idempotencyKey !== idempotencyKey,
        );
        if (!entry || left?.length === entry.openingCommands.length) return state;
        return patchSessionState(state, sessionId, {
          openingCommands: left,
          viewRevision: advanceProjectionCounter(entry.viewRevision),
        });
      }),
    setSynchronize: (sessionId, action) =>
      set((state) => patchSessionState(state, sessionId, { synchronize: action })),
    dismissProblem: (target) =>
      set((state) => {
        const { sessionId } = target;
        const entry = state.sessions[sessionId];
        if (!entry) return state;
        const problem = entry.problem.dismiss(entry.view, target);
        return problem === entry.problem ? state : patchSessionState(state, sessionId, { problem });
      }),
    setCommandError: (sessionId, error) =>
      set((state) => {
        const entry = state.sessions[sessionId];
        if (!entry) return state;
        const problem = entry.problem.withCommandError(error);
        return problem === entry.problem ? state : patchSessionState(state, sessionId, { problem });
      }),
  }));

  class AgentViewRefreshOwner {
    #disposed = false;

    private constructor() {}

    static install(): AgentViewRefreshOwner {
      const owner = new AgentViewRefreshOwner();
      agentViewRefreshPublication.publish(owner, (predecessor) => predecessor.dispose());
      return owner;
    }

    begin(sessionId: string, history: HistoryRefresh): AgentViewRefreshToken | null {
      if (!this.#ownsGeneration()) return null;
      return useAgentStore.getState().beginViewRefresh(sessionId, history);
    }

    commit(
      sessionId: string,
      token: AgentViewRefreshToken,
      view: AgentSessionView,
      openingCommands?: readonly AgentOpeningCommand[],
    ): AgentViewCommit {
      if (!this.#ownsGeneration()) return "superseded";
      return useAgentStore.getState().commitViewRefresh(sessionId, token, view, openingCommands);
    }

    retireProjectionGeneration(sessionIds: readonly string[]): void {
      if (!this.#ownsGeneration()) return;
      useAgentStore.getState().retireProjectionGeneration(sessionIds);
    }

    replaceServerScope(sessionIds: readonly string[]): void {
      if (!this.#ownsGeneration()) return;
      useAgentStore.getState().replaceServerScope(sessionIds);
    }

    dispose(): void {
      if (this.#disposed) return;
      this.#disposed = true;
      agentViewRefreshPublication.withdraw(this);
    }

    #ownsGeneration(): boolean {
      return !this.#disposed && agentViewRefreshPublication.owns(this);
    }
  }

  const agentViewRefreshPublication = createPublicationSlot<AgentViewRefreshOwner>();

  const unsubPruneSessions = useAgentSessionStore.subscribe((state, prev) => {
    if (state.openSessionIds === prev.openSessionIds) return;
    const live = new Set(state.openSessionIds);
    const sessions = useAgentStore.getState().sessions;
    for (const id of Object.keys(sessions)) {
      if (!live.has(id)) useAgentStore.getState().dropSession(id);
    }
  });

  return {
    store: useAgentStore,
    refresh: AgentViewRefreshOwner.install,
    subscribeRootRunSettlements(listener: (settlement: RootRunSettlement) => void): () => void {
      if (disposed) return () => undefined;
      settlementListeners.add(listener);
      return () => {
        settlementListeners.delete(listener);
      };
    },
    dispose() {
      disposed = true;
      settlementListeners.clear();
      unsubPruneSessions();
      agentViewRefreshPublication.current()?.dispose();
    },
  };
}
export type AgentStoreOwner = ReturnType<typeof createAgentStore>;
