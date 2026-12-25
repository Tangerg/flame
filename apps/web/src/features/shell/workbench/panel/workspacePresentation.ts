import { type FocusEvent } from "react";
import {
  resolveInspectionReturn,
  useWorkspaceDock,
  useWorkspaceInspection,
  WORKSPACE_DOCK_LAUNCHER,
  WORKSPACE_SETTINGS_VIEW,
} from "@/features/workspace/public/navigation";
import { type RuntimePresence } from "@/features/connection/public/serviceStatus";
import { composerFocusRegion } from "@/features/shell/workbench/panel/FloatingComposer";
import { type Translate } from "@/lib/i18n/index";
import { useInspectionFocus } from "@/features/shell/workbench/panel/useInspectionFocus";

export function returnAction(
  t: Translate,
  returning: InspectionFocus["inspectionReturn"],
  tabs: WorkspaceDock["tabs"],
  viewTitle: (id: string) => string | undefined,
): { label: string; onReturn: () => void } | undefined {
  if (!returning || returning.inspection.viewId === WORKSPACE_DOCK_LAUNCHER) return undefined;
  const { inspection, onReturn } = returning;
  return { label: returnLabel(t, inspection, tabs, viewTitle), onReturn };
}

/**
 * Whether what was read before gave up its own tab, which leaves no tab to go back to. The page
 * of a subagent has a way back of its own.
 */
export function returnsWithinTab(
  returning: InspectionFocus["inspectionReturn"],
  tabs: WorkspaceDock["tabs"],
): boolean {
  if (!returning) return false;
  const { viewId } = returning.inspection;
  return (
    viewId !== "subagents" && resolveInspectionReturn(returning.inspection, tabs).viewId === viewId
  );
}

function returnLabel(
  t: Translate,
  inspection: NonNullable<ReturnType<typeof useWorkspaceInspection>>,
  tabs: WorkspaceDock["tabs"],
  viewTitle: (id: string) => string | undefined,
): string {
  const { viewId: returnViewId, subagentRunId } = resolveInspectionReturn(inspection, tabs);
  if (returnViewId === "subagents" && subagentRunId) return t("dock.action.returnToTask");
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
  return presentedViewId === WORKSPACE_DOCK_LAUNCHER ? null : presentedViewId;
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
  const showingLauncher = dock.activeViewId === WORKSPACE_DOCK_LAUNCHER;
  const dockOpen = dock.open && (showingLauncher || dock.tabs.length > 0);
  const narrowViewId = narrowDockView(dock, dockOpen, dockFits);
  return {
    fullPaneViewId: activeMainView ?? narrowViewId,
    dockFills: dock.filling || (activeMainView === null && narrowViewId !== null),
    dockVisible: dockOpen && dockFits === true,
  };
}

// Which view the workspace presents, and where: a main view wins over the dock.
export function workspacePresentation({
  dock,
  workspaceMainViewId,
  settingsOpen,
  inspection,
  dockFits,
  runtime,
}: {
  dock: WorkspaceDock;
  workspaceMainViewId: string | null;
  settingsOpen: boolean;
  inspection: WorkspaceInspection;
  dockFits: boolean | null;
  runtime: RuntimePresence;
}) {
  // Every view reads from the Runtime, so the page that says how to reach one has the room to itself.
  const { fullPaneViewId, dockFills, dockVisible } =
    runtime === "missing"
      ? { fullPaneViewId: null, dockFills: false, dockVisible: false }
      : dockPlacement({ dock, activeMainView: workspaceMainViewId, dockFits });
  const main = fullPaneViewId !== null;
  const openViewIds = new Set(dock.tabs.map(({ viewId }) => viewId));
  if (workspaceMainViewId !== null) openViewIds.add(workspaceMainViewId);
  const mountedViewIds = mountedWorkspaceViews(openViewIds, inspection);
  const settingsMounted = mountedViewIds.delete(WORKSPACE_SETTINGS_VIEW) || settingsOpen;
  // Views mount once a conversation, a main view or an open dock can show them.
  const viewsReady =
    runtime === "reached" || (runtime === "awaited" && (workspaceMainViewId !== null || dock.open));
  return {
    settingsMounted,
    dockVisible,
    dockFills,
    mountedViewIds,
    dockAddressable: workspaceMainViewId === null || dockFills,
    fullPaneViewId,
    presentation: main ? ("main" as const) : ("dock" as const),
    presentedViewId: fullPaneViewId ?? dock.activeViewId,
    // The launcher is no tab of its own, so the Dock tabs show no selection for it.
    dockTabValue: dockTabValue(fullPaneViewId ?? dock.activeViewId),
    viewsReady,
    panelLayout: panelLayout(main, dockVisible),
    resizable: !main && dockVisible,
    // Another view over the whole workspace has a header of its own.
    dockHeaderShown: main ? dockFills : dockVisible,
    dockControlShown: viewsReady && (!main || dockFills),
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
  mounted.delete(WORKSPACE_DOCK_LAUNCHER);
  return mounted;
}
