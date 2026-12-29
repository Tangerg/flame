import { z } from "zod";
import { create } from "zustand";
import { createJSONStorage, persist } from "zustand/middleware";
import { ScopedPersistence } from "@/lib/persistedStore";
import { openSession } from "@/features/agent/application/session/sessionSelectionModel";
import {
  isRunOutcomeRead,
  type ChildFailureRead,
  type ChildFailureReads,
  type RunOutcomeRead,
  type RunOutcomeReads,
} from "@/features/agent/application/session/outcomeReads";
import type {
  AgentSessionChildFailure,
  AgentSessionSummary,
} from "@/features/agent/application/session/sessionQueries";
import {
  latestSessionPlace,
  type SessionPlace,
} from "@/features/agent/application/session/sessionPlace";
import {
  isSessionHidden,
  type HiddenSessions,
  type SessionListEntry,
} from "@/features/agent/application/session/sessionListVisibility";
const sessionPersistSchema = z.object({
  lastSessionId: z.string(),
  draftPlace: z
    .object({
      folder: z.object({ workspaceId: z.string(), path: z.string() }).optional(),
      projectId: z.string().optional(),
    })
    .nullable()
    .default(null),
  openSessionIds: z.array(z.string()),
  hiddenSessions: z.record(z.string(), z.iso.datetime({ offset: true }).nullable()),
  readOutcomes: z
    .record(
      z.string(),
      z.object({
        runId: z.string(),
        activityAt: z.string(),
      }),
    )
    .nullable(),
  readChildFailures: z
    .record(
      z.string(),
      z.object({
        rootRunId: z.string(),
        runIds: z.array(z.string()),
      }),
    )
    .nullable(),
});

interface AgentSessionState {
  openSessionIds: string[];

  lastSessionId: string;
  // Null until the first Session catalog suggests a place.
  draftPlace: SessionPlace | null;
  // The Session being prepared behind the draft page.
  draftOpening: { readonly sessionId?: string } | null;
  hiddenSessions: HiddenSessions;
  readOutcomes: RunOutcomeReads;
  readChildFailures: ChildFailureReads;
}

interface AgentSessionActions {
  release: (id: string) => void;
  rememberSelection: (id: string) => void;
  setDraftPlace: (place: SessionPlace) => void;
  suggestDraftPlace: (sessions: readonly AgentSessionSummary[]) => void;
  setDraftOpening: (opening: AgentSessionState["draftOpening"]) => void;
  establishOutcomeReads: (sessions: readonly AgentSessionSummary[]) => void;
  revealChangedSessions: (sessions: readonly AgentSessionSummary[]) => void;
  setSessionHidden: (session: SessionListEntry, hidden: boolean) => boolean;
  forgetSessionVisibility: (id: string) => void;
  markRunOutcomeRead: (id: string, outcome: RunOutcomeRead) => void;
  markChildFailureRead: (
    id: string,
    outcome: Pick<AgentSessionChildFailure, "runId" | "rootRunId">,
  ) => void;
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
      draftPlace: null,
      draftOpening: null,
      hiddenSessions: {},
      readOutcomes: null,
      readChildFailures: null,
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

        setDraftPlace: (draftPlace) => set({ draftPlace }),
        suggestDraftPlace: (sessions) => {
          const { draftPlace } = get();
          // A choice stays as it was made, however the other Sessions move on.
          if (persistence.scope === null || draftPlace?.folder || draftPlace?.projectId) return;
          set({ draftPlace: latestSessionPlace(sessions) });
        },
        setDraftOpening: (draftOpening) =>
          set({
            draftOpening,
            // The agent store keeps the views of open Sessions only.
            ...(draftOpening?.sessionId && {
              openSessionIds: openSession(get().openSessionIds, draftOpening.sessionId),
            }),
          }),

        setSessionHidden: (session, hidden) => {
          if (persistence.scope === null || (hidden && session.status !== "idle")) return false;
          if (hidden) {
            // Runtime time survives client restarts and keeps rolled-back history hidden.
            const through = session.lastRootOutcome?.activityAt ?? null;
            set({ hiddenSessions: { ...get().hiddenSessions, [session.id]: through } });
          } else {
            get().forgetSessionVisibility(session.id);
          }
          return true;
        },
        forgetSessionVisibility: (id) => {
          const { hiddenSessions } = get();
          if (!Object.hasOwn(hiddenSessions, id)) return;
          const next = { ...hiddenSessions };
          delete next[id];
          set({ hiddenSessions: next });
        },
        revealChangedSessions: (sessions) => {
          const { hiddenSessions } = get();
          let next: Record<string, string | null> | undefined;
          for (const session of sessions) {
            if (
              !Object.hasOwn(hiddenSessions, session.id) ||
              isSessionHidden(session, hiddenSessions)
            ) {
              continue;
            }
            next ??= { ...hiddenSessions };
            delete next[session.id];
          }
          if (next) set({ hiddenSessions: next });
        },

        establishOutcomeReads: (sessions) => {
          const { readOutcomes, readChildFailures } = get();
          if (persistence.scope === null || (readOutcomes !== null && readChildFailures !== null)) {
            return;
          }
          // An initial catalog sets the baseline for this client. Later catalog
          // reads preserve unseen results even when they finished offline.
          const roots: Record<string, RunOutcomeRead> = {};
          const children: Record<string, ChildFailureRead> = {};
          for (const { id, lastRootOutcome, childFailures } of sessions) {
            if (readOutcomes === null && lastRootOutcome) {
              const { runId, activityAt } = lastRootOutcome;
              roots[id] = { runId, activityAt };
            }
            const first = childFailures?.[0];
            if (readChildFailures === null && childFailures && first) {
              children[id] = {
                rootRunId: first.rootRunId,
                runIds: childFailures.map(({ runId }) => runId),
              };
            }
          }
          set({
            readOutcomes: readOutcomes ?? roots,
            readChildFailures: readChildFailures ?? children,
          });
        },
        markRunOutcomeRead: (id, outcome) => {
          const { readOutcomes } = get();
          if (!readOutcomes || isRunOutcomeRead(readOutcomes[id], outcome)) return;
          const { runId, activityAt } = outcome;
          set({ readOutcomes: { ...readOutcomes, [id]: { runId, activityAt } } });
        },
        markChildFailureRead: (id, { runId, rootRunId }) => {
          const { readChildFailures } = get();
          if (!readChildFailures) return;
          const stored = readChildFailures[id];
          const read = stored?.rootRunId === rootRunId ? stored.runIds : [];
          if (read.includes(runId)) return;
          set({
            readChildFailures: {
              ...readChildFailures,
              [id]: { rootRunId, runIds: [...read, runId] },
            },
          });
        },
        forgetOutcomeRead: (id) => {
          const { readOutcomes, readChildFailures } = get();
          if (readOutcomes?.[id]) {
            const remaining = { ...readOutcomes };
            delete remaining[id];
            set({ readOutcomes: remaining });
          }
          if (readChildFailures?.[id]) {
            const remaining = { ...readChildFailures };
            delete remaining[id];
            set({ readChildFailures: remaining });
          }
        },
      }),
      {
        name: PERSISTENCE_KEY,
        storage: createJSONStorage(() => persistence.storage),
        skipHydration: true,
        partialize: (s) => ({
          openSessionIds: s.openSessionIds,
          lastSessionId: s.lastSessionId,
          draftPlace: s.draftPlace,
          hiddenSessions: s.hiddenSessions,
          readOutcomes: s.readOutcomes,
          readChildFailures: s.readChildFailures,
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
