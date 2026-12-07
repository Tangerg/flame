import { z } from "zod";
import { create } from "zustand";
import { createJSONStorage, persist } from "zustand/middleware";
import { rehydrateOrDefault, ScopedPersistence } from "@/lib/persistedStore";
import { WORKSPACE_DOCK_CATALOG } from "@/features/workspace/application/navigation";
import {
  type DockTabPosition,
  type DockViewAddress,
  type WorkspaceDockTab,
  type WorkspaceFileIntent,
  type WorkspaceFileViewer,
  type WorkspaceInspection,
  type WorkspaceViewMemory,
} from "@/features/workspace/application/navigationState";
const CONTEXT_DOCK_STORAGE_KEY = "flame.context-dock.by-runtime-store";

const NON_NEGATIVE_DECIMAL = /^(0|[1-9]\d*)$/;

const persistedDockScopeSchema = z.object({
  dockViewIds: z.array(z.string().refine((id) => id !== WORKSPACE_DOCK_CATALOG)),
  dockAddresses: z
    .array(
      z.tuple([
        z.string(),
        z.object({ target: z.string().nullable(), source: z.string().nullable() }),
      ]),
    )
    .optional(),
  lastViewId: z.string().nullable(),
  fileFocus: z.object({ path: z.string(), revision: z.string().regex(NON_NEGATIVE_DECIMAL) }),
  fileViewer: z
    .object({
      path: z.string(),
      line: z.number().int().nonnegative(),
      mode: z.enum(["source", "rendered"]).optional(),
    })
    .nullable(),
  memory: z.object({
    expandedDirs: z.array(z.string()),
    lastFilePath: z.string().nullable(),
  }),
});

const contextDockPersistSchema = z.object({
  sessionScopes: z.array(z.tuple([z.string(), persistedDockScopeSchema])),
});

type PersistedDockScope = z.infer<typeof persistedDockScopeSchema>;

const EMPTY_MEMORY: WorkspaceViewMemory = {
  expandedDirs: [],
  lastFilePath: null,
};

function ancestorsOf(path: string): string[] {
  const parts = path.split("/").slice(0, -1);
  return parts.map((_, index) => parts.slice(0, index + 1).join("/"));
}

export class WorkspaceFileFocus {
  private constructor(
    readonly path: string,
    readonly revision: bigint,
  ) {}

  static empty(): WorkspaceFileFocus {
    return new WorkspaceFileFocus("", 0n);
  }

  static restore(path: string, revision: bigint): WorkspaceFileFocus {
    if (revision < 0n) throw new RangeError("Workspace file focus revision cannot be negative");
    return new WorkspaceFileFocus(path, revision);
  }

  moveTo(path: string): WorkspaceFileFocus {
    return new WorkspaceFileFocus(path, this.revision + 1n);
  }
}

interface ContextDockSessionScope {
  dockTabs: readonly WorkspaceDockTab[];
  dockAddresses: ReadonlyMap<string, DockViewAddress>;
  lastViewId: string | null;
  fileFocus: WorkspaceFileFocus;
  fileViewer: WorkspaceFileViewer | null;
  expandedToolIds: Set<string>;
  memory: WorkspaceViewMemory;
}

interface ContextDockState extends ContextDockSessionScope {
  inspection: WorkspaceInspection | null;
  readingDockViewId: string | null;
  activeSessionScopeId: string | null;
  sessionScopes: Map<string, ContextDockSessionScope>;
}

interface ContextDockActions {
  adoptDockLocation: (id: string, address?: DockViewAddress) => void;
  closeDockTab: (id: string) => string | null;
  closeOtherDockTabs: (id: string) => void;
  closeAllDockTabs: () => void;
  reorderDockTab: (id: string, toIndex: number) => DockTabPosition | null;
  dockTabToShow: (defaultViewId: string) => string;
  focusFile: (path: string) => void;
  setFileViewer: (viewer: WorkspaceFileViewer | null) => void;
  updateFileViewer: (
    intent: WorkspaceFileIntent,
    update: (viewer: WorkspaceFileViewer) => WorkspaceFileViewer,
  ) => void;
  remember: (change: Partial<WorkspaceViewMemory>) => void;
  setToolExpanded: (id: string, expanded: boolean) => void;
  activateSessionScope: (sessionId: string | null) => string | null;
  forgetSessionScopes: (openSessionIds: readonly string[]) => void;
}

function emptySessionScope(): ContextDockSessionScope {
  return {
    fileFocus: WorkspaceFileFocus.empty(),
    fileViewer: null,
    expandedToolIds: new Set<string>(),
    dockTabs: [],
    dockAddresses: new Map(),
    lastViewId: null,
    memory: EMPTY_MEMORY,
  };
}

function emptyDockState(): ContextDockState {
  return {
    inspection: null,
    readingDockViewId: null,
    activeSessionScopeId: null,
    sessionScopes: new Map(),
    ...emptySessionScope(),
  };
}

export function createContextDockStore() {
  const persistence = new ScopedPersistence<ContextDockState>(CONTEXT_DOCK_STORAGE_KEY);

  function cloneSessionScope(scope: ContextDockSessionScope): ContextDockSessionScope {
    return {
      fileFocus: scope.fileFocus,
      fileViewer: scope.fileViewer
        ? { ...scope.fileViewer, intent: { ...scope.fileViewer.intent } }
        : null,
      expandedToolIds: new Set(scope.expandedToolIds),
      dockTabs: scope.dockTabs,
      dockAddresses: scope.dockAddresses,
      lastViewId: scope.lastViewId,
      memory: scope.memory,
    };
  }

  function saveCurrentSessionScope(state: ContextDockState) {
    const scopes = new Map(state.sessionScopes);
    if (state.activeSessionScopeId)
      scopes.set(state.activeSessionScopeId, cloneSessionScope(state));
    return scopes;
  }

  function persistedSessionScopes(state: ContextDockState): [string, PersistedDockScope][] {
    return [...saveCurrentSessionScope(state)].map(([sessionId, scope]) => [
      sessionId,
      {
        dockViewIds: scope.dockTabs.map(({ viewId }) => viewId),
        dockAddresses: [...scope.dockAddresses],
        lastViewId: scope.lastViewId,
        fileFocus: { path: scope.fileFocus.path, revision: scope.fileFocus.revision.toString() },
        fileViewer: scope.fileViewer
          ? { ...scope.fileViewer.intent, mode: scope.fileViewer.mode }
          : null,
        memory: {
          ...scope.memory,
          expandedDirs: [...scope.memory.expandedDirs],
        },
      },
    ]);
  }

  function restorePersistedScope(scope: PersistedDockScope): ContextDockSessionScope {
    const { fileViewer } = scope;
    const ids = new Set(scope.dockViewIds);
    return {
      ...emptySessionScope(),
      dockTabs: [...ids].map((viewId) => ({ viewId })),
      dockAddresses: new Map(scope.dockAddresses?.filter(([id]) => ids.has(id))),
      lastViewId: scope.lastViewId,
      fileFocus: WorkspaceFileFocus.restore(scope.fileFocus.path, BigInt(scope.fileFocus.revision)),
      fileViewer: fileViewer
        ? { intent: { path: fileViewer.path, line: fileViewer.line }, mode: fileViewer.mode }
        : null,
      memory: scope.memory,
    };
  }

  const useContextDockStore = create<ContextDockState & ContextDockActions>()(
    persist(
      (set, get) => ({
        ...emptyDockState(),

        adoptDockLocation: (id, address) =>
          set((state) => {
            if (id === WORKSPACE_DOCK_CATALOG) return { lastViewId: id };
            const dockTabs = state.dockTabs.some(({ viewId }) => viewId === id)
              ? state.dockTabs
              : [...state.dockTabs, { viewId: id }];
            const previous = state.dockAddresses.get(id);
            if (
              !address ||
              (address.target === (previous?.target ?? null) &&
                address.source === (previous?.source ?? null))
            ) {
              return state.dockTabs === dockTabs && state.lastViewId === id
                ? state
                : { dockTabs, lastViewId: id };
            }
            const dockAddresses = new Map(state.dockAddresses);
            if (address.target !== null || address.source !== null) dockAddresses.set(id, address);
            else dockAddresses.delete(id);
            return { dockTabs, dockAddresses, lastViewId: id };
          }),
        closeDockTab: (id) => {
          const { dockTabs, dockAddresses, lastViewId } = get();
          const index = dockTabs.findIndex(({ viewId }) => viewId === id);
          if (index < 0) return null;
          const remaining = dockTabs.filter(({ viewId }) => viewId !== id);
          const next = (remaining[index] ?? remaining[index - 1])?.viewId ?? null;
          const addresses = new Map(dockAddresses);
          addresses.delete(id);
          set({
            dockTabs: remaining,
            dockAddresses: addresses,
            lastViewId: lastViewId === id ? next : lastViewId,
          });
          return next;
        },
        closeOtherDockTabs: (id) =>
          set((state) => {
            const tab = state.dockTabs.find(({ viewId }) => viewId === id);
            if (!tab) return state;
            const address = state.dockAddresses.get(id);
            return {
              dockTabs: [tab],
              dockAddresses: address ? new Map([[id, address]]) : new Map(),
              lastViewId: id,
            };
          }),
        closeAllDockTabs: () => set({ dockTabs: [], dockAddresses: new Map(), lastViewId: null }),
        reorderDockTab: (id, toIndex) => {
          const state = get();
          const from = state.dockTabs.findIndex(({ viewId }) => viewId === id);
          if (from < 0 || !Number.isInteger(toIndex)) return null;
          const to = Math.max(0, Math.min(state.dockTabs.length - 1, toIndex));
          if (from === to) return null;
          const dockTabs = [...state.dockTabs];
          const [tab] = dockTabs.splice(from, 1);
          dockTabs.splice(to, 0, tab!);
          set({ dockTabs });
          return { position: to + 1, total: dockTabs.length };
        },
        dockTabToShow: (defaultViewId) => {
          const { dockTabs, lastViewId } = get();
          return lastViewId !== null && dockTabs.some(({ viewId }) => viewId === lastViewId)
            ? lastViewId
            : (dockTabs[0]?.viewId ?? defaultViewId);
        },
        focusFile: (path) =>
          set((state) => ({
            fileFocus: state.fileFocus.moveTo(path),
          })),
        setFileViewer: (fileViewer) =>
          set((state) =>
            fileViewer
              ? {
                  fileViewer:
                    state.fileViewer?.intent === fileViewer.intent ? state.fileViewer : fileViewer,
                  memory: {
                    ...state.memory,
                    lastFilePath: fileViewer.intent.path,
                    expandedDirs: [
                      ...new Set([
                        ...state.memory.expandedDirs,
                        ...ancestorsOf(fileViewer.intent.path),
                      ]),
                    ],
                  },
                }
              : { fileViewer: null },
          ),
        updateFileViewer: (intent, update) => {
          const { fileViewer } = get();
          if (fileViewer?.intent !== intent) return;
          const next = update(fileViewer);
          if (next !== fileViewer) set({ fileViewer: next });
        },
        remember: (change) => set((state) => ({ memory: { ...state.memory, ...change } })),
        setToolExpanded: (id, expanded) => {
          const next = new Set(get().expandedToolIds);
          if (expanded) next.add(id);
          else next.delete(id);
          set({ expandedToolIds: next });
        },
        activateSessionScope: (sessionId) => {
          const state = get();
          if (state.activeSessionScopeId === sessionId) return state.lastViewId;
          const sessionScopes = saveCurrentSessionScope(state);
          const nextScope = sessionId ? sessionScopes.get(sessionId) : undefined;
          const scope = nextScope ? cloneSessionScope(nextScope) : emptySessionScope();
          set({
            inspection: null,
            readingDockViewId: null,
            activeSessionScopeId: sessionId,
            sessionScopes,
            ...scope,
          });
          return scope.lastViewId;
        },
        forgetSessionScopes: (openSessionIds) =>
          set((state) => {
            const open = new Set(openSessionIds);
            const sessionScopes = new Map<string, ContextDockSessionScope>();
            for (const [sessionId, scope] of state.sessionScopes) {
              if (open.has(sessionId)) sessionScopes.set(sessionId, scope);
            }
            if (state.activeSessionScopeId && open.has(state.activeSessionScopeId)) {
              return { sessionScopes };
            }
            return {
              inspection: null,
              readingDockViewId: null,
              activeSessionScopeId: null,
              sessionScopes,
              ...emptySessionScope(),
            };
          }),
      }),
      {
        name: CONTEXT_DOCK_STORAGE_KEY,
        version: 1,
        storage: createJSONStorage(() => persistence.storage),
        skipHydration: true,
        partialize: (state) => ({ sessionScopes: persistedSessionScopes(state) }),
        onRehydrateStorage: () => (_state, error) => {
          if (error) useContextDockStore.setState(emptyDockState());
        },
        merge: (persisted, current) =>
          rehydrateOrDefault(CONTEXT_DOCK_STORAGE_KEY, contextDockPersistSchema, (data) => ({
            sessionScopes: new Map<string, ContextDockSessionScope>(
              data.sessionScopes.map(([sessionId, scope]) => [
                sessionId,
                restorePersistedScope(scope),
              ]),
            ),
          }))(persisted, { ...current, ...emptyDockState() }),
      },
    ),
  );

  function activate(runtimeStore: string | null): boolean {
    if (!persistence.activate(runtimeStore, useContextDockStore)) return false;
    useContextDockStore.getState().activateSessionScope(null);
    return true;
  }

  return { store: useContextDockStore, activate };
}
export type ContextDockStore = ReturnType<typeof createContextDockStore>;
