import { useWorkspace, type WorkspaceAccess } from "@/features/workspace/public/workspace";
import { lookupExtensionPoint } from "@/extensions/selectors/extensions";
import { WORKSPACE_VIEW } from "@/features/workspace/public/views";
import { WORKSPACE_SETTINGS_VIEW } from "@/lib/navigation";
import {
  type WorkspaceChatPresentation,
  type WorkspaceDockTab,
  type WorkspacePanelLayout,
  type WorkspaceDrawer,
  type WorkspaceDockSnapshot,
  type WorkspaceFileFocusSnapshot,
  type WorkspaceFileIntent,
  type WorkspaceFileViewer,
  type WorkspaceInspection,
  type WorkspaceDockPresentation,
} from "@/features/workspace/application/navigationState";
export const WORKSPACE_DOCK_CATALOG = "catalog";

export function inspectionSourceViewId(source: WorkspaceInspection["returnSource"]): string | null {
  switch (source.kind) {
    case "main":
      return source.viewId;
    case "dock":
      return source.tab?.viewId ?? null;
    case "catalog":
      return WORKSPACE_DOCK_CATALOG;
    case "conversation":
      return null;
  }
}

export function resolveInspectionReturn(
  inspection: WorkspaceInspection,
  dockTabs: readonly WorkspaceDockTab[],
) {
  let source: WorkspaceInspection | null = inspection;
  while (
    source?.returnSource.kind === "dock" &&
    (!source.returnSource.tab || !dockTabs.includes(source.returnSource.tab))
  ) {
    source = source.previous;
  }
  const viewId = source ? inspectionSourceViewId(source.returnSource) : null;
  const mainSource = source?.returnSource.kind === "main";
  return {
    mainViewId: mainSource ? viewId : null,
    dockViewId: mainSource ? null : viewId,
    viewId,
    previous: viewId !== null ? (source?.previous ?? null) : null,
    origin: source?.origin ?? null,
    restoreOrigin: source?.restoreOrigin,
    target: viewId !== null ? (source?.returnTarget ?? null) : null,
    subagentRunId: viewId === "subagents" ? (source?.returnSubagentRunId ?? null) : null,
    fileViewer: viewId === "file" ? (source?.returnFileViewer ?? null) : null,
  };
}

export function useActiveWorkspaceViewId(): string | null {
  const workspaceAccess = useWorkspace();

  return workspaceAccess.navigation.useActiveViewId();
}

export function useWorkspaceDock(): WorkspaceDockSnapshot {
  const workspaceAccess = useWorkspace();

  return workspaceAccess.navigation.useDock();
}

export function useWorkspaceInspection(): WorkspaceInspection | null {
  const workspaceAccess = useWorkspace();

  return workspaceAccess.navigation.useInspection();
}

export function returnFromWorkspaceInspection(
  workspaceAccess: WorkspaceAccess,
  inspection: WorkspaceInspection,
): boolean {
  return workspaceAccess.navigation.returnFromInspection(inspection);
}

export function useWorkspaceFileFocus(): WorkspaceFileFocusSnapshot {
  const workspaceAccess = useWorkspace();

  return workspaceAccess.navigation.useFileFocus();
}

export function useWorkspaceFileViewer(): WorkspaceFileViewer | null {
  const workspaceAccess = useWorkspace();

  return workspaceAccess.navigation.useFileViewer();
}

export function useWorkspaceSettingsPaneTarget(): string | null {
  const workspaceAccess = useWorkspace();

  return workspaceAccess.navigation.useSettingsPaneTarget();
}

export function useExpandedWorkspaceToolIds(): Set<string> {
  const workspaceAccess = useWorkspace();

  return workspaceAccess.navigation.useExpandedToolIds();
}

export function useSetWorkspaceToolExpanded(): (id: string, expanded: boolean) => void {
  const workspaceAccess = useWorkspace();

  return workspaceAccess.navigation.useSetToolExpanded();
}

export function useSidebarDrawer(): WorkspaceDrawer {
  const workspaceAccess = useWorkspace();

  return workspaceAccess.navigation.useSidebarDrawer();
}

export function useSidebarLayout(): WorkspacePanelLayout {
  const workspaceAccess = useWorkspace();

  return workspaceAccess.navigation.useSidebarLayout();
}

export function useDockLayout(): WorkspacePanelLayout {
  const workspaceAccess = useWorkspace();

  return workspaceAccess.navigation.useDockLayout();
}

export function toggleWorkspaceSidebar(workspaceAccess: WorkspaceAccess): void {
  workspaceAccess.navigation.toggleSidebar();
}

export function selectWorkspaceChat(
  workspaceAccess: WorkspaceAccess,
  presentation?: WorkspaceChatPresentation,
): void {
  workspaceAccess.navigation.selectChat(presentation);
}

export function openWorkspaceView(
  workspaceAccess: WorkspaceAccess,
  id: string,
  origin?: HTMLElement,
): void {
  workspaceAccess.navigation.openView(id, { origin });
}

export function openWorkspaceViewInDock(
  workspaceAccess: WorkspaceAccess,
  id: string,
  origin?: HTMLElement,
): void {
  workspaceAccess.navigation.openView(id, { origin, placement: "dock" });
}

export function closeActiveWorkspaceDockView(workspaceAccess: WorkspaceAccess): boolean {
  const activeViewId = workspaceAccess.navigation.dock().activeViewId;
  if (!activeViewId) return false;
  if (activeViewId === WORKSPACE_DOCK_CATALOG) workspaceAccess.navigation.collapseDock();
  else workspaceAccess.navigation.closeDockView(activeViewId);
  return true;
}

export function collapseWorkspaceDock(workspaceAccess: WorkspaceAccess): void {
  workspaceAccess.navigation.collapseDock();
}

export function showWorkspaceDock(
  workspaceAccess: WorkspaceAccess,
  presentation?: WorkspaceDockPresentation,
  origin?: HTMLElement,
): void {
  workspaceAccess.navigation.showDock(WORKSPACE_DOCK_CATALOG, presentation, origin);
}

export function toggleWorkspaceDock(
  workspaceAccess: WorkspaceAccess,
  origin?: HTMLElement,
  presentation: "dock" | "when-narrow" = "dock",
): void {
  if (workspaceAccess.navigation.activeViewId() === WORKSPACE_DOCK_CATALOG) {
    workspaceAccess.navigation.closeView(WORKSPACE_DOCK_CATALOG);
    return;
  }
  const dock = workspaceAccess.navigation.dock();
  if (dock.open && presentation === "dock") {
    workspaceAccess.navigation.collapseDock();
    return;
  }
  const openingCatalog = !dock.tabs.length || dock.activeViewId === WORKSPACE_DOCK_CATALOG;
  showWorkspaceDock(workspaceAccess, presentation, openingCatalog ? origin : undefined);
}

export function closeWorkspaceView(workspaceAccess: WorkspaceAccess, id: string): void {
  workspaceAccess.navigation.closeView(id);
}

export function closeActiveWorkspaceView(workspaceAccess: WorkspaceAccess): boolean {
  const activeViewId = workspaceAccess.navigation.activeViewId();
  if (!activeViewId) return false;
  workspaceAccess.navigation.closeView(activeViewId);
  return true;
}

export function openWorkspaceSettingsPane(
  workspaceAccess: WorkspaceAccess,
  pane: string,
  origin?: HTMLElement,
): void {
  workspaceAccess.navigation.setSettingsPane(pane);
  workspaceAccess.navigation.openView(WORKSPACE_SETTINGS_VIEW, { origin });
}

export function openWorkspaceViewAtPath(
  workspace: WorkspaceAccess,
  viewId: string,
  path: string,
  origin?: HTMLElement,
): void {
  workspace.navigation.focusFile(path);
  workspace.navigation.openView(viewId, { origin });
}

export function openWorkspaceFile(
  workspaceAccess: WorkspaceAccess,
  path: string,
  line?: number,
  origin?: HTMLElement,
): WorkspaceFileIntent {
  return workspaceAccess.navigation.openFile(path, line, origin);
}

export function closeWorkspaceFile(workspaceAccess: WorkspaceAccess): void {
  workspaceAccess.navigation.closeFile();
}

export function useWorkspaceSubagentRunId(): string | null {
  const workspaceAccess = useWorkspace();

  return workspaceAccess.navigation.useSubagentRunId();
}

export function openWorkspaceSubagentRun(
  workspaceAccess: WorkspaceAccess,
  runId: string | null,
  origin?: HTMLElement,
): void {
  workspaceAccess.navigation.openSubagentRun(runId, origin);
}

export function openWorkspaceClientDiagnostics(
  workspaceAccess: WorkspaceAccess,
  origin?: HTMLElement,
): void {
  const views = lookupExtensionPoint(WORKSPACE_VIEW).filter(
    (view) => view.material === "diagnostics",
  );
  if (views.length === 1) {
    openWorkspaceView(workspaceAccess, views[0]!.id, origin);
  } else {
    openWorkspaceViewInDock(workspaceAccess, WORKSPACE_DOCK_CATALOG, origin);
  }
}
