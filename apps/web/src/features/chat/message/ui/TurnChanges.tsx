import { FileChanges } from "@flame/ui";
import {
  changedLines,
  reviewFileName,
  type FileChange,
} from "@/features/agent/public/messagePresentation";
import { useAgentSessionSummary } from "@/features/agent/public/session";
import { useRuntimeCapability } from "@/features/connection/public/capabilities";
import { openWorkspaceFile, openWorkspaceViewAtPath } from "@/features/workspace/public/navigation";
import { useWorkspaceCheckout } from "@/features/workspace/public/queries";
import { useWorkspaceViews } from "@/features/workspace/public/views";
import { useWorkspace } from "@/features/workspace/public/workspace";
import { useT } from "@/lib/i18n/index";

/** The files a finished turn leaves changed. */
export function TurnChanges({
  changes,
  sessionId,
}: {
  changes: readonly FileChange[];
  sessionId: string;
}) {
  const t = useT();
  const workspace = useWorkspace();
  const { data: session } = useAgentSessionSummary(sessionId);
  const canReadGit = useRuntimeCapability("git");
  const workspaceId = session?.workspace.id;
  const { data: checkout } = useWorkspaceCheckout(
    canReadGit && workspaceId ? { workspaceId } : undefined,
  );
  const diffViews = useWorkspaceViews().filter(({ material }) => material === "diff");
  const diffView = checkout !== null && diffViews.length === 1 ? diffViews[0] : undefined;

  const opener = ({ path, status }: FileChange) => {
    if (diffView && !path.startsWith("/"))
      return (origin: HTMLElement) => openWorkspaceViewAtPath(workspace, diffView.id, path, origin);
    if (status !== "deleted")
      return (origin: HTMLElement) => void openWorkspaceFile(workspace, path, undefined, origin);
  };

  return (
    <FileChanges
      title={t("turn.changes.title", { count: changes.length })}
      totals={changedLines(changes)}
      moreLabel={(count) => t("turn.changes.more", { count })}
      review={
        diffView
          ? {
              label: t("turn.changes.review"),
              onOpen: (origin) => openWorkspaceViewAtPath(workspace, diffView.id, "", origin),
            }
          : undefined
      }
      files={changes.map((change) => ({
        ...reviewFileName(t, change),
        added: change.added,
        removed: change.removed,
        onOpen: opener(change),
      }))}
    />
  );
}
