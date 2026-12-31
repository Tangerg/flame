import {
  type ContextDockStore,
  EMPTY_MEMORY,
  fileViewerAt,
  folderReadingScope,
} from "./contextDockStore";
import type { SettingsVisits } from "./settingsVisits";
import { dockFills, shownFolderVisit, shownTarget } from "./workspaceLocation";
import type { WorkspaceNavigationPort } from "@/features/workspace/application/navigationState";
import type { Navigator } from "@/lib/navigation";

/** What a component can watch of the location and of the views that a Session keeps. */
export function createNavigationHooks(
  navigation: Navigator,
  useContextDockStore: ContextDockStore["store"],
  settingsVisits: SettingsVisits,
) {
  return {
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
    useSubagentRunId: () => navigation.use((location) => location.subagent),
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
      const view = navigation.use((location) => location.view);
      const target = navigation.use((location) => location.target);
      const folder = useContextDockStore((state) => state.folderReading?.visit);
      return shownFolderVisit({ view, target }, folder);
    },
    useSettingsPaneTarget: () => navigation.use((location) => location.settings),
    useSettingsPaneRequested: () =>
      navigation.use((location) => {
        const requested = settingsVisits.at(location)?.pane;
        return typeof requested === "string" && requested === location.settings;
      }),
    useSettingsSourceViewId: () =>
      navigation.use((location) => settingsVisits.at(location)?.view ?? null),
    useViewTarget: (id) => navigation.use((location) => shownTarget(id, location)),
    useExpandedToolIds: () => useContextDockStore((state) => state.expandedToolIds),
    useSetToolExpanded: () => useContextDockStore((state) => state.setToolExpanded),
  } satisfies Partial<WorkspaceNavigationPort>;
}
