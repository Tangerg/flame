import { ChevronLeft } from "@flame/icons/react";
import { useNotifications } from "@/features/notifications/public/notifier";
import { useWorkspace } from "@/features/workspace/public/workspace";
import * as stylex from "@stylexjs/stylex";
import { use, useLayoutEffect, useRef } from "react";
import { Button, Tooltip, Icon } from "@flame/ui";
import { iconGlyph } from "@/ui/icons/index";
import { openLocalFile, revealLocalPath } from "@/features/workspace/application/localFileActions";
import { useT } from "@/lib/i18n/index";
import { WorkspaceViewLayout } from "@/features/workspace/ui/WorkspaceViewLayout";
import { useActiveSessionWorkspace } from "@/features/agent/public/session";
import {
  inspectionSourceViewId,
  useWorkspaceInspection,
} from "@/features/workspace/public/navigation";
import {
  FileBrowserContext,
  FileReaderViewContext,
  WorkspaceFolderContext,
} from "@/features/workspace/public/fileBrowser";
import { useAsyncFeedback } from "@/lib/useAsyncFeedback";
import { type LocalFileActions } from "@/features/workspace/ui/files/LocalFileFeedback";
import { FilePreview } from "@/features/workspace/ui/files/FilePreview";

const styles = stylex.create({
  workspace: {
    position: "relative",
    display: "flex",
    flex: 1,
    flexDirection: "column",
    minWidth: 0,
    minHeight: 0,
  },
});

export function FileWorkspace() {
  const { messages } = useNotifications();
  const workspaceAccess = useWorkspace();

  const t = useT();
  const { feedback, run, reset } = useAsyncFeedback();
  const folder = use(WorkspaceFolderContext);
  const { viewId, headerTitle } = use(FileReaderViewContext);
  const viewer = workspaceAccess.navigation.useFileViewer(viewId, folder?.id);
  const path = viewer?.intent.path;
  const inspection = useWorkspaceInspection();
  const inspecting = inspection?.viewId === viewId;
  const browser = use(FileBrowserContext);
  const backToBrowser =
    inspecting && inspectionSourceViewId(inspection.returnSource) === browser?.viewId;
  const browse = browser && (browser.disclosure !== undefined || !backToBrowser);
  const sessionWorkspace = useActiveSessionWorkspace();
  const workspace = folder
    ? { status: "ready" as const, workspaceId: folder.workspaceId, cwd: folder.cwd }
    : sessionWorkspace;
  const panelRef = useRef<HTMLDivElement>(null);
  const backRef = useRef<HTMLButtonElement>(null);
  const fileActions: LocalFileActions = {
    open(cwd, path) {
      void run(
        () => openLocalFile(messages, workspaceAccess, cwd, path),
        t("file.openFailed", { path }),
      );
    },
    reveal(cwd, path) {
      void run(
        () => revealLocalPath(messages, workspaceAccess, cwd, path),
        t("file.revealFailed", { path }),
      );
    },
    failure: feedback.state === "error" ? feedback.reason : undefined,
    dismissFeedback: reset,
  };
  // Line navigation uses the current reader's focus. A different file may take local focus.
  useLayoutEffect(() => {
    const panel = panelRef.current;
    if (!panel) return;
    const active = panel.ownerDocument.activeElement;
    if (active !== panel.ownerDocument.body && !panel.contains(active)) return;
    backRef.current?.focus({ preventScroll: true });
  }, [path]);
  if (!viewer)
    return (
      <WorkspaceViewLayout>
        <p>{t("workspace.view.filePreview.empty")}</p>
      </WorkspaceViewLayout>
    );
  return (
    <div ref={panelRef} {...stylex.props(styles.workspace)}>
      <FilePreview
        key={JSON.stringify([
          workspace.status,
          workspace.status === "ready" ? workspace.workspaceId : workspace.sessionId,
        ])}
        workspace={workspace}
        viewer={viewer}
        headerTitle={headerTitle}
        folderVisitId={folder?.id}
        navigation={
          browse ? (
            <Tooltip>
              <Button
                ref={browser.trigger}
                aria-label={t(
                  browser.disclosure?.expanded ? "file.browser.hide" : "file.browser.show",
                )}
                aria-expanded={browser.disclosure?.expanded}
                aria-controls={browser.disclosure?.controls}
                data-chrome-focus=""
                onClick={({ currentTarget }) => browser.activate(currentTarget)}
                variant="ghost"
                isIconOnly
                size="sm"
              >
                <Icon
                  glyph={iconGlyph(browser.disclosure?.expanded ? "sidebar-close" : "sidebar-open")}
                  size="sm"
                />
              </Button>
              <Tooltip.Content>
                {t(browser.disclosure?.expanded ? "file.browser.hide" : "file.browser.show")}
              </Tooltip.Content>
            </Tooltip>
          ) : !inspecting ? (
            <Tooltip>
              <Button
                ref={backRef}
                aria-label={t("dock.tabs.close", { title: t("workspace.view.title.filePreview") })}
                data-chrome-focus=""
                onClick={() => workspaceAccess.navigation.closeFile(viewId, folder?.id)}
                variant="ghost"
                isIconOnly
                size="sm"
              >
                <Icon glyph={ChevronLeft} size="sm" />
              </Button>
              <Tooltip.Content>
                {t("dock.tabs.close", { title: t("workspace.view.title.filePreview") })}
              </Tooltip.Content>
            </Tooltip>
          ) : undefined
        }
        fileActions={fileActions}
      />
    </div>
  );
}
