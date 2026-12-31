import {
  type ContextDockStore,
  EMPTY_MEMORY,
  fileViewerAt,
  folderReadingScope,
} from "./contextDockStore";
import type { SettingsVisits } from "./settingsVisits";
import {
  dockFills,
  sessionShown,
  shownFolderVisit,
  shownSubagentRunId,
  shownTarget,
} from "./workspaceLocation";
import type { WorkspaceNavigationPort } from "@/features/workspace/application/navigationState";
import type { Navigator } from "@/lib/navigation";

/** What a component can watch of the location and of the views that a Session keeps. */
export function createNavigationHooks(
  navigation: Navigator,
  useContextDockStore: ContextDockStore["store"],
  settingsVisits: SettingsVisits,
) {
  return {
    useActiveViewId: () => navigation.useLocation((location) => location.view),
    useSessionShown: () => navigation.useLocation(sessionShown),
    useDock: () => {
      const activeViewId = navigation.useLocation((location) => location.dock);
      const tabs = useContextDockStore((state) => state.dockTabs);
      const fileReaders = useContextDockStore((state) => state.fileReaders);
      const reading = useContextDockStore(
        ({ readingDockViewId }) => readingDockViewId !== null && readingDockViewId === activeViewId,
      );
      const filling = navigation.useLocation(dockFills);
      return { open: activeViewId !== null, filling, tabs, fileReaders, activeViewId, reading };
    },
    useInspection: () => useContextDockStore((state) => state.inspection),
    useMaterialLinkSource: () => navigation.useLocation((location) => location.source),
    useSubagentRunId: () => navigation.useLocation((location) => location.subagent),
    useShownSubagentRunId: () => navigation.useLocation(shownSubagentRunId),
    useFileFocus: () => useContextDockStore((state) => state.fileFocus),
    useFileViewer: (viewId, folderId) =>
      useContextDockStore((state) => fileViewerAt(state, viewId, folderId)),
    useViewMemory: (folderId) =>
      useContextDockStore((state) =>
        folderId === undefined
          ? state.memory
          : (folderReadingScope(state, folderId)?.memory ?? EMPTY_MEMORY),
      ),
    useFolderVisit: () => {
      const view = navigation.useLocation((location) => location.view);
      const target = navigation.useLocation((location) => location.target);
      const folder = useContextDockStore((state) => state.folderReading?.visit);
      return shownFolderVisit({ view, target }, folder);
    },
    useSettingsPaneTarget: () => navigation.useLocation((location) => location.settings),
    useSettingsPaneRequested: () =>
      navigation.useLocation((location) => {
        const requested = settingsVisits.at(location)?.pane;
        return typeof requested === "string" && requested === location.settings;
      }),
    useSettingsSourceViewId: () =>
      navigation.useLocation((location) => settingsVisits.at(location)?.view ?? null),
    useViewTarget: (id) => navigation.useLocation((location) => shownTarget(id, location)),
    useExpandedToolIds: () => useContextDockStore((state) => state.expandedToolIds),
    useSetToolExpanded: () => useContextDockStore((state) => state.setToolExpanded),
  } satisfies Partial<WorkspaceNavigationPort>;
}
