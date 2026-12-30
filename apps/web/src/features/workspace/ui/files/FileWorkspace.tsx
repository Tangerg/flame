import { use } from "react";
import { BackButton, EmptyState, Tooltip } from "@flame/ui";
import { useActiveSessionWorkspace } from "@/features/agent/public/session";
import { useNotifications } from "@/features/notifications/public/notifier";
import { openLocalFile, revealLocalPath } from "@/features/workspace/application/localFileActions";
import {
  FileBrowserContext,
  FileReaderViewContext,
  WorkspaceFolderContext,
} from "@/features/workspace/public/fileBrowser";
import {
  inspectionSourceViewId,
  useWorkspaceInspection,
} from "@/features/workspace/public/navigation";
import { useWorkspace } from "@/features/workspace/public/workspace";
import { FilePreview } from "./FilePreview";
import { useT } from "@/lib/i18n/index";
import { AgentWorkspaceView } from "@/ui/agent/index";
import { iconGlyph } from "@/ui/icons/index";
import { Icon } from "@/ui/index";

export function FileWorkspace() {
  const t = useT();
  const { messages } = useNotifications();
  const workspaceAccess = useWorkspace();
  const { navigation, local } = workspaceAccess;
  const viewId = use(FileReaderViewContext);
  const browser = use(FileBrowserContext);
  const folder = use(WorkspaceFolderContext);
  const sessionWorkspace = useActiveSessionWorkspace();
  const workspace = folder
    ? { status: "ready" as const, workspaceId: folder.workspaceId, cwd: folder.cwd }
    : sessionWorkspace;
  const viewer = navigation.useFileViewer(viewId, folder?.id);
  const path = viewer?.intent.path;
  const inspection = useWorkspaceInspection();
  const inspecting = inspection?.viewId === viewId;
  const backToBrowser =
    inspecting && inspectionSourceViewId(inspection.returnSource) === browser?.viewId;
  const browse = browser && (browser.disclosure !== undefined || !backToBrowser);

  if (!viewer || path === undefined) {
    return <EmptyState icon={iconGlyph("file")} title={t("workspace.view.filePreview.empty")} />;
  }

  const cwd = workspace.status === "ready" ? workspace.cwd : undefined;
  const locally = (action: typeof openLocalFile) =>
    cwd !== undefined && local.available()
      ? () =>
          void action(messages, workspaceAccess, cwd, path).then((result) => {
            if (!result.ok) messages.show({ level: "error", message: result.error });
          })
      : undefined;
  const expanded = browser?.disclosure?.expanded;
  const browseLabel = t(expanded ? "file.browser.hide" : "file.browser.show");
  return (
    <AgentWorkspaceView>
      <FilePreview
        key={workspace.status === "ready" ? workspace.workspaceId : workspace.status}
        workspace={workspace}
        viewer={viewer}
        onOpen={locally(openLocalFile)}
        onReveal={locally(revealLocalPath)}
        navigation={
          browse ? (
            <Tooltip.Button
              ref={browser.trigger}
              aria-label={browseLabel}
              aria-expanded={expanded}
              aria-controls={browser.disclosure?.controls}
              data-chrome-focus=""
              onClick={({ currentTarget }) => browser.activate(currentTarget)}
              variant="ghost"
              size="sm"
              isIconOnly
            >
              <Icon name={expanded ? "sidebar-close" : "sidebar-open"} />
            </Tooltip.Button>
          ) : (
            !inspecting && (
              <BackButton
                label={t("dock.tabs.close", { title: t("workspace.view.title.filePreview") })}
                onClick={() => navigation.closeFile(viewId, folder?.id)}
              />
            )
          )
        }
      />
    </AgentWorkspaceView>
  );
}
