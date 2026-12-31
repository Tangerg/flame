import { use } from "react";
import { BackButton, EmptyState, Tooltip } from "@flame/ui";
import { useActiveSessionWorkspace } from "@/features/agent/public/session";
import { useOnThisComputer } from "@/features/connection/public/runtime";
import { useNotifications } from "@/features/notifications/public/notifier";
import { openLocalFile, revealLocalPath } from "@/features/workspace/application/localFileActions";
import {
  FileBrowserContext,
  FileReaderViewContext,
  WorkspaceFolderContext,
  type FileBrowserControls,
} from "@/features/workspace/public/fileBrowser";
import {
  inspectionSourceViewId,
  useWorkspaceInspection,
} from "@/features/workspace/public/navigation";
import { useWorkspace } from "@/features/workspace/public/workspace";
import { FilePreview } from "./FilePreview";
import { useT } from "@/lib/i18n/index";
import { iconGlyph } from "@/ui/icons/index";
import { Icon } from "@/ui/index";

function BrowserToggle({
  browser: { trigger, disclosure, activate },
}: {
  browser: FileBrowserControls;
}) {
  const t = useT();
  const expanded = disclosure?.expanded;
  return (
    <Tooltip.Button
      ref={trigger}
      aria-label={t(expanded ? "file.browser.hide" : "file.browser.show")}
      aria-expanded={expanded}
      aria-controls={disclosure?.controls}
      onClick={({ currentTarget }) => activate(currentTarget)}
      variant="ghost"
      size="sm"
      isIconOnly
    >
      <Icon name={expanded ? "sidebar-close" : "sidebar-open"} />
    </Tooltip.Button>
  );
}

export function FileWorkspace() {
  const t = useT();
  const { messages } = useNotifications();
  const workspaceAccess = useWorkspace();
  const { navigation } = workspaceAccess;
  const onThisComputer = useOnThisComputer();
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
    cwd !== undefined && onThisComputer
      ? () =>
          void action(messages, workspaceAccess, cwd, path).then((result) => {
            if (!result.ok) messages.show({ level: "error", message: result.error });
          })
      : undefined;
  return (
    <FilePreview
      key={workspace.status === "ready" ? workspace.workspaceId : workspace.status}
      workspace={workspace}
      viewer={viewer}
      onOpen={locally(openLocalFile)}
      onReveal={locally(revealLocalPath)}
      navigation={
        browse ? (
          <BrowserToggle browser={browser} />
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
  );
}
