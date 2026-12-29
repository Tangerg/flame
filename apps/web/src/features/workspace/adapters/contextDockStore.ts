import { z } from "zod";
import { create } from "zustand";
import { createJSONStorage, persist } from "zustand/middleware";
import { rehydrateOrDefault, ScopedPersistence } from "@/lib/persistedStore";
import { WORKSPACE_DOCK_LAUNCHER } from "@/features/workspace/application/navigation";
import type {
  DockTabPosition,
  DockViewAddress,
  WorkspaceDockTab,
  WorkspaceFileIntent,
  WorkspaceFileReader,
  WorkspaceFileViewer,
  WorkspaceFolderVisit,
  WorkspaceInspection,
  WorkspaceViewMemory,
} from "@/features/workspace/application/navigationState";
const CONTEXT_DOCK_STORAGE_KEY = "flame.context-dock.by-runtime-store";

const NON_NEGATIVE_DECIMAL = /^(0|[1-9]\d*)$/;

const persistedReaderSchema = z.object({
  pinned: z.boolean(),
  path: z.string(),
  line: z.number().int().nonnegative(),
  endLine: z.number().int().positive().optional(),
  mode: z.enum(["source", "rendered"]).optional(),
});

const persistedDockScopeSchema = z.object({
  dockViewIds: z.array(z.string().refine((id) => id !== WORKSPACE_DOCK_LAUNCHER)),
  dockAddresses: z.array(
    z.tuple([
      z.string(),
      z.object({ target: z.string().nullable(), source: z.string().nullable() }),
    ]),
  ),
  lastViewId: z.string().nullable(),
  dockOpen: z.boolean(),
  fileFocus: z.object({ path: z.string(), revision: z.string().regex(NON_NEGATIVE_DECIMAL) }),
  fileReaders: z.array(z.tuple([z.string(), persistedReaderSchema])),
  memory: z.object({
    expandedDirs: z.array(z.string()),
    lastFilePath: z.string().nullable(),
  }),
});

const contextDockPersistSchema = z.object({
  sessionScopes: z.array(z.tuple([z.string(), persistedDockScopeSchema])),
});

type PersistedDockScope = z.infer<typeof persistedDockScopeSchema>;

export const EMPTY_MEMORY: WorkspaceViewMemory = {
  expandedDirs: [],
  lastFilePath: null,
};

function memoryAtFile(memory: WorkspaceViewMemory, path: string): WorkspaceViewMemory {
  const parts = path.split("/").slice(0, -1);
  const ancestors = parts.map((_, index) => parts.slice(0, index + 1).join("/"));
  return {
    lastFilePath: path,
    expandedDirs: [...new Set([...memory.expandedDirs, ...ancestors])],
  };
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

interface FolderReadingScope {
  visit: WorkspaceFolderVisit;
  fileViewer: WorkspaceFileViewer | null;
  memory: WorkspaceViewMemory;
}

interface ContextDockSessionScope {
  fileReaders: ReadonlyMap<string, WorkspaceFileReader>;
  memory: WorkspaceViewMemory;
  dockTabs: readonly WorkspaceDockTab[];
  dockAddresses: ReadonlyMap<string, DockViewAddress>;
  lastViewId: string | null;
  dockOpen: boolean;
  fileFocus: WorkspaceFileFocus;
  expandedToolIds: Set<string>;
}

interface ContextDockState extends ContextDockSessionScope {
  folderReading: FolderReadingScope | null;
  inspection: WorkspaceInspection | null;
  readingDockViewId: string | null;
  activeSessionScopeId: string | null;
  inactiveSessions: Map<string, ContextDockSessionScope>;
}

interface ContextDockActions {
  adoptDockLocation: (id: string, address?: DockViewAddress) => void;
  /** Returns the tab that takes its place. */
  closeDockTab: (id: string) => string | null;
  closeOtherDockTabs: (id: string) => void;
  closeAllDockTabs: () => void;
  pinFileView: (id: string) => void;
  reorderDockTab: (id: string, toIndex: number) => DockTabPosition | null;
  dockTabToShow: (defaultViewId: string) => string;
  focusFile: (path: string) => void;
  rememberFileReader: (id: string) => void;
  setFolderVisit: (visit: WorkspaceFolderVisit | null) => void;
  setFileViewer: (
    viewId: string,
    viewer: WorkspaceFileViewer | null,
    folderVisitId?: string,
  ) => void;
  updateFileViewer: (
    intent: WorkspaceFileIntent,
    update: (viewer: WorkspaceFileViewer) => WorkspaceFileViewer,
    folderVisitId?: string,
  ) => void;
  remember: (change: Partial<WorkspaceViewMemory>, folderVisitId?: string) => void;
  setToolExpanded: (id: string, expanded: boolean) => void;
  // "" is the page a new Session starts on. Its Dock is kept like any other.
  // Returns the view its Dock was open on.
  activateSessionScope: (sessionId: string | null) => string | null;
  /** The Dock opened beside a draft goes on with the Session its first message starts. */
  nameDraftScope: (sessionId: string) => void;
  forgetSessionScopes: (openSessionIds: readonly string[]) => void;
}

function emptySessionScope(): ContextDockSessionScope {
  return {
    fileFocus: WorkspaceFileFocus.empty(),
    fileReaders: new Map(),
    expandedToolIds: new Set<string>(),
    dockTabs: [],
    dockAddresses: new Map(),
    lastViewId: null,
    dockOpen: false,
    memory: EMPTY_MEMORY,
  };
}

function emptyDockState(): ContextDockState {
  return {
    folderReading: null,
    inspection: null,
    readingDockViewId: null,
    activeSessionScopeId: null,
    inactiveSessions: new Map(),
    ...emptySessionScope(),
  };
}

export function folderReadingScope(
  state: ContextDockState,
  folderVisitId: string,
): FolderReadingScope | undefined {
  const folder = state.folderReading;
  return folder?.visit.id === folderVisitId ? folder : undefined;
}

export function fileViewerAt(
  state: ContextDockState,
  viewId: string,
  folderVisitId?: string,
): WorkspaceFileViewer | null {
  return (
    (folderVisitId === undefined
      ? state.fileReaders.get(viewId)?.viewer
      : folderReadingScope(state, folderVisitId)?.fileViewer) ?? null
  );
}

function keepFileReaders(
  files: ReadonlyMap<string, WorkspaceFileReader>,
  tabs: readonly WorkspaceDockTab[],
): ReadonlyMap<string, WorkspaceFileReader> {
  const closed = [...files].filter(
    ([id, reader]) => reader.pinned && !tabs.some(({ viewId }) => viewId === id),
  );
  if (closed.length === 0) return files;
  const next = new Map(files);
  for (const [id] of closed) {
    next.delete(id);
  }
  return next;
}

function rememberedTab({ dockTabs, lastViewId }: ContextDockSessionScope): string | null {
  const last = dockTabs.find(({ viewId }) => viewId === lastViewId);
  return (last ?? dockTabs[0])?.viewId ?? null;
}

export function createContextDockStore() {
  const persistence = new ScopedPersistence<ContextDockState>(CONTEXT_DOCK_STORAGE_KEY);

  // Retire the old reader intents so late page loads cannot update a reopened Session.
  function parkSession(scope: ContextDockSessionScope): ContextDockSessionScope {
    return {
      fileFocus: scope.fileFocus,
      fileReaders: new Map(
        [...scope.fileReaders].map(([id, { pinned, viewer }]) => [
          id,
          { pinned, viewer: { ...viewer, intent: { ...viewer.intent } } },
        ]),
      ),
      expandedToolIds: new Set(scope.expandedToolIds),
      dockTabs: scope.dockTabs,
      dockAddresses: scope.dockAddresses,
      lastViewId: scope.lastViewId,
      dockOpen: scope.dockOpen,
      memory: scope.memory,
    };
  }

  function persistedSessionScopes(state: ContextDockState): [string, PersistedDockScope][] {
    const scopes = [...state.inactiveSessions];
    if (state.activeSessionScopeId !== null) scopes.push([state.activeSessionScopeId, state]);
    return scopes.map(([sessionId, scope]) => [
      sessionId,
      {
        dockViewIds: scope.dockTabs.map(({ viewId }) => viewId),
        dockAddresses: [...scope.dockAddresses],
        lastViewId: scope.lastViewId,
        dockOpen: scope.dockOpen,
        fileFocus: { path: scope.fileFocus.path, revision: scope.fileFocus.revision.toString() },
        fileReaders: [...scope.fileReaders].map(([id, { pinned, viewer }]) => {
          const { path, line, endLine } = viewer.intent;
          return [id, { path, line, endLine, mode: viewer.mode, pinned }];
        }),
        memory: {
          ...scope.memory,
          expandedDirs: [...scope.memory.expandedDirs],
        },
      },
    ]);
  }

  function restorePersistedScope(scope: PersistedDockScope): ContextDockSessionScope {
    const ids = new Set(scope.dockViewIds);
    return {
      ...emptySessionScope(),
      dockTabs: [...ids].map((viewId) => ({ viewId })),
      dockAddresses: new Map(scope.dockAddresses.filter(([id]) => ids.has(id))),
      lastViewId: scope.lastViewId,
      dockOpen: scope.dockOpen,
      fileFocus: WorkspaceFileFocus.restore(scope.fileFocus.path, BigInt(scope.fileFocus.revision)),
      fileReaders: new Map(
        scope.fileReaders.map(([id, { mode, pinned, ...intent }]) => [
          id,
          { pinned, viewer: { intent, mode, place: {} } },
        ]),
      ),
      memory: scope.memory,
    };
  }

  const useContextDockStore = create<ContextDockState & ContextDockActions>()(
    persist(
      (set, get) => ({
        ...emptyDockState(),

        adoptDockLocation: (id, address) =>
          set((state) => {
            if (id === WORKSPACE_DOCK_LAUNCHER) return { lastViewId: id };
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
            if (address.target !== null || address.source !== null) {
              dockAddresses.set(id, address);
            } else {
              dockAddresses.delete(id);
            }
            return { dockTabs, dockAddresses, lastViewId: id };
          }),
        closeDockTab: (id) => {
          const { dockTabs, dockAddresses, lastViewId, fileReaders } = get();
          const index = dockTabs.findIndex(({ viewId }) => viewId === id);
          if (index < 0) return rememberedTab(get());
          const remaining = dockTabs.filter(({ viewId }) => viewId !== id);
          const next = (remaining[index] ?? remaining[index - 1])?.viewId ?? null;
          const addresses = new Map(dockAddresses);
          addresses.delete(id);
          set({
            dockTabs: remaining,
            dockAddresses: addresses,
            fileReaders: keepFileReaders(fileReaders, remaining),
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
              fileReaders: keepFileReaders(state.fileReaders, [tab]),
              lastViewId: id,
            };
          }),
        closeAllDockTabs: () =>
          set((state) => ({
            dockTabs: [],
            dockAddresses: new Map(),
            fileReaders: keepFileReaders(state.fileReaders, []),
            lastViewId: null,
          })),
        pinFileView: (id) =>
          set((state) => {
            const reader = state.fileReaders.get(id);
            if (!reader || reader.pinned || !state.dockTabs.some(({ viewId }) => viewId === id)) {
              return state;
            }
            return { fileReaders: new Map(state.fileReaders).set(id, { ...reader, pinned: true }) };
          }),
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
        dockTabToShow: (defaultViewId) => rememberedTab(get()) ?? defaultViewId,
        focusFile: (path) =>
          set((state) => ({
            fileFocus: state.fileFocus.moveTo(path),
          })),
        rememberFileReader: (id) =>
          set((state) => {
            const path = state.fileReaders.get(id)?.viewer.intent.path;
            return path === undefined || path === state.memory.lastFilePath
              ? state
              : { memory: memoryAtFile(state.memory, path) };
          }),
        setFolderVisit: (visit) =>
          set({ folderReading: visit ? { visit, fileViewer: null, memory: EMPTY_MEMORY } : null }),
        setFileViewer: (viewId, next, folderVisitId) =>
          set((state) => {
            const current = fileViewerAt(state, viewId, folderVisitId);
            const viewer = next && current?.intent === next.intent ? current : next;
            if (folderVisitId !== undefined) {
              const folder = folderReadingScope(state, folderVisitId);
              if (!folder) return state;
              return {
                folderReading: {
                  ...folder,
                  fileViewer: viewer,
                  memory: viewer ? memoryAtFile(folder.memory, viewer.intent.path) : folder.memory,
                },
              };
            }
            const files = new Map(state.fileReaders);
            if (!viewer) {
              files.delete(viewId);
              return { fileReaders: files };
            }
            files.set(viewId, { viewer, pinned: files.get(viewId)?.pinned ?? false });
            return {
              fileReaders: files,
              memory: memoryAtFile(state.memory, viewer.intent.path),
            };
          }),
        updateFileViewer: (intent, update, folderVisitId) =>
          set((state) => {
            if (folderVisitId !== undefined) {
              const folder = folderReadingScope(state, folderVisitId);
              if (folder?.fileViewer?.intent !== intent) return state;
              const fileViewer = update(folder.fileViewer);
              return fileViewer === folder.fileViewer
                ? state
                : { folderReading: { ...folder, fileViewer } };
            }
            for (const [id, reader] of state.fileReaders) {
              if (reader.viewer.intent !== intent) continue;
              const viewer = update(reader.viewer);
              return viewer === reader.viewer
                ? state
                : { fileReaders: new Map(state.fileReaders).set(id, { ...reader, viewer }) };
            }
            return state;
          }),
        remember: (change, folderVisitId) =>
          set((state) => {
            if (folderVisitId === undefined) return { memory: { ...state.memory, ...change } };
            const folder = folderReadingScope(state, folderVisitId);
            return folder
              ? { folderReading: { ...folder, memory: { ...folder.memory, ...change } } }
              : state;
          }),
        setToolExpanded: (id, expanded) => {
          const next = new Set(get().expandedToolIds);
          if (expanded) {
            next.add(id);
          } else {
            next.delete(id);
          }
          set({ expandedToolIds: next });
        },
        activateSessionScope: (sessionId) => {
          const state = get();
          if (state.activeSessionScopeId === sessionId) {
            return state.dockOpen ? state.lastViewId : null;
          }
          const inactiveSessions = new Map(state.inactiveSessions);
          if (state.activeSessionScopeId !== null) {
            inactiveSessions.set(state.activeSessionScopeId, parkSession(state));
          }
          const scope =
            (sessionId !== null ? inactiveSessions.get(sessionId) : undefined) ??
            emptySessionScope();
          if (sessionId !== null) inactiveSessions.delete(sessionId);
          set({
            inspection: null,
            readingDockViewId: null,
            activeSessionScopeId: sessionId,
            inactiveSessions,
            ...scope,
          });
          return scope.dockOpen ? scope.lastViewId : null;
        },
        nameDraftScope: (sessionId) =>
          set((state) =>
            state.activeSessionScopeId === "" ? { activeSessionScopeId: sessionId } : state,
          ),
        forgetSessionScopes: (openSessionIds) =>
          set((state) => {
            const open = new Set(["", ...openSessionIds]);
            const inactiveSessions = new Map<string, ContextDockSessionScope>();
            for (const [sessionId, scope] of state.inactiveSessions) {
              if (open.has(sessionId)) inactiveSessions.set(sessionId, scope);
            }
            if (state.activeSessionScopeId !== null && open.has(state.activeSessionScopeId)) {
              return { inactiveSessions };
            }
            return {
              inspection: null,
              readingDockViewId: null,
              activeSessionScopeId: null,
              inactiveSessions,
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
          rehydrateOrDefault(
            CONTEXT_DOCK_STORAGE_KEY,
            contextDockPersistSchema.transform(({ sessionScopes }) => ({
              inactiveSessions: new Map(
                sessionScopes.map(([sessionId, scope]) => [
                  sessionId,
                  restorePersistedScope(scope),
                ]),
              ),
            })),
          )(persisted, { ...current, ...emptyDockState() }),
      },
    ),
  );

  function activate(runtimeStore: string | null): boolean {
    if (!persistence.activate(runtimeStore, useContextDockStore)) return false;
    useContextDockStore.getState().setFolderVisit(null);
    useContextDockStore.getState().activateSessionScope(null);
    return true;
  }

  return { store: useContextDockStore, activate };
}
export type ContextDockStore = ReturnType<typeof createContextDockStore>;
