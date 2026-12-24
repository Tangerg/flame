import { create } from "zustand";
import { installedViewProtocol } from "@flame/component-sdk/view-reference";
import { lookupExtensionByKey } from "@/extensions/selectors/extensions";
import { isFileBrowser, WORKSPACE_VIEW } from "@/features/workspace/public/views";
import { fileBrowserCompanionAttribute } from "@/features/workspace/public/fileBrowser";
import {
  compactSidebarMatches,
  type ShellLayoutStore,
  useCompactSidebar,
} from "@/features/workspace/adapters/shellLayoutStore";
import { inspectionSourceViewId } from "@/features/workspace/application/navigation";
import {
  markedDockViewId,
  resolveInspectionReturn,
  WORKSPACE_DOCK_LAUNCHER,
  WORKSPACE_SETTINGS_VIEW,
} from "@/features/workspace/public/navigation";
import {
  EMPTY_MEMORY,
  fileViewerAt,
  folderReadingScope,
  type ContextDockStore,
} from "@/features/workspace/adapters/contextDockStore";
import { sameLocation, type AppLocation, type Navigator } from "@/lib/navigation";
import { type AgentSessions } from "@/features/agent/public/services";
import { type AgentSessionLifecycle } from "@/features/agent/public/session";
import { refreshWorkspaceFileRead } from "@/features/workspace/application/workspaceQueries";
import {
  readTranscriptSource,
  transcriptSourceAt,
  transcriptSourceHref,
} from "@/ui/agent/transcript-source";
import {
  type DockViewAddress,
  type WorkspaceNavigationPort,
  type WorkspaceChatPresentation,
  type WorkspaceFolderVisit,
  type WorkspaceInspection,
  type WorkspaceViewOpen,
} from "@/features/workspace/application/navigationState";

const FOLDER_VISIT_PREFIX = "workspace-folder:";
const FILE_READER_PREFIX = "file:";

function folderVisitId(target: string | null): string | undefined {
  return target?.startsWith(FOLDER_VISIT_PREFIX) ? target : undefined;
}

function shownFolderVisit(
  view: string | null,
  target: string | null,
  current: WorkspaceFolderVisit | undefined,
): WorkspaceFolderVisit | "expired" | null {
  if (
    view === null ||
    !folderVisitId(target) ||
    (view !== "file" &&
      view !== current?.browserId &&
      !isFileBrowser(lookupExtensionByKey(WORKSPACE_VIEW, view)))
  )
    return null;
  return current?.id === target ? current : "expired";
}

// The Dock's own tab in the main pane. The Dock keeps its tabs and only takes more room.
function dockFills({ view, dock, target }: AppLocation): boolean {
  return view !== null && view === dock && folderVisitId(target) === undefined;
}

type SettingsVisit = Pick<AppLocation, "session" | "view" | "target" | "source"> & {
  prepareReturn?: () => void;
  unsubscribe: () => void;
};

export function createWorkspaceNavigation(
  navigation: Navigator,
  dockStore: ContextDockStore,
  useShellLayoutStore: ShellLayoutStore,
  viewReference: (id: string, target: string, source?: string) => string,
) {
  const useContextDockStore = dockStore.store;
  const useCompactDrawer = create(() => ({ open: false }));
  let settingsFocus: { capture: (origin?: HTMLElement) => (() => void) | undefined } | undefined;
  let settingsVisit: SettingsVisit | undefined;

  function setCompactSidebarOpen(open: boolean): void {
    if (useCompactDrawer.getState().open !== open) useCompactDrawer.setState({ open });
  }

  function addressOf({ target, source }: DockViewAddress): DockViewAddress {
    return { target, source };
  }

  function dockAddress(id: string | null): DockViewAddress {
    return (
      (id !== null ? useContextDockStore.getState().dockAddresses.get(id) : undefined) ?? {
        target: null,
        source: null,
      }
    );
  }

  function rememberWorkspaceLocation(location: AppLocation): void {
    const state = useContextDockStore.getState();
    if (state.activeSessionScopeId !== location.session) return;
    const folder = shownFolderVisit(location.view, location.target, state.folderReading?.visit);
    const closedFile = (id: string | null) =>
      id !== null &&
      (id === "file" || id.startsWith(FILE_READER_PREFIX)) &&
      !state.fileReaders.has(id);
    const closedMain = !folder && closedFile(location.view);
    const closedDock = closedFile(location.dock) ? location.dock : null;
    if (closedMain || closedDock) {
      const next = closedDock !== null ? state.closeDockTab(closedDock) : null;
      const view = closedMain ? null : location.view;
      const dock = closedDock ? next : location.dock;
      navigation.go({ view, dock, ...(view === null ? dockAddress(dock) : {}) }, { replace: true });
      return;
    }
    const shown = location.view ?? location.dock;
    if (shown && !folder) state.rememberFileReader(shown);
    const dockOpen = location.dock !== null;
    // A view over the whole workspace says nothing about the Dock beside the conversation.
    if ((dockOpen || location.view === null) && state.dockOpen !== dockOpen)
      useContextDockStore.setState({ dockOpen });
    if (!location.dock) return;
    // Another full-pane view owns the URL target even when it uses the same reader.
    state.adoptDockLocation(
      location.dock,
      location.view === null || dockFills(location) ? addressOf(location) : undefined,
    );
  }

  const stopNavigation = navigation.subscribe((next, previous) => {
    if (next.session !== previous.session || next.view !== previous.view)
      setCompactSidebarOpen(false);
    // Session observers can replace the location while this notification is being delivered.
    if (sameLocation(next, navigation.get())) rememberWorkspaceLocation(next);
  });

  function bindSessions(
    sessions: Pick<
      AgentSessions,
      "getLifecycleSnapshot" | "subscribeLifecycle" | "subscribeDraftOpened"
    >,
  ) {
    let presented = false;
    const present = ({
      storeNamespace,
      activeSessionId,
      openSessionIds,
    }: AgentSessionLifecycle) => {
      if (dockStore.activate(storeNamespace)) retireSettingsVisit();
      if (storeNamespace === null) return;
      useContextDockStore.getState().forgetSessionScopes(openSessionIds);
      if (activeSessionId && !openSessionIds.includes(activeSessionId)) return;

      const state = useContextDockStore.getState();
      if (presented && state.activeSessionScopeId === activeSessionId) return;
      presented = true;
      const location = navigation.get();
      const remembered = state.activateSessionScope(activeSessionId);
      // A link names the view it wants. Otherwise the Session comes back with the Dock it had.
      if (location.view === null && location.dock === null && remembered !== null)
        navigation.go({ dock: remembered, ...dockAddress(remembered) }, { replace: true });
      else rememberWorkspaceLocation(location);
    };
    const stops = [
      sessions.subscribeLifecycle(present),
      sessions.subscribeDraftOpened(useContextDockStore.getState().nameDraftScope),
    ];
    present(sessions.getLifecycleSnapshot());
    return () => {
      for (const stop of stops) stop();
    };
  }

  function retireSettingsVisit(): void {
    const visit = settingsVisit;
    settingsVisit = undefined;
    visit?.unsubscribe();
  }

  function beginSettingsVisit(location: AppLocation, origin?: HTMLElement): void {
    retireSettingsVisit();
    const registration = settingsFocus;
    const prepareReturn = registration?.capture(origin);
    const { session, view, target, source } = location;
    settingsVisit = {
      session,
      view,
      target,
      source,
      prepareReturn: prepareReturn
        ? () => {
            if (settingsFocus === registration) prepareReturn();
          }
        : undefined,
      unsubscribe: navigation.subscribe((location) => {
        if (location.view !== WORKSPACE_SETTINGS_VIEW || location.session !== session)
          retireSettingsVisit();
      }),
    };
  }

  function currentSettingsVisit(location: AppLocation): SettingsVisit | undefined {
    return location.view === WORKSPACE_SETTINGS_VIEW && location.session === settingsVisit?.session
      ? settingsVisit
      : undefined;
  }

  function selectChat(presentation: WorkspaceChatPresentation = "preserve-dock"): void {
    // An open Dock may stay beside chat, but must no longer replace it on narrow screens.
    useContextDockStore.setState({ readingDockViewId: null });
    if (presentation === "hide-dock") {
      navigation.go({ view: null, dock: null });
      return;
    }
    const { view, dock } = navigation.get();
    navigation.go({ view: null, ...(view !== null ? dockAddress(dock) : {}) });
  }

  function registeredView(id: string) {
    return lookupExtensionByKey(
      WORKSPACE_VIEW,
      useContextDockStore.getState().fileReaders.has(id) ? "file" : id,
    );
  }

  function resumeChatFromMaterial(showDock: boolean): boolean {
    const location = navigation.get();
    const folder = useContextDockStore.getState().folderReading?.visit;
    if (shownFolderVisit(location.view, location.target, folder)) return false;
    const reader = location.view ?? location.dock;
    if (!reader || !registeredView(reader)?.dock) return false;
    const address = addressOf(location);
    useContextDockStore.setState({ readingDockViewId: null });
    useContextDockStore.getState().adoptDockLocation(reader, address);
    navigation.go({ view: null, dock: showDock ? reader : null, ...(showDock ? address : {}) });
    return true;
  }

  function collapseDock(): void {
    const { inspection } = useContextDockStore.getState();
    const closingLauncher =
      navigation.get().dock === WORKSPACE_DOCK_LAUNCHER &&
      inspection?.viewId === WORKSPACE_DOCK_LAUNCHER;
    useContextDockStore.setState({
      readingDockViewId: null,
      inspection: closingLauncher ? null : inspection,
    });
    navigation.go({ dock: null, ...(dockFills(navigation.get()) ? { view: null } : {}) });
  }

  function dockSnapshot() {
    const location = navigation.get();
    const activeViewId = location.dock;
    const { dockTabs, fileReaders, readingDockViewId } = useContextDockStore.getState();
    return {
      open: activeViewId !== null,
      filling: dockFills(location),
      tabs: dockTabs,
      fileReaders,
      activeViewId,
      reading: readingDockViewId !== null && readingDockViewId === activeViewId,
    };
  }

  // Beside the conversation, or wherever the Dock is now.
  type DockArrival = "beside" | "in-place";
  type ViewTarget = Partial<Pick<AppLocation, "target" | "source" | "subagent">>;

  function inspectFrom(
    id: string,
    origin?: HTMLElement,
    { target, restoreOrigin }: { target?: string | null; restoreOrigin?: () => boolean } = {},
  ): void {
    if (!origin) return;
    const location = navigation.get();
    const state = useContextDockStore.getState();
    const mainViewId = dockFills(location) ? null : location.view;
    const restoreDockOnReturn =
      mainViewId === null && registeredView(id)?.dock?.restoreDockOnReturn === true;
    const returnDockId = restoreDockOnReturn ? location.dock : markedDockViewId(origin);
    const hiddenDockViewId =
      restoreDockOnReturn && location.dock === null
        ? state.dockTabToShow(WORKSPACE_DOCK_LAUNCHER)
        : null;
    const sourceViewId = mainViewId ?? (returnDockId === location.dock ? returnDockId : null);
    const transcript = target ? transcriptSourceAt("tool", origin) : undefined;
    const returnSource: WorkspaceInspection["returnSource"] =
      mainViewId !== null
        ? { kind: "main", viewId: mainViewId }
        : returnDockId !== null
          ? {
              kind: "dock",
              tab: state.dockTabs.find(({ viewId }) => viewId === returnDockId) ?? null,
            }
          : { kind: "conversation" };
    useContextDockStore.setState({
      inspection: {
        viewId: id,
        origin,
        restoreOrigin,
        activeElement: origin.ownerDocument.activeElement,
        returnSource,
        dockReturn: restoreDockOnReturn
          ? { hiddenTab: state.dockTabs.find(({ viewId }) => viewId === hiddenDockViewId) }
          : undefined,
        returnTarget: sourceViewId !== null ? location.target : null,
        returnLinkSource: sourceViewId !== null ? location.source : null,
        taskSource:
          target && transcript && transcript.sessionId === location.session
            ? { target, href: transcriptSourceHref(transcript) }
            : undefined,
        returnSubagentRunId: location.subagent,
        returnFileViewer:
          sourceViewId === null
            ? null
            : fileViewerAt(
                state,
                sourceViewId,
                mainViewId === "file" ? folderVisitId(location.target) : undefined,
              ),
        previous:
          sourceViewId !== null && state.inspection?.viewId === sourceViewId
            ? state.inspection
            : null,
      },
    });
  }

  function showDockView(
    id: string,
    arrival: DockArrival,
    origin?: HTMLElement,
    target: ViewTarget = {},
  ): void {
    const filling = arrival === "in-place" && dockFills(navigation.get());
    inspectFrom(id, origin, { target: target.target ?? undefined });
    useContextDockStore.setState({ readingDockViewId: id });
    useContextDockStore.getState().adoptDockLocation(id);
    if (arrival === "in-place" && !filling && navigation.get().view !== null) {
      navigation.go({ dock: id });
      return;
    }
    const remembered = dockAddress(id);
    navigation.go({
      view: filling ? id : null,
      dock: id,
      ...remembered,
      ...(target.target !== undefined && target.target !== remembered.target
        ? { source: null }
        : {}),
      ...target,
    });
  }

  function openView(
    id: string,
    { origin, target, source, placement }: WorkspaceViewOpen = {},
    subagent?: string | null,
  ): void {
    const location = navigation.get();
    if (id === WORKSPACE_SETTINGS_VIEW) {
      if (location.view !== id) beginSettingsVisit(location, origin);
      if (location.view !== id || target !== undefined) {
        navigation.go({ view: id, ...(target !== undefined ? { target } : {}) });
      }
      return;
    }

    const dock = registeredView(id)?.dock;
    const filling = dockFills(location);
    const shown =
      location.dock === id && (location.view === null || filling)
        ? "dock"
        : location.view === id
          ? "main"
          : undefined;
    const requested = placement ?? shown ?? dock?.defaultPlacement;
    const targetPatch: ViewTarget = {
      ...(target === undefined ? {} : { target }),
      ...(source === undefined ? {} : { source }),
      ...(subagent === undefined ? {} : { subagent }),
    };
    const newTarget =
      (target !== undefined && target !== location.target) ||
      (source !== undefined && source !== location.source) ||
      (subagent !== undefined && subagent !== location.subagent);
    const reopeningFromOutside =
      origin &&
      shown === "dock" &&
      (target !== undefined || subagent != null) &&
      markedDockViewId(origin) !== id;
    const opener = shown === undefined || newTarget || reopeningFromOutside ? origin : undefined;
    const docked = useContextDockStore.getState().dockTabs.some(({ viewId }) => viewId === id);
    if (requested === "dock" && (dock || docked || id === WORKSPACE_DOCK_LAUNCHER)) {
      const inPlace = filling && placement === undefined;
      showDockView(id, inPlace ? "in-place" : "beside", opener, targetPatch);
      return;
    }
    const fills = docked && folderVisitId(target ?? null) === undefined;
    const remembered =
      placement === "main" && shown !== "main" && fills && target === undefined
        ? dockAddress(id)
        : {};
    inspectFrom(id, opener, { target });
    navigation.go({ view: id, ...(fills ? { dock: id } : {}), ...remembered, ...targetPatch });
  }

  function closeDockView(id: string): void {
    const next = useContextDockStore.getState().closeDockTab(id);
    if (navigation.get().dock !== id) return;
    if (next !== null) showDockView(next, "in-place");
    else collapseDock();
  }

  function fillWithDock(fill: boolean): void {
    const { dock } = navigation.get();
    if (dock !== null) navigation.go({ view: fill ? dock : null, ...dockAddress(dock) });
  }

  const shownTarget = (id: string, location: AppLocation) =>
    (location.view ?? location.dock) === id ? location.target : null;

  return {
    bindSessions,
    dispose: () => {
      stopNavigation();
      retireSettingsVisit();
      settingsFocus = undefined;
    },
    useActiveViewId: () => navigation.use((location) => location.view),
    useDock: () => {
      const activeViewId = navigation.use((location) => location.dock);
      const tabs = useContextDockStore((state) => state.dockTabs);
      const fileReaders = useContextDockStore((state) => state.fileReaders);
      const reading = useContextDockStore(
        ({ readingDockViewId }) => readingDockViewId !== null && readingDockViewId === activeViewId,
      );
      const filling = navigation.use(dockFills);
      return { open: activeViewId !== null, filling, tabs, fileReaders, activeViewId, reading };
    },
    useInspection: () => useContextDockStore((state) => state.inspection),
    useMaterialLinkSource: () => navigation.use((location) => location.source),
    returnFromInspection: (inspection) => {
      const state = useContextDockStore.getState();
      if (state.inspection !== inspection) return false;
      const {
        mainViewId,
        dockViewId,
        viewId,
        previous,
        target,
        linkSource,
        subagentRunId,
        fileViewer,
      } = resolveInspectionReturn(inspection, state.dockTabs);
      useContextDockStore.setState({ inspection: previous, readingDockViewId: dockViewId });
      if (viewId && fileViewer) {
        const reader = state.fileReaders.get(viewId);
        const folderId = mainViewId === "file" ? folderVisitId(target) : undefined;
        if (folderId || (reader && !reader.pinned))
          state.setFileViewer(viewId, fileViewer, folderId);
      }
      if (dockViewId) state.adoptDockLocation(dockViewId);
      else if (inspection.dockReturn) {
        const { hiddenTab } = inspection.dockReturn;
        if (hiddenTab && state.dockTabs.includes(hiddenTab))
          state.adoptDockLocation(hiddenTab.viewId);
        else state.closeDockTab(inspection.viewId);
      }
      const replacesDock =
        dockViewId !== null ||
        inspection.dockReturn !== undefined ||
        inspection.viewId === WORKSPACE_DOCK_LAUNCHER;
      const location = navigation.get();
      const dock = replacesDock ? dockViewId : location.dock;
      navigation.go({
        view: mainViewId ?? (dockFills(location) ? dockViewId : null),
        ...(replacesDock ? { dock } : {}),
        ...(viewId ? { target, source: linkSource } : dockAddress(dock)),
        ...(viewId === "subagents" ? { subagent: subagentRunId } : {}),
      });
      return true;
    },
    useSubagentRunId: () => navigation.use((location) => location.subagent),
    openSubagentRun: (runId, origin) => {
      if (!origin) {
        let inspection = useContextDockStore.getState().inspection;
        while (
          inspection?.viewId === "subagents" &&
          inspectionSourceViewId(inspection.returnSource) === "subagents"
        ) {
          inspection = inspection.previous;
        }
        useContextDockStore.setState({ inspection });
      }
      openView("subagents", { origin }, runId);
    },
    useFileFocus: () => useContextDockStore((state) => state.fileFocus),
    useFileViewer: (viewId, folderId) =>
      useContextDockStore((state) => fileViewerAt(state, viewId, folderId)),
    useViewMemory: (folderId) =>
      useContextDockStore((state) =>
        folderId === undefined
          ? state.memory
          : (folderReadingScope(state, folderId)?.memory ?? EMPTY_MEMORY),
      ),
    remember: (change, folderId) => useContextDockStore.getState().remember(change, folderId),
    openFolder(browserId, { workspaceId, cwd }, projectId, origin) {
      if (!isFileBrowser(lookupExtensionByKey(WORKSPACE_VIEW, browserId)) || !cwd.trim())
        return false;
      const id = FOLDER_VISIT_PREFIX + crypto.randomUUID();
      // The route identifies a local visit. Only the folder picker can bind it to a directory.
      useContextDockStore.getState().setFolderVisit({ id, browserId, workspaceId, cwd, projectId });
      openView(browserId, { placement: "main", target: id, origin });
      return true;
    },
    useFolderVisit: () => {
      const view = navigation.use((location) => location.view);
      const target = navigation.use((location) => location.target);
      const folder = useContextDockStore((state) => state.folderReading?.visit);
      return shownFolderVisit(view, target, folder);
    },
    useSettingsPaneTarget: () => navigation.use((location) => location.settings),
    useViewTarget: (id) => navigation.use((location) => shownTarget(id, location)),
    useSettingsSourceViewId: () =>
      navigation.use((location) => currentSettingsVisit(location)?.view ?? null),
    registerSettingsFocusCapture: (capture) => {
      const registration = { capture };
      settingsFocus = registration;
      return () => {
        if (settingsFocus === registration) settingsFocus = undefined;
      };
    },
    useExpandedToolIds: () => useContextDockStore((state) => state.expandedToolIds),
    useSetToolExpanded: () => useContextDockStore((state) => state.setToolExpanded),
    useSidebarDrawer: () => {
      const compact = useCompactSidebar();
      const collapsed = useShellLayoutStore((state) => state.sidebarCollapsed);
      const compactOpen = useCompactDrawer((state) => state.open);
      return {
        compact,
        collapsed: compact ? !compactOpen : collapsed,
        setOpen: compact ? setCompactSidebarOpen : useShellLayoutStore.getState().setSidebarOpen,
      };
    },
    useSidebarLayout: () => ({
      layout: useShellLayoutStore((state) => state.sidebarLayout),
      save: useShellLayoutStore((state) => state.saveSidebarLayout),
    }),
    useDockLayout: () => ({
      layout: useShellLayoutStore((state) => state.dockLayout),
      save: useShellLayoutStore((state) => state.saveDockLayout),
    }),
    toggleSidebar: () => {
      if (compactSidebarMatches()) setCompactSidebarOpen(!useCompactDrawer.getState().open);
      else {
        const layout = useShellLayoutStore.getState();
        layout.setSidebarOpen(layout.sidebarCollapsed);
      }
    },
    closeCompactSidebar: () => setCompactSidebarOpen(false),
    selectChat,
    resumeChatFromMaterial,
    openView,
    replaceViewTarget: (id, target) => {
      const location = navigation.get();
      if ((location.view ?? location.dock) === id) navigation.go({ target }, { replace: true });
    },
    subscribeViewTarget: (id, listener) => {
      const current = shownTarget(id, navigation.get());
      if (current !== null) listener(current);
      return navigation.subscribe((location, previous) => {
        const target = shownTarget(id, location);
        if (target !== null && target !== shownTarget(id, previous)) listener(target);
      });
    },
    viewHref: (id, target) =>
      navigation.href({ session: "", view: id, dock: null, target: target ?? null }),
    viewReference: (id, target) => viewReference(id, target),
    taskViewReference: (id, target, openedTarget) => {
      const location = navigation.get();
      if (shownTarget(id, location) !== openedTarget) return;
      const { inspection } = useContextDockStore.getState();
      const captured = inspection?.viewId === id ? inspection.taskSource : undefined;
      const source = location.source ?? (captured?.target === openedTarget ? captured.href : null);
      const parsed = source ? URL.parse(source) : null;
      if (!source || !parsed || !readTranscriptSource(parsed)) return;
      const href = viewReference(id, target, source);
      if (href.length <= installedViewProtocol.maximumLength) return href;
    },
    selectDockView: (id) => {
      if (useContextDockStore.getState().dockTabs.some(({ viewId }) => viewId === id))
        showDockView(id, "in-place");
    },
    addDockView: (id) => showDockView(id, "in-place"),
    fillWithDock,
    closeDockView,
    closeOtherDockViews: (id) => {
      const state = useContextDockStore.getState();
      if (!state.dockTabs.some(({ viewId }) => viewId === id)) return;
      state.closeOtherDockTabs(id);
      showDockView(id, "in-place");
    },
    closeAllDockViews: () => {
      useContextDockStore.getState().closeAllDockTabs();
      collapseDock();
    },
    pinFileView: (id) => useContextDockStore.getState().pinFileView(id),
    reorderDockView: (id, toIndex) => useContextDockStore.getState().reorderDockTab(id, toIndex),
    collapseDock,
    showDock: (defaultViewId, presentation = "dock", origin) => {
      const target =
        (presentation === "when-narrow" ? navigation.get().dock : null) ??
        useContextDockStore.getState().dockTabToShow(defaultViewId);
      showDockView(target, "beside", origin);
    },
    closeView: (id) => {
      const location = navigation.get();
      if (location.view !== id) {
        if (
          location.view === null &&
          location.dock === id &&
          useContextDockStore.getState().readingDockViewId === id
        )
          collapseDock();
        return;
      }
      const visit = currentSettingsVisit(location);
      if (visit) {
        visit.prepareReturn?.();
        navigation.go({ view: visit.view, target: visit.target, source: visit.source });
        return;
      }
      if (id === WORKSPACE_DOCK_LAUNCHER && useContextDockStore.getState().inspection?.viewId === id)
        useContextDockStore.setState({ inspection: null });
      selectChat();
    },
    activeViewId: () => navigation.get().view,
    dock: dockSnapshot,
    setSettingsPane: (pane) => {
      const location = navigation.get();
      navigation.go({
        settings: pane,
        ...(location.view === WORKSPACE_SETTINGS_VIEW &&
          pane !== location.settings && { target: null }),
      });
    },
    focusFile: (path) => useContextDockStore.getState().focusFile(path),
    openFile: (
      path,
      line,
      { origin, restoreOrigin, endLine, expectedSha256, folderVisitId: folderId } = {},
    ) => {
      const location = navigation.get();
      const state = useContextDockStore.getState();
      const intent = { path, line: line ?? 0, endLine, expectedSha256 };
      if (folderId !== undefined) {
        const folder = shownFolderVisit(location.view, location.target, state.folderReading?.visit);
        if (!folder || folder === "expired" || folder.id !== folderId) return intent;
      }
      const currentFolderId = location.view === "file" ? folderVisitId(location.target) : undefined;
      const files = [...state.fileReaders];
      const viewId =
        folderId !== undefined
          ? "file"
          : ((files.find(([, reader]) => reader.pinned && reader.viewer.intent.path === path) ??
              files.find(([, reader]) => !reader.pinned))?.[0] ??
            FILE_READER_PREFIX + crypto.randomUUID());
      const shown = location.view ?? location.dock;
      const readingBesideTree =
        folderId === currentFolderId &&
        shown !== null &&
        fileViewerAt(state, shown, folderId) !== null &&
        origin?.closest(`[${fileBrowserCompanionAttribute}]`) != null;
      const remainsInReader = readingBesideTree && shown === viewId;
      const retained = fileViewerAt(state, viewId, folderId);
      const viewer =
        line === undefined && expectedSha256 === undefined && retained?.intent.path === path
          ? retained
          : { intent, place: {} };
      if (!readingBesideTree) inspectFrom(viewId, origin, { restoreOrigin });
      if (expectedSha256) void refreshWorkspaceFileRead(path);
      state.setFileViewer(viewId, viewer, folderId);
      if (!remainsInReader) {
        openView(
          viewId,
          folderId
            ? { placement: "main", target: folderId }
            : currentFolderId !== undefined
              ? { target: null }
              : undefined,
        );
      }
      return viewer.intent;
    },
    updateFileViewer: (intent, update, folderId) =>
      useContextDockStore.getState().updateFileViewer(intent, update, folderId),
    closeFile: (viewId, folderId) => {
      const location = navigation.get();
      if (folderId && (location.view !== "file" || location.target !== folderId)) return;
      useContextDockStore.getState().setFileViewer(viewId, null, folderId);
      if (location.view === viewId && !dockFills(location)) selectChat();
      if (!folderId) closeDockView(viewId);
    },
  } satisfies WorkspaceNavigationPort & {
    bindSessions: typeof bindSessions;
    dispose(): void;
  };
}
