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
  useState,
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
import {
  useActiveSessionId,
  useAgentSessionSummary,
  useConversationKey,
} from "@/features/agent/public/session";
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
  WORKSPACE_DOCK_LAUNCHER,
  WORKSPACE_SETTINGS_VIEW,
} from "@/features/workspace/public/navigation";
import {
  dockOffers,
  offeredViews,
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
  DOCK_DEFAULT_PX,
  fitDockAllocation,
} from "@/features/shell/workbench/panel/shellGeometry";
import { useInspectionFocus } from "@/features/shell/workbench/panel/useInspectionFocus";
import {
  useWorkspaceViewTitles,
  workspaceFileViewTitles,
} from "@/features/shell/workbench/panel/useWorkspaceViewTitles";
import {
  applyComposerReadingLimit,
  returnAction,
  returnsWithinTab,
  workspacePresentation,
} from "@/features/shell/workbench/panel/workspacePresentation";
import {
  ConversationPane,
  FullPaneHeader,
  paneStyles,
} from "@/features/shell/workbench/panel/ConversationPane";
import { DockHeader } from "@/features/shell/workbench/panel/DockHeader";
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
function useDockAllocation() {
  const [allocation, setAllocation] = useState<number | null>();
  const dockRowRef = useCallback((row: HTMLDivElement | null) => {
    if (!row) return;
    const view = row.ownerDocument.defaultView!;
    const measure = () =>
      fitDockAllocation(
        row.getBoundingClientRect().width,
        Number.parseFloat(view.getComputedStyle(row).columnGap),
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
  }, []);
  return [allocation, dockRowRef] as const;
}

function useDockTabs(
  tabs: ReturnType<typeof useWorkspaceDock>["tabs"],
  viewsById: ReadonlyMap<string, WorkspaceViewSpec>,
  fileReaders: ReturnType<typeof useWorkspaceDock>["fileReaders"],
  viewTitle: (id: string) => WorkspaceViewDisplayTitle,
  activeViewId: string | null,
) {
  const t = useT();
  const workspaceAccess = useWorkspace();
  const navigation = workspaceAccess.navigation;
  return tabs.map(({ viewId: id }): AgentDockTab => {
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
  const { startSessionInFolder } = useWorkIndexActions();
  const { workspaceId, cwd, projectId } = folder;
  return (
    <Tooltip>
      <Button
        onClick={() => startSessionInFolder({ workspaceId, path: cwd }, projectId)}
        variant="tertiary"
        size="sm"
      >
        {t("projects.home.startInFolder")}
      </Button>
      <Tooltip.Content placement="bottom end">
        <bdi dir="ltr" {...stylex.props(styles.pathHint)}>
          {cwd}
        </bdi>
      </Tooltip.Content>
    </Tooltip>
  );
}

export function ChatPanel({ ref }: Props) {
  const dockShortcut = useCommandShortcutLabel("view.toggle-dock");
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
  const conversationKey = useConversationKey();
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
  const viewDocks = (id: string) => viewsById.get(id)?.dock !== undefined;
  const [dockAllocation, dockRowRef] = useDockAllocation();
  const dockAvailable = typeof dockAllocation === "number";

  const {
    settingsMounted,
    dockVisible,
    dockFills,
    fullPaneViewId,
    presentation,
    presentedViewId,
    panelLayout,
    resizable,
    dockHeaderShown,
    dockControlShown,
    dockTabValue,
    viewsReady,
    dockAddressable,
    mountedViewIds,
  } = workspacePresentation({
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
    launcherRef,
    conversationRef,
    mainViewRef,
    presentationRef,
    inspectionReturn,
    returnToTaskSource,
    onMaterialKeyDown,
    requestComposerFocus,
  } = useInspectionFocus({
    conversationKey,
    inspection,
    mainViewId: activeMainView,
    workspaceFullPaneViewId: fullPaneViewId,
    dockViewId: dock.activeViewId,
    dockFills,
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
    conversationKey,
    (id) => issues.get(id)?.title,
  );
  const viewTitle = (id: string) => displayTitle(id)?.label;
  const offers = dockOffers(offeredViews(views, activeSessionId), displayTitle);
  const materialReturn = returnToTaskSource
    ? { label: t("dock.action.returnToTask"), onReturn: returnToTaskSource }
    : returnAction(t, inspectionReturn, dock.tabs, viewTitle);
  const { phase } = useRuntimeServiceStatus();
  const isViewLoading = (id: string) =>
    issues.get(id)?.kind === "checking" && phase !== "reconnecting" && phase !== "unavailable";
  const describePanel = (id: string): WorkspaceViewDisplayTitle =>
    displayTitle(id) ?? {
      label: t(isViewLoading(id) ? "common.loading" : "workspace.view.unavailable.title"),
    };
  const panelTitle = (id: string) => describePanel(id).label;
  const dockTabs = useDockTabs(
    dock.tabs,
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
          {fullPaneViewId !== null && !dockFills && (
            <FullPaneHeader
              viewId={fullPaneViewId}
              title={folderName ?? panelTitle(fullPaneViewId)}
              titleHint={folder?.cwd}
              dockAvailable={
                folderVisit === null && dockAvailable && viewDocks(fullPaneViewId)
              }
              returnAction={materialReturn}
              onKeyDown={onMaterialKeyDown}
            >
              {folder && <StartFolderSession folder={folder} />}
            </FullPaneHeader>
          )}
          <AgentDockRow
            ref={dockRowRef}
            open={dockVisible || dockFills}
            presentation={presentation}
          >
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
                  belowHeader={!dockFills}
                  fullWidth={!dockVisible}
                  fallbackFocus={presentationRef}
                  ready={conversationReady}
                  sessionId={activeSessionId}
                />
              </Panel>
              {resizable && <AgentDockSeparator label={t("dock.action.resize")} />}
              <Panel
                id="dock"
                defaultSize={DOCK_DEFAULT_PX}
                style={{ overflow: "clip" }}
                {...panelSizes.dock}
              >
                {viewsReady && (
                  <Fragment key={conversationKey}>
                    <AgentContextDock
                      value={dockTabValue}
                      onValueChange={(id) => {
                        if (id !== null) workspaceAccess.navigation.selectDockView(id);
                      }}
                      ref={dockRef}
                      inert={panelLayout === "closed"}
                      {...(presentation === "main" && !dockFills
                        ? { role: "presentation" }
                        : {
                            tabIndex: -1,
                            "aria-label":
                              dock.activeViewId && dock.activeViewId !== WORKSPACE_DOCK_LAUNCHER
                                ? panelTitle(dock.activeViewId)
                                : t("dock.tabs.label"),
                          })}
                      data-focus-inset=""
                      data-workbench-close={
                        presentation === "main" || dockVisible ? "view" : undefined
                      }
                      onKeyDown={onMaterialKeyDown}
                    >
                      {dockHeaderShown && (
                        <DockHeader
                          tabs={dockTabs}
                          offers={offers}
                          filling={dockFills}
                          canFill={dockAvailable && dock.tabs.length > 0}
                          fallbackFocus={() => conversationRef.current}
                          returnAction={
                            returnToTaskSource || returnsWithinTab(inspectionReturn, dock.tabs)
                              ? materialReturn
                              : undefined
                          }
                        />
                      )}
                      <WorkspaceViewStack
                        presentation={presentation}
                        tabbed={dockFills || presentation === "dock"}
                        shown={presentation === "main" || dockVisible}
                        presentedViewId={presentedViewId}
                        addressable={dockAddressable}
                        mountedViewIds={mountedViewIds}
                        mainViewRef={settingsOpen ? undefined : mainViewRef}
                        launcherRef={launcherRef}
                        presentationRef={presentationRef}
                        offers={offers}
                        viewsById={viewsById}
                        fileViewIds={new Set(["file", ...dock.fileReaders.keys()])}
                        viewTitle={panelTitle}
                        issues={issues}
                        folderVisit={folderVisit}
                      />
                    </AgentContextDock>
                  </Fragment>
                )}
              </Panel>
            </Group>
            {dockControlShown && (
              <div className="agent-dock-control">
                {activeSessionId && (
                  <TaskOverviewAction
                    onReturn={
                      inspectionReturn?.inspection.viewId === TASK_OVERVIEW_ID
                        ? inspectionReturn.onReturn
                        : undefined
                    }
                  />
                )}
                <AgentDockToggle
                  open={dockVisible || dockFills}
                  shortcut={dockShortcut}
                  onToggle={(button, draft) => {
                    // A draft beside the Dock stays in view, so it keeps the caret.
                    if (dockAvailable)
                      toggleWorkspaceDock(workspaceAccess, draft ? undefined : button);
                    else toggleWorkspaceDock(workspaceAccess, draft ?? button, "when-narrow");
                  }}
                  showLabel={t("dock.action.show")}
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
              key={conversationKey}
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
