import * as stylex from "@stylexjs/stylex";
import { Button, focusBar, PaneSplit, Tabs, Tooltip, type ViewTab } from "@flame/ui";
import { useFolderName } from "./startingPlace";
import { useWorkspace } from "@/features/workspace/public/workspace";
import { useCommandShortcutLabel } from "@/features/command/public/shortcutOverrides";
import { useComposer } from "@/features/composer/public/composer";
import { handleSettingsFind } from "@/features/settings/public/SettingsPage";
import { SettingsWindowTitleSlot } from "@/features/settings/public/windowTitle";
import {
  Fragment,
  useCallback,
  useImperativeHandle,
  useLayoutEffect,
  useRef,
  useState,
  type Ref,
} from "react";
import { flushSync } from "react-dom";
import { ContentVisibility } from "@/ui/index";
import { AgentContextDock, AgentDockRow, AgentDockToggle, AgentWorkArea } from "@/ui/agent/index";
import { plane } from "@/ui/agent/planes";
import { shell } from "@/ui/agent/shell.stylex";
import { useActiveSessionId, useConversationKey } from "@/features/agent/public/session";
import { useRuntimePresence } from "@/features/connection/public/serviceStatus";
import { ReloadMessageScope } from "@/features/plugins/public/reloadMessage";
import { type InstalledViewIssue, useInstalledViewIssues } from "@/features/plugins/public/views";
import { registerComposerFocusPresentation } from "@/features/composer/public/focus";
import {
  closeWorkspaceView,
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
import { useStartupHold } from "@/lib/startup";
import { iconGlyph } from "@/ui/icons/index";
import { fileIconGlyph } from "@/ui/icons/fileIcon";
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
  TaskOverview,
  type TaskOverviewHandle,
} from "@/features/shell/workbench/panel/TaskOverview";
import type { CommandMenuAction } from "@/features/command/public/commands";
import { WorkspaceViewBody } from "@/features/shell/workbench/panel/WorkspaceViewBody";
import { WorkspaceWindowHeader } from "@/features/shell/workbench/panel/WorkspaceWindowHeader";
import { useWorkIndexActions } from "@/features/navigation/public/workIndex";
import { type WorkspaceFolderVisit } from "@/features/workspace/public/fileBrowser";

export interface ChatPanelHandle {
  focusComposer(): void;
  prepareTaskOverview(): CommandMenuAction | null;
}

interface Props {
  ref?: Ref<ChatPanelHandle>;
}

const styles = stylex.create({
  pathHint: { wordBreak: "normal", overflowWrap: "anywhere" },
  // Cover the sidebar's retained slot while keeping Settings inside the workspace focus scope.
  settingsLayer: {
    position: "fixed",
    inset: 0,
    display: "flex",
    flexDirection: "column",
    paddingInline: shell.gap,
    paddingBlockEnd: shell.gap,
  },
});

const RESTS_AFTER_MS = 250;

// Capacity commits can resize body portals and start ancestor observers, so while the row
// changes its size it publishes its allocation from animation frames before ResizeObserver
// delivery.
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
    let resizedAt = 0;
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
      if (!retired && view.performance.now() - resizedAt < RESTS_AFTER_MS) {
        frame = view.requestAnimationFrame(sample);
      }
    };
    const resized = new ResizeObserver(() => {
      resizedAt = view.performance.now();
      frame ||= view.requestAnimationFrame(sample);
    });
    resized.observe(row);
    return () => {
      retired = true;
      resized.disconnect();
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
) {
  const t = useT();
  return tabs.map(({ viewId: id }): ViewTab => {
    const view = viewsById.get(id);
    const { label: title, unqualified, qualifier } = viewTitle(id);
    const Badge = view?.badge;
    const file = fileReaders.get(id);
    return {
      id,
      title,
      icon: file
        ? fileIconGlyph(file.viewer.intent.path)
        : iconGlyph(view?.dock?.icon ?? "panel-r"),
      display: file && qualifier ? { name: unqualified ?? title, detail: qualifier } : undefined,
      file: file ? { path: file.viewer.intent.path, pinned: file.pinned } : undefined,
      badge: Badge ? <Badge /> : undefined,
      description: file?.pinned ? t("dock.tabs.pinnedFile") : undefined,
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
  const folderName = useFolderName(folder?.workspaceId, folder?.cwd);

  const activeMainView = useActiveWorkspaceViewId();
  const settingsSourceViewId = workspaceAccess.navigation.useSettingsSourceViewId();
  const dock = useWorkspaceDock();
  const views = useExtensionPoint(WORKSPACE_VIEW);
  const { layout: dockLayout, save: saveDockLayout } = useDockLayout();
  const [settingsTitleSlot, setSettingsTitleSlot] = useState<HTMLDivElement | null>(null);
  const activeSessionId = useActiveSessionId();
  const conversationKey = useConversationKey();
  const runtime = useRuntimePresence();
  useStartupHold(runtime === "awaited");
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
    runtime,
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
  const taskOverview = useRef<TaskOverviewHandle>(null);
  useImperativeHandle(ref, () => ({
    focusComposer: requestComposerFocus,
    prepareTaskOverview: () => taskOverview.current?.prepare() ?? null,
  }));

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
  const describePanel = (id: string): WorkspaceViewDisplayTitle =>
    displayTitle(id) ?? {
      label: t(
        issues.get(id)?.kind === "checking" ? "common.loading" : "workspace.view.unavailable.title",
      ),
    };
  const panelTitle = (id: string) => describePanel(id).label;
  const dockTabs = useDockTabs(dock.tabs, viewsById, dock.fileReaders, describePanel);
  return (
    <AgentWorkArea label={t("shell.region.workspace")} onFocusCapture={applyComposerReadingLimit}>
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
              dockAvailable={folderVisit === null && dockAvailable && viewDocks(fullPaneViewId)}
              returnAction={materialReturn}
              onKeyDown={onMaterialKeyDown}
            >
              {folder && <StartFolderSession folder={folder} />}
            </FullPaneHeader>
          )}
          <ReloadMessageScope>
            <AgentDockRow
              ref={dockRowRef}
              controls={
                dockControlShown && (
                  <>
                    {activeSessionId && <TaskOverview ref={taskOverview} />}
                    <AgentDockToggle
                      open={dockVisible || dockFills}
                      shortcut={dockShortcut}
                      onToggle={(button, input) => {
                        if (dockAvailable) {
                          toggleWorkspaceDock(workspaceAccess, input ? undefined : button);
                        } else {
                          toggleWorkspaceDock(workspaceAccess, input ?? button, "when-narrow");
                        }
                      }}
                      showLabel={t("dock.action.show")}
                      hideLabel={t("dock.action.hide")}
                    />
                  </>
                )
              }
            >
              <PaneSplit
                resizeLabel={t("dock.action.resize")}
                slide={presentation === "main" && !dockFills ? "none" : "panel"}
                defaultLayout={dockLayout}
                onLayoutCommit={saveDockLayout}
              >
                <PaneSplit.Pane
                  id="conversation"
                  minSize={CONVERSATION_READING_MIN_PX}
                  collapsed={panelLayout === "main"}
                >
                  <ConversationPane
                    ref={conversationRef}
                    hidden={presentation === "main"}
                    belowHeader={!dockFills}
                    fullWidth={!dockVisible}
                    fallbackFocus={presentationRef}
                    runtime={runtime}
                    sessionId={activeSessionId}
                  />
                </PaneSplit.Pane>
                <PaneSplit.Pane
                  id="dock"
                  defaultSize={DOCK_DEFAULT_PX}
                  minSize={panelLayout === "main" ? "100%" : (dockAllocation ?? 0)}
                  collapsed={panelLayout === "closed"}
                >
                  {viewsReady && (
                    <Fragment key={conversationKey}>
                      <AgentContextDock
                        presentation={presentation}
                        open={dockVisible}
                        value={dockTabValue}
                        onValueChange={(id) => {
                          if (id !== null) workspaceAccess.navigation.selectDockView(id);
                        }}
                        ref={dockRef}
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
                </PaneSplit.Pane>
              </PaneSplit>
            </AgentDockRow>
          </ReloadMessageScope>
        </div>
      </ContentVisibility>
      {settingsMounted && (
        <ContentVisibility visible={settingsOpen} fallbackFocus={presentationRef}>
          <div
            ref={settingsLayerRef}
            inert={!settingsOpen}
            aria-hidden={!settingsOpen || undefined}
            onKeyDown={handleSettingsFind}
            data-workbench-close="view"
            {...stylex.props(
              plane.floor,
              styles.settingsLayer,
              !settingsOpen && paneStyles.inactiveView,
            )}
          >
            <WorkspaceWindowHeader
              place="settings"
              title={t("settings.title")}
              titleSlotRef={setSettingsTitleSlot}
              exit={{
                kind: "close",
                onClose: () => closeWorkspaceView(workspaceAccess, WORKSPACE_SETTINGS_VIEW),
              }}
            />
            <Tabs
              key={conversationKey}
              value={WORKSPACE_SETTINGS_VIEW}
              data-focus-inset=""
              {...stylex.props(sh.paneNarrow, focusBar.surface)}
            >
              <SettingsWindowTitleSlot.Provider value={settingsTitleSlot}>
                <WorkspaceViewBody
                  ref={settingsOpen ? mainViewRef : undefined}
                  viewId={WORKSPACE_SETTINGS_VIEW}
                  component={viewsById.get(WORKSPACE_SETTINGS_VIEW)?.component}
                  title={t("settings.title")}
                  presentation="main"
                  insetFocusEdge={false}
                />
              </SettingsWindowTitleSlot.Provider>
            </Tabs>
          </div>
        </ContentVisibility>
      )}
    </AgentWorkArea>
  );
}
