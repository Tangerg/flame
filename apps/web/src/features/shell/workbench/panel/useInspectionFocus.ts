import { useComposer } from "@/features/composer/public/composer";
import { useWorkspace } from "@/features/workspace/public/workspace";
import { fileBrowserCompanionAttribute } from "@/features/workspace/public/fileBrowser";
import { useEffectEvent, useLayoutEffect, useRef, useState, type KeyboardEvent } from "react";
import { activeViewTab, handoffFocus, isConcealed, isImeKey } from "@flame/ui";
import { focusComposer as focusComposerTarget } from "@/features/composer/public/focus";
import { useOpenReferenceSource } from "@/features/workspace/public/useOpenReferenceSource";
import { readTranscriptSource } from "@/ui/agent/transcript-source";
import {
  collapseWorkspaceDock,
  resolveInspectionReturn,
  returnFromWorkspaceInspection,
  selectWorkspaceChat,
  useWorkspaceSubagentRunId,
  WORKSPACE_DOCK_LAUNCHER,
  WORKSPACE_SETTINGS_VIEW,
  type WorkspaceInspection,
} from "@/features/workspace/public/navigation";
interface ReturnFocus {
  inspection: WorkspaceInspection;
  destination: ReturnType<typeof resolveInspectionReturn>;
  activeElement: Element | null;
  conversationKey: string;
}

interface SettingsReturnFocus {
  restore: () => boolean;
  activeElement: Element | null;
  conversationKey: string;
}

interface ComposerRequest {
  readonly completion: symbol;
  readonly conversationKey: string;
  readonly origin: Element | null;
  readonly inspection: WorkspaceInspection | null;
  readonly dockViewId: string | null;
  readonly focus: () => void;
}

// An inspection's source is presented again once its main view, its dock view,
// or the conversation is back, for the same subagent run when it came from one.
function returnSourcePresented(
  destination: ReturnFocus["destination"],
  presented: {
    mainViewId: string | null;
    presentedViewId: string | null;
    conversationVisible: boolean;
    subagentRunId: string | null;
  },
): boolean {
  const back = destination.mainViewId
    ? presented.mainViewId === destination.mainViewId
    : destination.dockViewId
      ? presented.presentedViewId === destination.dockViewId
      : presented.conversationVisible;
  return (
    back &&
    (destination.viewId !== "subagents" || presented.subagentRunId === destination.subagentRunId)
  );
}

function staysBesideFile(active: Element | null): boolean {
  return Boolean(active?.closest(`[${fileBrowserCompanionAttribute}]`) && !isConcealed(active));
}

/** A dialog keeps the focus until it closes. */
function isInOpenDialog(element: Element | null): boolean {
  return !!element?.closest('[role="dialog"], [role="alertdialog"]') && !isConcealed(element);
}

export function useInspectionFocus({
  conversationKey,
  inspection,
  mainViewId,
  workspaceFullPaneViewId,
  dockViewId,
  dockFills,
  workspaceDockVisible,
  dockAvailable,
}: {
  conversationKey: string;
  inspection: WorkspaceInspection | null;
  mainViewId: string | null;
  workspaceFullPaneViewId: string | null;
  dockViewId: string | null;
  dockFills: boolean;
  workspaceDockVisible: boolean;
  dockAvailable: boolean;
}) {
  const composerAccess = useComposer();
  const workspaceAccess = useWorkspace();
  const sourceLink = workspaceAccess.navigation.useMaterialLinkSource();
  const sourceURL = sourceLink ? URL.parse(sourceLink) : null;
  const taskSource = sourceURL && readTranscriptSource(sourceURL);
  const openSource = useOpenReferenceSource();
  const returnToTaskSource = taskSource ? () => void openSource(taskSource) : undefined;
  const settingsOpen = mainViewId === WORKSPACE_SETTINGS_VIEW;
  const fullPaneViewId = settingsOpen ? WORKSPACE_SETTINGS_VIEW : workspaceFullPaneViewId;
  const dockVisible = !settingsOpen && workspaceDockVisible;
  const materialViewId = workspaceFullPaneViewId ?? (workspaceDockVisible ? dockViewId : null);
  const presentedViewId = settingsOpen ? WORKSPACE_SETTINGS_VIEW : materialViewId;
  const showingLauncher = presentedViewId === WORKSPACE_DOCK_LAUNCHER;

  const subagentRunId = useWorkspaceSubagentRunId();
  const delivered = useRef<WorkspaceInspection | null>(null);
  const returningRef = useRef<ReturnFocus | null>(null);
  const settingsReturningRef = useRef<SettingsReturnFocus | null>(null);
  const workspaceLayerRef = useRef<HTMLDivElement>(null);
  const settingsLayerRef = useRef<HTMLDivElement>(null);
  const dockRef = useRef<HTMLElement>(null);
  const launcherRef = useRef<HTMLButtonElement>(null);
  const conversationRef = useRef<HTMLDivElement>(null);
  const mainViewRef = useRef<HTMLDivElement>(null);
  const presentationRef = fullPaneViewId ? mainViewRef : dockVisible ? dockRef : conversationRef;
  const previousPresentation = useRef({
    conversationKey,
    fullPaneViewId: null as string | null,
    dockVisible,
    showingLauncher,
  });
  const composerRequest = useRef<ComposerRequest | null>(null);
  const [composerRender, setComposerRender] = useState<symbol | null>(null);
  const [dialogRequest, setDialogRequest] = useState<() => void>();

  useLayoutEffect(
    () =>
      workspaceAccess.navigation.registerSettingsFocusCapture((opener) => {
        // The full-pane header sits outside the Settings body but inside the workspace.
        const workspace = conversationRef.current?.closest("main");
        if (!workspace) return;
        const doc = workspace.ownerDocument;
        const origin = opener ?? doc.activeElement;
        if (
          !(origin instanceof HTMLElement) ||
          origin.ownerDocument !== doc ||
          (!opener && !workspace.contains(origin))
        ) {
          return;
        }
        const restoreEditor = composerAccess.captureEditorFocusReturn(origin);
        const resumeDraft =
          opener && !restoreEditor ? composerAccess.captureEditorFocusReturn() : null;
        const restore = () => {
          if (!origin.closest("[aria-disabled='true']")) {
            const restored = restoreEditor
              ? origin.isConnected && !isConcealed(origin) && restoreEditor()
              : handoffFocus(doc.body, origin);
            if (restored) return true;
          }
          return resumeDraft?.() ?? false;
        };
        return () => {
          const activeElement = doc.activeElement;
          if (activeElement === doc.body || workspace.contains(activeElement)) {
            settingsReturningRef.current = { restore, activeElement, conversationKey };
          }
        };
      }),
    [composerAccess, workspaceAccess, conversationKey],
  );

  // Deliver before generic presentation focus. The token also retires requests
  // when a later navigation coalesces back to the original hidden view.
  useLayoutEffect(() => {
    const request = composerRequest.current;
    if (!request) return;
    const revealed = fullPaneViewId === null;
    if (!revealed && composerRender !== request.completion) return;
    composerRequest.current = null;
    const conversation = conversationRef.current;
    if (
      !revealed ||
      !conversation ||
      request.conversationKey !== conversationKey ||
      request.inspection !== inspection ||
      request.dockViewId !== dockViewId
    ) {
      return;
    }
    const doc = conversation.ownerDocument;
    if (doc.activeElement === request.origin || doc.activeElement === doc.body) {
      request.focus();
    }
  }, [composerRender, conversationKey, inspection, fullPaneViewId, dockViewId]);

  useLayoutEffect(() => {
    if (!inspection) {
      delivered.current = null;
      return;
    }
    if (returningRef.current?.destination.previous === inspection) {
      delivered.current = inspection;
      return;
    }
    const material = fullPaneViewId !== null ? mainViewRef.current : dockVisible && dockRef.current;
    const openingLauncher = inspection.viewId === WORKSPACE_DOCK_LAUNCHER;
    const isDockInspection = mainViewId === null && dockViewId === inspection.viewId;
    const isMainInspection = mainViewId === inspection.viewId;
    if (delivered.current === inspection || !material || (!isDockInspection && !isMainInspection)) {
      return;
    }
    delivered.current = inspection;
    const target = openingLauncher ? (launcherRef.current ?? material) : material;
    const doc = target.ownerDocument;
    const active = doc.activeElement;
    if (staysBesideFile(active)) return;
    if (active === inspection.activeElement || active === doc.body) {
      target.focus({ preventScroll: true });
    }
  }, [inspection, dockVisible, mainViewId, fullPaneViewId, dockViewId]);

  useLayoutEffect(() => {
    const returning = returningRef.current;
    if (!returning) return;
    const { inspection: request, destination } = returning;
    if (returning.conversationKey !== conversationKey || inspection !== destination.previous) {
      returningRef.current = null;
      return;
    }
    if (
      !returnSourcePresented(destination, {
        mainViewId,
        presentedViewId,
        conversationVisible: fullPaneViewId === null,
        subagentRunId,
      })
    ) {
      return;
    }
    const doc = request.origin.ownerDocument;
    if (
      (doc.activeElement === returning.activeElement || doc.activeElement === doc.body) &&
      !destination.restoreOrigin?.()
    ) {
      const { origin } = destination;
      if (origin?.isConnected) {
        const restoreEditor = composerAccess.captureEditorFocusReturn(origin);
        if (!restoreEditor) {
          origin.focus();
        } else if (!isConcealed(origin)) {
          restoreEditor();
        }
      }
      if (!origin || doc.activeElement !== origin) {
        (fullPaneViewId !== null
          ? mainViewRef
          : destination.dockViewId
            ? dockRef
            : conversationRef
        ).current?.focus({
          preventScroll: true,
        });
      }
    }
    returningRef.current = null;
  }, [
    composerAccess,
    inspection,
    conversationKey,
    mainViewId,
    fullPaneViewId,
    presentedViewId,
    subagentRunId,
  ]);

  useLayoutEffect(() => {
    const previous = previousPresentation.current;
    previousPresentation.current = {
      conversationKey,
      fullPaneViewId,
      dockVisible,
      showingLauncher,
    };
    const settingsReturning = settingsReturningRef.current;
    settingsReturningRef.current = null;
    const launcherMoved = showingLauncher !== previous.showingLauncher;
    if (
      (!launcherMoved &&
        previous.conversationKey === conversationKey &&
        previous.fullPaneViewId === fullPaneViewId &&
        (dockVisible || !previous.dockVisible)) ||
      returningRef.current
    ) {
      return;
    }
    const dockTarget = showingLauncher ? launcherRef.current : activeViewTab(dockRef.current);
    const target = (launcherMoved ? dockTarget : null) ?? presentationRef.current;
    if (!target) return;
    const doc = target.ownerDocument;
    const active = doc.activeElement;
    if (
      settingsReturning?.conversationKey === conversationKey &&
      previous.fullPaneViewId === WORKSPACE_SETTINGS_VIEW &&
      fullPaneViewId !== WORKSPACE_SETTINGS_VIEW &&
      (active === doc.body ||
        (active &&
          active === settingsReturning.activeElement &&
          (isConcealed(active) || active.closest('[data-slot="workspace-window-header"]')))) &&
      settingsReturning.restore()
    ) {
      return;
    }
    if (staysBesideFile(active)) return;
    // A presentation change hides owned content before WebKit settles focus:
    // Settings covers the workspace, including the header outside the two panes.
    // Other full-pane routes hide the conversation and the Dock's chrome, which a
    // Dock that fills the workspace keeps. Collapsing the Dock hides it in place,
    // and revealing it hides nothing.
    const hiddenPanes =
      fullPaneViewId === WORKSPACE_SETTINGS_VIEW
        ? [workspaceLayerRef.current]
        : [
            settingsLayerRef.current,
            fullPaneViewId !== null && conversationRef.current,
            !dockFills && !(fullPaneViewId === null && dockVisible) && dockRef.current,
          ].filter((pane) => pane instanceof HTMLElement);
    // Settings also conceals the sidebar, which sits outside the workspace layer.
    const enteringSettings =
      fullPaneViewId === WORKSPACE_SETTINGS_VIEW &&
      previous.fullPaneViewId !== WORKSPACE_SETTINGS_VIEW;
    const hiddenOrigin =
      !target.contains(active) &&
      (hiddenPanes.some((pane) => pane?.contains(active)) ||
        (enteringSettings && active !== null && isConcealed(active)));
    // Nobody can have lost the focus in a window that no one has used yet.
    const lost = active === doc.body && doc.defaultView!.navigator.userActivation.hasBeenActive;
    if (
      lost ||
      (previous.fullPaneViewId === null && active === dockRef.current) ||
      (launcherMoved && active && dockRef.current?.contains(active) && isConcealed(active)) ||
      hiddenOrigin
    ) {
      target.focus({ preventScroll: true });
    }
  }, [conversationKey, fullPaneViewId, dockFills, dockVisible, showingLauncher, presentationRef]);

  // Settings keeps the underlying controls mounted so its captured focus can return.
  const inspected = inspection && inspection.viewId === materialViewId ? inspection : null;
  const inspectionReturn = inspected
    ? {
        inspection: inspected,
        onReturn() {
          const activeElement = inspected.origin.ownerDocument.activeElement;
          const destination = resolveInspectionReturn(
            inspected,
            workspaceAccess.navigation.dock().tabs,
          );
          returningRef.current = {
            inspection: inspected,
            destination,
            activeElement,
            conversationKey,
          };
          if (!returnFromWorkspaceInspection(workspaceAccess, inspected)) {
            returningRef.current = null;
          }
        },
      }
    : undefined;
  const requestComposerFocus = (
    focus = focusComposerTarget.bind(null, composerAccess),
    source?: "reference",
  ) => {
    const conversation = conversationRef.current;
    if (!conversation) return;
    const doc = conversation.ownerDocument;
    if (isInOpenDialog(doc.activeElement)) {
      // The command that added it can close the dialog, which shows once it is rendered.
      if (source === "reference" && focus !== dialogRequest) setDialogRequest(() => focus);
      return;
    }
    if (fullPaneViewId === null) {
      composerRequest.current = null;
      focus();
      return;
    }
    const origin = doc.activeElement;
    if (
      source !== "reference" ||
      !workspaceAccess.navigation.resumeChatFromMaterial(dockAvailable)
    ) {
      selectWorkspaceChat(workspaceAccess);
    }
    const request: ComposerRequest = {
      completion: Symbol(),
      conversationKey,
      origin,
      inspection,
      dockViewId: workspaceAccess.navigation.dock().activeViewId,
      focus,
    };
    composerRequest.current = request;
    setComposerRender(request.completion);
  };
  const leaveDialog = useEffectEvent((focus: () => void) =>
    requestComposerFocus(focus, "reference"),
  );
  useLayoutEffect(() => {
    if (dialogRequest) leaveDialog(dialogRequest);
  }, [dialogRequest]);
  const leavable =
    !settingsOpen && (dockFills || showingLauncher || !!taskSource || inspected !== null);
  const leaveMaterial = () => {
    if (dockFills && dockAvailable) {
      workspaceAccess.navigation.fillWithDock(false);
    } else if (returnToTaskSource) {
      returnToTaskSource();
    } else if (inspectionReturn) {
      inspectionReturn.onReturn();
    } else {
      collapseWorkspaceDock(workspaceAccess);
    }
  };
  const onMaterialKeyDown = (event: KeyboardEvent<HTMLElement>) => {
    if (
      !leavable ||
      event.key !== "Escape" ||
      event.defaultPrevented ||
      isImeKey(event.nativeEvent) ||
      !event.currentTarget.contains(event.target as Node)
    ) {
      return;
    }
    event.preventDefault();
    event.stopPropagation();
    leaveMaterial();
  };

  return {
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
  };
}
