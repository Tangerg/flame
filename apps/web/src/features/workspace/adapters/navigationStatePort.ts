import { create } from "zustand";
import { installedViewProtocol } from "@flame/component-sdk/view-reference";
import { lookupExtensionByKey } from "@/extensions/selectors/extensions";
import { WORKSPACE_VIEW } from "@/features/workspace/public/views";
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
  WORKSPACE_DOCK_CATALOG,
  WORKSPACE_SETTINGS_VIEW,
} from "@/features/workspace/public/navigation";
import { type ContextDockStore } from "@/features/workspace/adapters/contextDockStore";
import { sameLocation, type AppLocation, type Navigator } from "@/lib/navigation";
import { type AgentSessions } from "@/features/agent/public/services";
import { type AgentSessionLifecycle } from "@/features/agent/public/session";
import { refreshWorkspaceFileRead } from "@/features/workspace/application/workspaceQueries";
import { readTranscriptSource, transcriptSourceAt, transcriptSourceHref } from "@/ui/agent/transcript-source";
import {
  type DockViewAddress,
  type WorkspaceNavigationPort,
  type WorkspaceChatPresentation,
  type WorkspaceInspection,
  type WorkspaceViewOpen,
} from "@/features/workspace/application/navigationState";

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

  function rememberDockLocation(location: AppLocation): void {
    const state = useContextDockStore.getState();
    if (!location.dock || state.activeSessionScopeId !== location.session) return;
    // A full-pane view owns the URL target even when it uses the same reader.
    state.adoptDockLocation(location.dock, location.view === null ? addressOf(location) : undefined);
  }

  const stopNavigation = navigation.subscribe((next, previous) => {
    if (next.session !== previous.session || next.view !== previous.view)
      setCompactSidebarOpen(false);
    // Session observers can replace the location while this notification is being delivered.
    if (sameLocation(next, navigation.get())) rememberDockLocation(next);
  });

  function bindSessions(
    sessions: Pick<AgentSessions, "getLifecycleSnapshot" | "subscribeLifecycle">,
  ) {
    let initialLocation = true;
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
      const sessionId = activeSessionId || null;
      if (!initialLocation && state.activeSessionScopeId === sessionId) return;
      const location = navigation.get();
      const remembered = state.activateSessionScope(sessionId);
      // An incoming link supplies its own address. A sidebar Session switch recalls its Dock.
      if (initialLocation || location.dock !== null) rememberDockLocation(location);
      else if (location.view === null && remembered !== null) {
        navigation.go({ dock: remembered, ...dockAddress(remembered) }, { replace: true });
      }
      initialLocation = false;
    };
    const unsubscribe = sessions.subscribeLifecycle(present);
    present(sessions.getLifecycleSnapshot());
    return unsubscribe;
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
    if (presentation === "hide-dock") {
      useContextDockStore.setState({ readingDockViewId: null });
      navigation.go({ view: null, dock: null });
      return;
    }
    const { view, dock } = navigation.get();
    navigation.go({ view: null, ...(view !== null ? dockAddress(dock) : {}) });
  }

  function resumeChatFromMaterial(showDock: boolean): boolean {
    const location = navigation.get();
    const reader = location.view ?? location.dock;
    if (!location.session || !reader || !lookupExtensionByKey(WORKSPACE_VIEW, reader)?.dock)
      return false;
    const address = addressOf(location);
    useContextDockStore.setState({ readingDockViewId: null });
    useContextDockStore.getState().adoptDockLocation(reader, address);
    navigation.go({ view: null, dock: showDock ? reader : null, ...(showDock ? address : {}) });
    return true;
  }

  function collapseDock(): void {
    const { inspection } = useContextDockStore.getState();
    const closingCatalog =
      navigation.get().dock === WORKSPACE_DOCK_CATALOG &&
      inspection?.viewId === WORKSPACE_DOCK_CATALOG;
    useContextDockStore.setState({
      readingDockViewId: null,
      inspection: closingCatalog ? null : inspection,
    });
    navigation.go({ dock: null });
  }

  function dockSnapshot() {
    const activeViewId = navigation.get().dock;
    const { dockTabs, readingDockViewId } = useContextDockStore.getState();
    return {
      open: activeViewId !== null,
      tabs: dockTabs,
      activeViewId,
      reading: readingDockViewId !== null && readingDockViewId === activeViewId,
    };
  }

  type DockArrival = "open" | "switch";
  type ViewTarget = Partial<Pick<AppLocation, "target" | "source" | "subagent">>;

  function inspectFrom(
    id: string,
    origin?: HTMLElement,
    { target, restoreOrigin }: { target?: string; restoreOrigin?: () => boolean } = {},
  ): void {
    if (!origin) return;
    const location = navigation.get();
    const state = useContextDockStore.getState();
    const returnDockId = markedDockViewId(origin);
    const sourceViewId = location.view ?? (returnDockId === location.dock ? returnDockId : null);
    const transcript = target ? transcriptSourceAt("tool", origin) : undefined;
    const returnSource: WorkspaceInspection["returnSource"] =
      location.view !== null
        ? { kind: "main", viewId: location.view }
        : returnDockId === WORKSPACE_DOCK_CATALOG
          ? { kind: "catalog" }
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
        returnTarget: sourceViewId !== null ? location.target : null,
        returnLinkSource: sourceViewId !== null ? location.source : null,
        taskSource: target && transcript && transcript.sessionId === location.session
          ? { target, href: transcriptSourceHref(transcript) }
          : undefined,
        returnSubagentRunId: location.subagent,
        returnFileViewer: state.fileViewer,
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
    inspectFrom(id, origin, { target: target.target ?? undefined });
    // A Session owns its Dock tabs. Without one, the view opens in the main pane.
    if (arrival === "open" && navigation.get().session === "") {
      navigation.go({ view: id, dock: null, ...target });
      return;
    }
    useContextDockStore.setState({ readingDockViewId: id });
    useContextDockStore.getState().adoptDockLocation(id);
    if (arrival === "switch" && navigation.get().view !== null) {
      navigation.go({ dock: id });
      return;
    }
    const remembered = dockAddress(id);
    navigation.go({
      view: null,
      dock: id,
      ...remembered,
      ...(target.target !== undefined && target.target !== remembered.target ? { source: null } : {}),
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
      if (location.view === id) return;
      beginSettingsVisit(location, origin);
      navigation.go({ view: id });
      return;
    }

    const dock = lookupExtensionByKey(WORKSPACE_VIEW, id)?.dock;
    const shown =
      location.view === id ? "main" : location.view === null && location.dock === id ? "dock" : undefined;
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
      origin && shown === "dock" && target !== undefined && markedDockViewId(origin) !== id;
    const opener = shown === undefined || newTarget || reopeningFromOutside ? origin : undefined;
    if (requested === "dock" && (dock || id === WORKSPACE_DOCK_CATALOG)) {
      showDockView(id, "open", opener, targetPatch);
      return;
    }
    inspectFrom(id, opener, { target });
    navigation.go({ view: id, ...targetPatch });
  }

  function closeDockView(id: string): void {
    const state = useContextDockStore.getState();
    const next = state.closeDockTab(id);
    if (navigation.get().dock === id) showDockView(next ?? WORKSPACE_DOCK_CATALOG, "switch");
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
      const reading = useContextDockStore(
        ({ readingDockViewId }) => readingDockViewId !== null && readingDockViewId === activeViewId,
      );
      return { open: activeViewId !== null, tabs, activeViewId, reading };
    },
    useInspection: () => useContextDockStore((state) => state.inspection),
    useMaterialLinkSource: () => navigation.use((location) => location.source),
    returnFromInspection: (inspection) => {
      const state = useContextDockStore.getState();
      if (state.inspection !== inspection) return false;
      const { mainViewId, dockViewId, viewId, previous, target, linkSource, subagentRunId, fileViewer } =
        resolveInspectionReturn(inspection, state.dockTabs);
      useContextDockStore.setState({ inspection: previous, readingDockViewId: dockViewId });
      if (viewId === "file") {
        state.setFileViewer(fileViewer);
      }
      if (dockViewId) state.adoptDockLocation(dockViewId);
      const replacesDock = dockViewId !== null || inspection.viewId === WORKSPACE_DOCK_CATALOG;
      const dock = replacesDock ? dockViewId : navigation.get().dock;
      navigation.go({
        view: mainViewId,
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
    useFileViewer: () => useContextDockStore((state) => state.fileViewer),
    useViewMemory: () => useContextDockStore((state) => state.memory),
    remember: (change) => useContextDockStore.getState().remember(change),
    useSettingsPaneTarget: () => navigation.use((location) => location.settings),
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
        showDockView(id, "switch");
    },
    closeDockView,
    closeOtherDockViews: (id) => {
      const state = useContextDockStore.getState();
      if (!state.dockTabs.some(({ viewId }) => viewId === id)) return;
      state.closeOtherDockTabs(id);
      showDockView(id, "switch");
    },
    closeAllDockViews: () => {
      useContextDockStore.getState().closeAllDockTabs();
      showDockView(WORKSPACE_DOCK_CATALOG, "switch");
    },
    reorderDockView: (id, toIndex) => useContextDockStore.getState().reorderDockTab(id, toIndex),
    collapseDock,
    showDock: (defaultViewId, presentation = "dock", origin) => {
      const target =
        (presentation !== "dock" ? navigation.get().dock : null) ??
        useContextDockStore.getState().dockTabToShow(defaultViewId);
      if (presentation === "main") {
        inspectFrom(target, origin);
        navigation.go({ view: target, ...dockAddress(target) });
      } else showDockView(target, "open", origin);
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
      if (id === WORKSPACE_DOCK_CATALOG && useContextDockStore.getState().inspection?.viewId === id)
        useContextDockStore.setState({ inspection: null });
      selectChat();
    },
    activeViewId: () => navigation.get().view,
    dock: dockSnapshot,
    setSettingsPane: (pane) => navigation.go({ settings: pane }),
    focusFile: (path) => useContextDockStore.getState().focusFile(path),
    openFile: (path, line, { origin, restoreOrigin, expectedSha256 } = {}) => {
      const location = navigation.get();
      const readingBesideTree =
        (location.view ?? location.dock) === "file" &&
        origin?.closest(`[${fileBrowserCompanionAttribute}]`) != null;
      if (!readingBesideTree) inspectFrom("file", origin, { restoreOrigin });
      if (expectedSha256) void refreshWorkspaceFileRead(path);
      const intent = { path, line: line ?? 0, expectedSha256 };
      useContextDockStore.getState().setFileViewer({ intent });
      if (!readingBesideTree) openView("file");
      return intent;
    },
    updateFileViewer: (intent, update) =>
      useContextDockStore.getState().updateFileViewer(intent, update),
    closeFile: () => {
      useContextDockStore.getState().setFileViewer(null);
      if (navigation.get().view === "file") selectChat();
      closeDockView("file");
    },
  } satisfies WorkspaceNavigationPort & {
    bindSessions: typeof bindSessions;
    dispose(): void;
  };
}
