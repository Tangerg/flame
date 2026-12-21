import * as stylex from "@stylexjs/stylex";
import { Group, Panel } from "react-resizable-panels";
import { Button, Tooltip } from "@flame/ui";
import { PanelHost } from "@flame/ui/panel";
import { workspaceLabels } from "@flame/ui/workspace-labels";
import { useWorkspace } from "@/features/workspace/public/workspace";
import { useCommandShortcutLabel } from "@/features/command/public/shortcutOverrides";
import { useComposer } from "@/features/composer/public/composer";
import { SettingsWindowTitleSlot } from "@/features/settings/public/windowTitle";
import {
  Fragment,
  useCallback,
  useImperativeHandle,
  useLayoutEffect,
  useRef,
  useState,
  type ReactNode,
  type Ref,
} from "react";
import { flushSync } from "react-dom";
import { clsx } from "clsx";
import { ContentVisibility } from "@/ui/index";
import {
  AgentContentCard,
  AgentContextDock,
  AgentDockRow,
  AgentDockSeparator,
  AgentDockToggle,
  type AgentDockTab,
} from "@/ui/agent/index";
import { useActiveSessionId, useAgentSessionSummary } from "@/features/agent/public/session";
import {
  useRuntimeCommandsAvailable,
  useRuntimeServiceStatus,
} from "@/features/connection/public/serviceStatus";
import { type InstalledViewIssue, useInstalledViewIssues } from "@/features/plugins/public/views";
import { registerComposerFocusPresentation } from "@/features/composer/public/focus";
import {
  toggleWorkspaceDock,
  useActiveWorkspaceViewId,
  useWorkspaceDock,
  useWorkspaceInspection,
  WORKSPACE_DOCK_CATALOG,
  WORKSPACE_SETTINGS_VIEW,
} from "@/features/workspace/public/navigation";
import { contextDockDestinationGroups } from "@/features/workspace/public/contextDockCatalog";
import {
  WORKSPACE_VIEW,
  type WorkspaceViewDisplayTitle,
  type WorkspaceViewSpec,
} from "@/features/workspace/public/views";
import { useExtensionPoint } from "@/extensions/selectors/extensions";
import { useDockLayout } from "@/features/workspace/public/sidebarDrawer";
import { shellStyles as sh } from "@/features/shell/workbench/shellStyles";
import { useT } from "@/lib/i18n/index";
import { fileIconName } from "@/ui/icons/fileIcon";
import {
  CONVERSATION_READING_MIN_PX,
  fitDockAllocation,
} from "@/features/shell/workbench/panel/shellGeometry";
import { useInspectionFocus } from "@/features/shell/workbench/panel/useInspectionFocus";
import {
  useWorkspaceViewTitles,
  workspaceFileViewTitles,
} from "@/features/shell/workbench/panel/useWorkspaceViewTitles";
import {
  CATALOG_VIEW_TITLE,
  applyComposerReadingLimit,
  fullPanePickable,
  returnAction,
  workspacePresentation,
} from "@/features/shell/workbench/panel/workspacePresentation";
import {
  ConversationPane,
  FullPaneHeader,
  paneStyles,
} from "@/features/shell/workbench/panel/ConversationPane";
import {
  DockHeader,
  type OpenDockPanel,
  WorkspaceViewPicker,
} from "@/features/shell/workbench/panel/DockHeader";
import { WorkspaceViewStack } from "@/features/shell/workbench/panel/WorkspaceViewStack";
import {
  TASK_OVERVIEW_ID,
  TaskOverviewAction,
} from "@/features/shell/workbench/panel/TaskOverview";
import { WorkspaceViewBody } from "@/features/shell/workbench/panel/WorkspaceViewBody";
import { useWorkIndexActions } from "@/features/navigation/public/workIndex";
import { type WorkspaceFolderVisit } from "@/features/workspace/public/fileBrowser";

export interface ChatPanelHandle {
  focusComposer(): void;
}

interface Props {
  ref?: Ref<ChatPanelHandle>;
}

function SessionOwnedWorkspaceState({
  sessionId,
  children,
}: {
  sessionId: string;
  children: ReactNode;
}) {
  return <Fragment key={sessionId}>{children}</Fragment>;
}

const PANEL_SIZES = {
  main: { conversation: { minSize: 0, maxSize: 0 }, dock: { minSize: "100%" } },
  closed: {
    conversation: { minSize: CONVERSATION_READING_MIN_PX },
    dock: { minSize: 0, maxSize: 0 },
  },
} as const;

const styles = stylex.create({
  pathHint: { wordBreak: "normal", overflowWrap: "anywhere" },
  // Cover the sidebar's retained slot while keeping Settings inside the workspace focus scope.
  settingsLayer: {
    position: "fixed",
    display: "flex",
    flexDirection: "column",
    insetBlock: "0 var(--island-inset, 0px)",
    insetInline: "var(--island-inset, 0px)",
  },
});

// Capacity commits can resize body portals and start ancestor observers, so the row
// publishes its allocation from animation frames before ResizeObserver delivery.
function useDockAllocation(contentMinimum: number | undefined) {
  const [allocation, setAllocation] = useState<number | null>();
  const dockRowRef = useCallback(
    (row: HTMLDivElement | null) => {
      if (!row) return;
      const view = row.ownerDocument.defaultView!;
      const measure = () =>
        fitDockAllocation(
          row.getBoundingClientRect().width,
          Number.parseFloat(view.getComputedStyle(row).columnGap),
          contentMinimum,
        );
      let current = measure();
      let frame = 0;
      let retired = false;
      setAllocation(current);
      const sample = () => {
        if (retired) return;
        frame = 0;
        const next = measure();
        if (next !== current) {
          const capacityChanged = (next === null) !== (current === null);
          current = next;
          if (capacityChanged) {
            flushSync(() => setAllocation(next));
          } else {
            setAllocation(next);
          }
        }
        if (!retired) frame = view.requestAnimationFrame(sample);
      };
      frame = view.requestAnimationFrame(sample);
      return () => {
        retired = true;
        view.cancelAnimationFrame(frame);
      };
    },
    [contentMinimum],
  );
  return [allocation, dockRowRef] as const;
}

function useDockTabs(
  viewIds: readonly string[],
  viewsById: ReadonlyMap<string, WorkspaceViewSpec>,
  fileReaders: ReturnType<typeof useWorkspaceDock>["fileReaders"],
  viewTitle: (id: string) => WorkspaceViewDisplayTitle,
  activeViewId: string | null,
) {
  const t = useT();
  const workspaceAccess = useWorkspace();
  const navigation = workspaceAccess.navigation;
  return viewIds.map((id): AgentDockTab => {
    const view = viewsById.get(id);
    const { label: title, unqualified, qualifier } = viewTitle(id);
    const Badge = view?.badge;
    const file = fileReaders.get(id);
    return {
      id,
      title,
      icon: file ? fileIconName(file.viewer.intent.path) : view?.dock?.icon,
      fileLabel: file
        ? {
            name: unqualified ?? title,
            directory: qualifier,
            path: file.viewer.intent.path,
            pinned: file.pinned,
          }
        : undefined,
      badge: Badge ? <Badge /> : undefined,
      description: file?.pinned ? t("dock.tabs.pinnedFile") : undefined,
      pin:
        file && !file.pinned
          ? { label: t("dock.tabs.pinFile"), action: () => navigation.pinFileView(id) }
          : undefined,
      active: id === activeViewId,
      onClose: () => navigation.closeDockView(id),
      closeLabel: t("dock.tabs.close", { title }),
      onCloseOthers: () => navigation.closeOtherDockViews(id),
      closeOthersLabel: t("dock.tabs.closeOthers"),
      onCloseAll: navigation.closeAllDockViews.bind(navigation),
      closeAllLabel: t("dock.tabs.closeAll"),
    };
  });
}

function StartFolderSession({ folder }: { folder: WorkspaceFolderVisit }) {
  const t = useT();
  const { canCreateSession, startSessionInFolder } = useWorkIndexActions();
  return (
    <Tooltip>
      <Button
        disabled={!canCreateSession}
        onClick={() => startSessionInFolder(folder)}
        variant="tertiary"
        size="sm"
      >
        {t("projects.home.startInFolder")}
      </Button>
      <Tooltip.Content placement="bottom end">
        <bdi dir="ltr" {...stylex.props(styles.pathHint)}>
          {folder.cwd}
        </bdi>
      </Tooltip.Content>
    </Tooltip>
  );
}

export function ChatPanel({ ref }: Props) {
  const dockShortcut = useCommandShortcutLabel("view.toggle-dock");
  const pickerRef = useRef<HTMLButtonElement>(null);
  const composerAccess = useComposer();
  const workspaceAccess = useWorkspace();
  const folderVisit = workspaceAccess.navigation.useFolderVisit();
  const folder = folderVisit === "expired" ? null : folderVisit;
  const folderName = folder
    ? (workspaceLabels([folder.cwd]).get(folder.cwd) ?? folder.cwd)
    : undefined;

  const activeMainView = useActiveWorkspaceViewId();
  const settingsSourceViewId = workspaceAccess.navigation.useSettingsSourceViewId();
  const dock = useWorkspaceDock();
  const views = useExtensionPoint(WORKSPACE_VIEW);
  const { layout: dockLayout, save: saveDockLayout } = useDockLayout();
  const [initialDockLayout] = useState(() => dockLayout ?? undefined);
  const [settingsTitleSlot, setSettingsTitleSlot] = useState<HTMLDivElement | null>(null);
  const activeSessionId = useActiveSessionId();
  const { data: activeSession } = useAgentSessionSummary(activeSessionId || undefined);
  const runtimeReady = useRuntimeCommandsAvailable();
  const conversationReady = runtimeReady || activeSession != null;
  const t = useT();
  const inspection = useWorkspaceInspection();
  const settingsOpen = activeMainView === WORKSPACE_SETTINGS_VIEW;
  // Settings covers the source presentation while its layout stays in place.
  const workspaceMainViewId = settingsOpen ? settingsSourceViewId : activeMainView;
  const viewsById = new Map(views.map((view) => [view.id, view]));
  const fileView = viewsById.get("file");
  if (fileView) {
    const titles = workspaceFileViewTitles(
      Array.from(dock.fileReaders.values(), ({ viewer }) => viewer.intent.path),
    );
    for (const [id, { viewer }] of dock.fileReaders) {
      viewsById.set(id, { ...fileView, id, ...titles.get(viewer.intent.path) });
    }
  }
  const materialViewId = workspaceMainViewId ?? dock.activeViewId;
  const contentMinimum =
    materialViewId !== null ? viewsById.get(materialViewId)?.dock?.minInlineSize : undefined;
  const [dockAllocation, dockRowRef] = useDockAllocation(contentMinimum);
  const dockAvailable = typeof dockAllocation === "number";

  const {
    settingsMounted,
    hasDockOwner,
    dockVisible,
    ownedDockViewIds,
    fullPaneViewId,
    presentation,
    presentedViewId,
    panelLayout,
    dockChromeVisible,
    dockToggleShown,
    dockTabValue,
    viewsReady,
    dockAddressable,
    openViewIds,
    mountedViewIds,
  } = workspacePresentation({
    activeSessionId,
    dock,
    workspaceMainViewId,
    settingsOpen,
    inspection,
    dockFits: dockAllocation === undefined ? null : dockAvailable,
    conversationReady,
  });
  const {
    workspaceLayerRef,
    settingsLayerRef,
    dockRef,
    catalogSearchRef,
    dockFallbackFocus,
    conversationRef,
    mainViewRef,
    presentationRef,
    inspectionReturn,
    returnToTaskSource,
    onMaterialKeyDown,
    requestComposerFocus,
  } = useInspectionFocus({
    sessionId: activeSessionId,
    inspection,
    mainViewId: activeMainView,
    workspaceFullPaneViewId: fullPaneViewId,
    dockViewId: dock.activeViewId,
    workspaceDockVisible: dockVisible,
    dockAvailable,
  });
  useLayoutEffect(
    () => registerComposerFocusPresentation(composerAccess, requestComposerFocus),
    [requestComposerFocus, composerAccess],
  );
  useImperativeHandle(ref, () => ({ focusComposer: requestComposerFocus }));

  const issues = new Map<string, InstalledViewIssue>();
  const issueForView = useInstalledViewIssues();
  for (const id of mountedViewIds) {
    if (viewsById.has(id)) continue;
    const issue = issueForView(id);
    if (issue) issues.set(id, issue);
  }
  const displayTitle = useWorkspaceViewTitles(
    viewsById,
    mountedViewIds,
    activeSessionId,
    (id) => issues.get(id)?.title,
  );
  const viewTitle = (id: string) => displayTitle(id)?.label;
  const catalog = contextDockDestinationGroups(views, displayTitle);
  const materialReturn = returnToTaskSource
    ? { label: t("dock.action.returnToTask"), onReturn: returnToTaskSource }
    : returnAction(t, inspectionReturn, dock.tabs, viewTitle);
  const { phase } = useRuntimeServiceStatus();
  const isViewLoading = (id: string) =>
    issues.get(id)?.kind === "checking" && phase !== "reconnecting" && phase !== "unavailable";
  const describePanel = (id: string): WorkspaceViewDisplayTitle =>
    id === WORKSPACE_DOCK_CATALOG
      ? { label: t(CATALOG_VIEW_TITLE) }
      : (displayTitle(id) ?? {
          label: t(
            isViewLoading(id) ? "packages.module.loading" : "workspace.view.unavailable.title",
          ),
        });
  const panelTitle = (id: string) => describePanel(id).label;

  const openPanels = new Map<string, OpenDockPanel>();
  for (const id of openViewIds) {
    if (id === WORKSPACE_DOCK_CATALOG) continue;
    openPanels.set(id, {
      label: panelTitle(id),
      filePath: dock.fileReaders.get(id)?.viewer.intent.path,
    });
  }
  const dockTabs = useDockTabs(
    ownedDockViewIds,
    viewsById,
    dock.fileReaders,
    describePanel,
    dock.activeViewId,
  );
  const panelSizes =
    panelLayout === "dock" && dockAvailable
      ? { conversation: PANEL_SIZES.closed.conversation, dock: { minSize: dockAllocation } }
      : panelLayout === "main"
        ? PANEL_SIZES.main
        : PANEL_SIZES.closed;

  return (
    <AgentContentCard
      label={t("shell.region.workspace")}
      onFocusCapture={applyComposerReadingLimit}
    >
      <ContentVisibility visible={!settingsOpen} fallbackFocus={presentationRef}>
        <div
          ref={workspaceLayerRef}
          inert={settingsOpen}
          aria-hidden={settingsOpen || undefined}
          {...stylex.props(sh.paneNarrow, settingsOpen && paneStyles.inactiveView)}
        >
          {fullPaneViewId !== null && (
            <FullPaneHeader
              viewId={fullPaneViewId}
              title={folderName ?? panelTitle(fullPaneViewId)}
              titleHint={folder?.cwd}
              dockAvailable={
                folderVisit === null &&
                hasDockOwner &&
                dockAvailable &&
                (fullPaneViewId === WORKSPACE_DOCK_CATALOG ||
                  viewsById.get(fullPaneViewId)?.dock !== undefined)
              }
              returnAction={materialReturn}
              onKeyDown={onMaterialKeyDown}
            >
              {folder && <StartFolderSession folder={folder} />}
              {folderVisit === null &&
                fullPanePickable(fullPaneViewId, hasDockOwner, viewsById) && (
                  <WorkspaceViewPicker
                    triggerRef={pickerRef}
                    key={activeSessionId}
                    groups={catalog}
                    openPanels={openPanels}
                    activeViewId={fullPaneViewId}
                    onSelect={(id, origin) =>
                      workspaceAccess.navigation.openView(id, { origin, placement: "main" })
                    }
                  />
                )}
            </FullPaneHeader>
          )}
          <AgentDockRow ref={dockRowRef} open={dockVisible} presentation={presentation}>
            <Group
              orientation="horizontal"
              defaultLayout={initialDockLayout}
              onLayoutChange={({ conversation = 0, dock = 0 }) => {
                // Retain usable reading widths relative to the group, even if the sidebar moves.
                if (conversation === 0) return;
                conversationRef.current?.style.setProperty(
                  "--conversation-width",
                  `${conversation}cqi`,
                );
                if (dock > 0) dockRef.current?.style.setProperty("--dock-open-width", `${dock}cqi`);
              }}
              onLayoutChanged={(layout, meta) => {
                if (meta.isUserInteraction) saveDockLayout(meta.requestedLayout ?? layout);
              }}
              style={{ flex: 1, width: "100%", minHeight: 0, containerType: "inline-size" }}
            >
              <Panel id="conversation" {...panelSizes.conversation} style={{ overflow: "clip" }}>
                <ConversationPane
                  ref={conversationRef}
                  hidden={presentation === "main"}
                  fullWidth={!dockVisible}
                  fallbackFocus={presentationRef}
                  ready={conversationReady}
                  sessionId={activeSessionId}
                />
              </Panel>
              {dockChromeVisible && <AgentDockSeparator label={t("dock.action.resize")} />}
              <Panel id="dock" defaultSize="36%" style={{ overflow: "clip" }} {...panelSizes.dock}>
                {viewsReady && (
                  <SessionOwnedWorkspaceState sessionId={activeSessionId}>
                    <AgentContextDock
                      value={dockTabValue}
                      onValueChange={(id) => {
                        if (id !== null) workspaceAccess.navigation.selectDockView(id);
                      }}
                      ref={dockRef}
                      inert={panelLayout === "closed"}
                      {...(presentation === "main"
                        ? { role: "presentation" }
                        : {
                            tabIndex: -1,
                            "aria-label": dock.activeViewId
                              ? panelTitle(dock.activeViewId)
                              : t("dock.tabs.label"),
                          })}
                      data-focus-inset=""
                      data-workbench-close={
                        presentation === "main" || dockVisible ? "view" : undefined
                      }
                      onKeyDown={onMaterialKeyDown}
                    >
                      {dockChromeVisible && presentedViewId !== null && (
                        <div className="agent-dock-header">
                          <DockHeader
                            key={activeSessionId}
                            activeViewId={presentedViewId}
                            tabs={dockTabs}
                            groups={catalog}
                            openPanels={openPanels}
                            fallbackFocus={dockFallbackFocus}
                            returnAction={materialReturn}
                          />
                        </div>
                      )}
                      <WorkspaceViewStack
                        presentation={presentation}
                        shown={presentation === "main" || dockVisible}
                        presentedViewId={presentedViewId}
                        addressable={dockAddressable}
                        mountedViewIds={mountedViewIds}
                        mainViewRef={settingsOpen ? undefined : mainViewRef}
                        catalogSearchRef={catalogSearchRef}
                        presentationRef={presentationRef}
                        catalog={catalog}
                        viewsById={viewsById}
                        fileViewIds={new Set(["file", ...dock.fileReaders.keys()])}
                        viewTitle={panelTitle}
                        issues={issues}
                        openPanels={openPanels}
                        folderVisit={folderVisit}
                      />
                    </AgentContextDock>
                  </SessionOwnedWorkspaceState>
                )}
              </Panel>
            </Group>
            {dockToggleShown && (
              <div className="agent-dock-control">
                <TaskOverviewAction
                  onReturn={
                    inspectionReturn?.inspection.viewId === TASK_OVERVIEW_ID
                      ? inspectionReturn.onReturn
                      : undefined
                  }
                />
                <AgentDockToggle
                  open={dockVisible}
                  shortcut={dockShortcut}
                  onToggle={(origin) =>
                    toggleWorkspaceDock(
                      workspaceAccess,
                      origin,
                      dockAvailable ? "dock" : "when-narrow",
                    )
                  }
                  showLabel={dockAvailable ? t("dock.action.show") : t("dock.action.openFull")}
                  hideLabel={t("dock.action.hide")}
                />
              </div>
            )}
          </AgentDockRow>
        </div>
      </ContentVisibility>
      {settingsMounted && (
        <ContentVisibility visible={settingsOpen} fallbackFocus={presentationRef}>
          <div
            ref={settingsLayerRef}
            inert={!settingsOpen}
            aria-hidden={!settingsOpen || undefined}
            data-workbench-close="view"
            className={clsx(
              "agent-settings-layer",
              stylex.props(styles.settingsLayer, !settingsOpen && paneStyles.inactiveView)
                .className,
            )}
          >
            <FullPaneHeader
              viewId={WORKSPACE_SETTINGS_VIEW}
              title={t("settings.title")}
              titleSlotRef={setSettingsTitleSlot}
              dockAvailable={false}
            />
            <AgentContextDock
              key={activeSessionId}
              value={WORKSPACE_SETTINGS_VIEW}
              role="presentation"
              data-focus-inset=""
              className={stylex.props(sh.paneNarrow).className}
            >
              <SettingsWindowTitleSlot.Provider value={settingsTitleSlot}>
                <PanelHost density="page">
                  <WorkspaceViewBody
                    ref={settingsOpen ? mainViewRef : undefined}
                    viewId={WORKSPACE_SETTINGS_VIEW}
                    component={viewsById.get(WORKSPACE_SETTINGS_VIEW)?.component}
                    title={t("settings.title")}
                    presentation="main"
                    insetFocusEdge={false}
                  />
                </PanelHost>
              </SettingsWindowTitleSlot.Provider>
            </AgentContextDock>
          </div>
        </ContentVisibility>
      )}
    </AgentContentCard>
  );
}
