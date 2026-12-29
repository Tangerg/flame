import { NoticeTray } from "@flame/ui";
import { useActiveSessionProblem } from "@/features/agent/public/run";
import { useActiveSession } from "@/features/agent/public/session";
import { useComposer } from "@/features/composer/public/composer";
import { useWorkIndexActions } from "@/features/navigation/public/workIndex";
import { useT } from "@/lib/i18n/index";
import { useFolderName } from "./startingPlace";

type SessionNotice = ReturnType<typeof useActiveSessionProblem>;

/** The Runtime can find the folder gone before the client reads it again. */
export function refusedWithoutFolder(notice: SessionNotice): boolean {
  return (
    notice?.problem.kind === "command" && notice.problem.error.code === "workspace_unavailable"
  );
}

/** A Session keeps its folder for good. The work goes on in another one, with what was typed here. */
export function ClosedSessionRow() {
  const t = useT();
  const session = useActiveSession();
  const notice = useActiveSessionProblem();
  const composer = useComposer();
  const { startSessionLike } = useWorkIndexActions();

  const path = session?.workspace.path ?? "";
  const name = useFolderName(session?.workspace.id, path, session?.workspace.kind);
  const refused = refusedWithoutFolder(notice);
  const folderGone = session?.workspace.availability === "unavailable" || refused;

  const goOnElsewhere = () => {
    if (!session) return;
    if (refused) notice?.dismiss();
    composer.moveDraft(session.id, "");
    startSessionLike(session);
  };

  return (
    <NoticeTray.Item
      shown={session !== undefined && folderGone}
      action={{ label: t("closedSession.continue"), onClick: goOnElsewhere }}
    >
      <span title={path}>{t("closedSession.folder", { folder: name ?? path })}</span>
    </NoticeTray.Item>
  );
}
