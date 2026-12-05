export {
  WORKSPACE_DOCK_CATALOG,
  useWorkspaceSubagentRunId,
  openWorkspaceSubagentRun,
  closeActiveWorkspaceDockView,
  closeActiveWorkspaceView,
  collapseWorkspaceDock,
  closeWorkspaceView,
  closeWorkspaceFile,
  openWorkspaceFile,
  openWorkspaceViewAtPath,
  openWorkspaceSettingsPane,
  openWorkspaceView,
  openWorkspaceViewInDock,
  selectWorkspaceChat,
  useWorkspaceFileFocus,
  useActiveWorkspaceViewId,
  showWorkspaceDock,
  toggleWorkspaceDock,
  toggleWorkspaceSidebar,
  useWorkspaceDock,
  useWorkspaceInspection,
  returnFromWorkspaceInspection,
  useExpandedWorkspaceToolIds,
  useSetWorkspaceToolExpanded,
  useWorkspaceFileViewer,
  useWorkspaceSettingsPaneTarget,
  resolveInspectionReturn,
} from "@/features/workspace/application/navigation";
export { WORKSPACE_SETTINGS_VIEW } from "@/lib/navigation";
export type { WorkspaceInspection } from "@/features/workspace/application/navigationState";

// The Dock view an element renders in, so an inspection opened from it returns there.
const dockViewAttribute = "data-dock-view-id";

export function dockViewMarker(viewId: string | undefined): { [dockViewAttribute]?: string } {
  return viewId === undefined ? {} : { [dockViewAttribute]: viewId };
}

export function markedDockViewId(element: HTMLElement): string | null {
  return element.closest(`[${dockViewAttribute}]`)?.getAttribute(dockViewAttribute) ?? null;
}
