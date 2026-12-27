import * as stylex from "@stylexjs/stylex";
import { Button, vocab } from "@flame/ui";
import { useActiveSessionProblem } from "@/features/agent/public/run";
import { useActiveSession } from "@/features/agent/public/session";
import { useComposer } from "@/features/composer/public/composer";
import { useWorkIndexActions } from "@/features/navigation/public/workIndex";
import { useT } from "@/lib/i18n/index";
import { useFolderName } from "./startingPlace";
import { AgentTrayNotice } from "@/ui/agent/index";
import { Icon } from "@/ui/index";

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
    <AgentTrayNotice
      shown={session !== undefined && folderGone}
      mark={<Icon name="alert" size="sm" className={stylex.props(vocab.hold).className} />}
      action={
        <Button size="sm" variant="ghost" onClick={goOnElsewhere}>
          {t("closedSession.continue")}
        </Button>
      }
    >
      <span title={path}>{t("closedSession.folder", { folder: name ?? path })}</span>
    </AgentTrayNotice>
  );
}
