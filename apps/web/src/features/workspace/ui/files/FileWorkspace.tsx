import { useNotifications } from "@/features/notifications/public/notifier";
import { useWorkspace } from "@/features/workspace/public/workspace";
import * as stylex from "@stylexjs/stylex";
import { useLayoutEffect, useRef } from "react";
import { openLocalFile, revealLocalFile } from "@/features/workspace/application/localFileActions";
import { useT } from "@/lib/i18n/index";
import { WorkspaceViewLayout } from "@/features/workspace/ui/WorkspaceViewLayout";
import { useActiveSessionWorkspace } from "@/features/agent/public/session";
import {
  openWorkspaceFile,
  useWorkspaceFileViewer,
  useWorkspaceInspection,
} from "@/features/workspace/public/navigation";
import { type WorkspaceFileIntent } from "@/features/workspace/application/navigationState";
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
  const viewer = useWorkspaceFileViewer();
  const intent = viewer?.intent;
  const inspecting = useWorkspaceInspection()?.viewId === "file";
  const workspace = useActiveSessionWorkspace();
  const panelRef = useRef<HTMLDivElement>(null);
  const backRef = useRef<HTMLButtonElement>(null);
  const restartFrom = useRef<WorkspaceFileIntent>(null);
  const fileActions: LocalFileActions = {
    open(cwd, path) {
      void run(
        () => openLocalFile(messages, workspaceAccess, cwd, path),
        t("file.openFailed", { path }),
      );
    },
    reveal(cwd, path) {
      void run(
        () => revealLocalFile(messages, workspaceAccess, cwd, path),
        t("file.revealFailed", { path }),
      );
    },
    failure: feedback.state === "error" ? feedback.reason : undefined,
    dismissFeedback: reset,
  };
  // A new viewer may take local focus. The shell restores focus when inspection ends.
  useLayoutEffect(() => {
    const restarted = restartFrom.current;
    restartFrom.current = null;
    // The error action has already handed off focus inside the same reader.
    if (restarted && intent?.line === 0 && intent.path === restarted.path) return;
    const panel = panelRef.current;
    if (!panel) return;
    const active = panel.ownerDocument.activeElement;
    if (active !== panel.ownerDocument.body && !panel.contains(active)) return;
    backRef.current?.focus({ preventScroll: true });
  }, [intent]);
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
          workspace.status === "ready" ? workspace.cwd : workspace.sessionId,
        ])}
        workspace={workspace}
        viewer={viewer}
        backRef={inspecting ? undefined : backRef}
        fileActions={fileActions}
        onOpenFromStart={() => {
          restartFrom.current = viewer.intent;
          openWorkspaceFile(workspaceAccess, viewer.intent.path);
        }}
      />
    </div>
  );
}
