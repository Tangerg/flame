import { type FocusEvent } from "react";
import {
  resolveInspectionReturn,
  useWorkspaceDock,
  useWorkspaceInspection,
  WORKSPACE_DOCK_CATALOG,
  WORKSPACE_SETTINGS_VIEW,
} from "@/features/workspace/public/navigation";
import { composerFocusRegion } from "@/features/shell/workbench/panel/FloatingComposer";
import { type Translate } from "@/lib/i18n/index";
import { useInspectionFocus } from "@/features/shell/workbench/panel/useInspectionFocus";

export function returnAction(
  t: Translate,
  returning: InspectionFocus["inspectionReturn"],
  tabs: WorkspaceDock["tabs"],
  viewTitle: (id: string) => string | undefined,
): { label: string; onReturn: () => void } | undefined {
  if (!returning || returning.inspection.viewId === WORKSPACE_DOCK_CATALOG) return undefined;
  const { inspection, onReturn } = returning;
  return { label: returnLabel(t, inspection, tabs, viewTitle), onReturn };
}

function returnLabel(
  t: Translate,
  inspection: NonNullable<ReturnType<typeof useWorkspaceInspection>>,
  tabs: WorkspaceDock["tabs"],
  viewTitle: (id: string) => string | undefined,
): string {
  const { viewId: returnViewId, subagentRunId } = resolveInspectionReturn(inspection, tabs);
  if (returnViewId === "subagents" && subagentRunId) return t("dock.action.returnToTask");
  if (returnViewId === WORKSPACE_DOCK_CATALOG) return t("dock.action.returnToCatalog");
  const returnTitle = returnViewId ? viewTitle(returnViewId) : undefined;
  return returnTitle
    ? t("dock.action.returnToView", { view: returnTitle })
    : t("dock.action.returnToConversation");
}

export function applyComposerReadingLimit({ currentTarget, target }: FocusEvent<HTMLElement>) {
  // Portaled menus keep their opener's reading context through native focus handoffs.
  if (!currentTarget.contains(target)) return;
  const region = composerFocusRegion(target);
  // Jump and the notices act on the current frame without changing its editing or reading budget.
  if (region === "overlay") return;
  currentTarget.style.setProperty(
    "--composer-height-share",
    region === "editing" ? "1" : "calc(1 / 3)",
  );
}

export const CATALOG_VIEW_TITLE = "dock.catalog.title";

export type InspectionFocus = ReturnType<typeof useInspectionFocus>;

type WorkspaceDock = ReturnType<typeof useWorkspaceDock>;

type WorkspaceInspection = ReturnType<typeof useWorkspaceInspection>;

// Opened reading stays available when the dock cannot sit beside the conversation.
function narrowDockView(
  dock: WorkspaceDock,
  dockOpen: boolean,
  dockFits: boolean | null,
): string | null {
  return dockOpen && dockFits === false && dock.reading ? dock.activeViewId : null;
}

function dockTabValue(presentedViewId: string | null): string | null {
  return presentedViewId === WORKSPACE_DOCK_CATALOG ? null : presentedViewId;
}

function panelLayout(main: boolean, dockVisible: boolean): "main" | "dock" | "closed" {
  if (main) return "main";
  return dockVisible ? "dock" : "closed";
}

// Where the dock can sit: it needs an open view, and a main view or a too-narrow
// inspected dock takes the full pane instead.
function dockPlacement({
  dock,
  activeMainView,
  dockFits,
}: {
  dock: WorkspaceDock;
  activeMainView: string | null;
  dockFits: boolean | null;
}) {
  const showingCatalog = dock.activeViewId === WORKSPACE_DOCK_CATALOG;
  const dockOpen = dock.open && (showingCatalog || dock.tabs.length > 0);
  const fullPaneViewId = activeMainView ?? narrowDockView(dock, dockOpen, dockFits);
  return { fullPaneViewId, dockVisible: dockOpen && dockFits === true };
}

// Which view the workspace presents, and where: a main view wins over the dock.
export function workspacePresentation({
  dock,
  workspaceMainViewId,
  settingsOpen,
  inspection,
  dockFits,
  conversationReady,
}: {
  dock: WorkspaceDock;
  workspaceMainViewId: string | null;
  settingsOpen: boolean;
  inspection: WorkspaceInspection;
  dockFits: boolean | null;
  conversationReady: boolean;
}) {
  const { fullPaneViewId, dockVisible } = dockPlacement({
    dock,
    activeMainView: workspaceMainViewId,
    dockFits,
  });
  const main = fullPaneViewId !== null;
  const openViewIds = new Set(dock.tabs.map(({ viewId }) => viewId));
  if (workspaceMainViewId !== null) openViewIds.add(workspaceMainViewId);
  const mountedViewIds = mountedWorkspaceViews(openViewIds, inspection);
  const settingsMounted = mountedViewIds.delete(WORKSPACE_SETTINGS_VIEW) || settingsOpen;
  // Views mount once a conversation, a main view or an open dock can show them.
  const viewsReady = conversationReady || workspaceMainViewId !== null || dock.open;
  return {
    settingsMounted,
    dockVisible,
    openViewIds,
    mountedViewIds,
    dockAddressable: workspaceMainViewId === null,
    fullPaneViewId,
    presentation: main ? ("main" as const) : ("dock" as const),
    presentedViewId: fullPaneViewId ?? dock.activeViewId,
    // The catalog is no tab of its own, so the dock tabs show no selection for it.
    dockTabValue: dockTabValue(fullPaneViewId ?? dock.activeViewId),
    viewsReady,
    panelLayout: panelLayout(main, dockVisible),
    // The dock's tabs and resize handle show only beside the conversation.
    dockChromeVisible: !main && dockVisible,
    dockToggleShown: viewsReady && !main,
  };
}

// Keep sources mounted so a return from inspection finds the reader as left.
function mountedWorkspaceViews(
  openViewIds: ReadonlySet<string>,
  inspection: WorkspaceInspection,
): Set<string> {
  const mounted = new Set(openViewIds);
  for (let source = inspection; source; source = source.previous) {
    const { returnSource } = source;
    if (returnSource.kind === "main" && returnSource.viewId !== source.viewId)
      mounted.add(returnSource.viewId);
  }
  mounted.delete(WORKSPACE_DOCK_CATALOG);
  return mounted;
}
