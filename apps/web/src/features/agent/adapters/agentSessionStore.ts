import { z } from "zod";
import { create } from "zustand";
import { createJSONStorage, persist } from "zustand/middleware";
import { ScopedPersistence } from "@/lib/persistedStore";
import { openSession } from "@/features/agent/application/session/sessionSelectionModel";
import {
  isRunOutcomeRead,
  type RunOutcomeRead,
  type RunOutcomeReads,
} from "@/features/agent/application/session/outcomeReads";
import { type AgentSessionSummary } from "@/features/agent/application/session/sessionQueries";
const sessionPersistSchema = z.object({
  lastSessionId: z.string(),
  openSessionIds: z.array(z.string()),
  readOutcomes: z.record(z.string(), z.object({
    runId: z.string(),
    finishedAt: z.string(),
  })).nullable().default(null),
});

interface AgentSessionState {
  openSessionIds: string[];

  lastSessionId: string;
  readOutcomes: RunOutcomeReads;
}

interface AgentSessionActions {
  release: (id: string) => void;
  rememberSelection: (id: string) => void;
  establishOutcomeReads: (sessions: readonly AgentSessionSummary[]) => void;
  markRunOutcomeRead: (id: string, outcome: RunOutcomeRead) => void;
  forgetOutcomeRead: (id: string) => void;
}

// One owner for the persisted store key: the ScopedPersistence slot and persist's
// name must agree, or a reload reads from a different slot than it wrote.
const PERSISTENCE_KEY = "flame.agent-session.by-runtime-store";

export function createAgentSessionStore() {
  const persistence = new ScopedPersistence<AgentSessionState>(PERSISTENCE_KEY);

  function emptySessionState(): AgentSessionState {
    return {
      openSessionIds: [],
      lastSessionId: "",
      readOutcomes: null,
    };
  }

  const useAgentSessionStore = create<AgentSessionState & AgentSessionActions>()(
    persist(
      (set, get) => ({
        ...emptySessionState(),

        release: (id) =>
          set({ openSessionIds: get().openSessionIds.filter((openId) => openId !== id) }),
        rememberSelection: (id) =>
          set({
            lastSessionId: id,
            openSessionIds: id ? openSession(get().openSessionIds, id) : get().openSessionIds,
          }),

        establishOutcomeReads: (sessions) => {
          if (persistence.scope === null || get().readOutcomes !== null) return;
          // An initial catalog sets the baseline for this client. Later catalog
          // reads preserve unseen results even when they finished offline.
          const readOutcomes: Record<string, RunOutcomeRead> = {};
          for (const { id, lastRootOutcome } of sessions) {
            if (!lastRootOutcome) continue;
            const { runId, finishedAt } = lastRootOutcome;
            readOutcomes[id] = { runId, finishedAt };
          }
          set({ readOutcomes });
        },
        markRunOutcomeRead: (id, outcome) => {
          const { readOutcomes } = get();
          if (!readOutcomes || isRunOutcomeRead(readOutcomes[id], outcome)) return;
          const { runId, finishedAt } = outcome;
          set({ readOutcomes: { ...readOutcomes, [id]: { runId, finishedAt } } });
        },
        forgetOutcomeRead: (id) => {
          const { readOutcomes } = get();
          if (!readOutcomes || !Object.hasOwn(readOutcomes, id)) return;
          const remaining = { ...readOutcomes };
          delete remaining[id];
          set({ readOutcomes: remaining });
        },
      }),
      {
        name: PERSISTENCE_KEY,
        storage: createJSONStorage(() => persistence.storage),
        skipHydration: true,
        partialize: (s) => ({
          openSessionIds: s.openSessionIds,
          lastSessionId: s.lastSessionId,
          readOutcomes: s.readOutcomes,
        }),
        onRehydrateStorage: () => (_state, error) => {
          if (error) useAgentSessionStore.setState(emptySessionState());
        },
        merge: (persisted, current) => {
          const defaults = { ...current, ...emptySessionState() };
          if (persisted === undefined) return defaults;
          const parsed = sessionPersistSchema.safeParse(persisted);
          if (!parsed.success) {
            console.warn(
              `[agentSessionStore] discarding corrupted ${PERSISTENCE_KEY}:`,
              parsed.error.issues,
            );
            return defaults;
          }
          return { ...defaults, ...parsed.data };
        },
      },
    ),
  );

  return {
    store: useAgentSessionStore,
    namespace: () => persistence.scope,
    activate(runtimeStore: string | null): boolean {
      return persistence.activate(runtimeStore, useAgentSessionStore);
    },
  };
}
export type AgentSessionStore = ReturnType<typeof createAgentSessionStore>;
