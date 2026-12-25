import * as stylex from "@stylexjs/stylex";
import { Button, vocab } from "@flame/ui";
import { useAgent } from "@/features/agent/public/agent";
import { useAgentInputAvailability } from "@/features/agent/public/input";
import { useActiveSessionProblem } from "@/features/agent/public/run";
import { useActiveSession } from "@/features/agent/public/session";
import { messageDraftContent } from "@/features/chat/message-actions/public/messageActions";
import { useComposer } from "@/features/composer/public/composer";
import { useWorkIndexActions } from "@/features/navigation/public/workIndex";
import { useT } from "@/lib/i18n/index";
import { splitFilePath } from "@/lib/path";
import { AgentTrayNotice } from "@/ui/agent/index";
import { Icon } from "@/ui/index";

type SessionProblem = ReturnType<typeof useActiveSessionProblem>;

/** The Runtime can find the folder gone before the client reads it again. */
export function refusedWithoutFolder(problem: SessionProblem): boolean {
  return problem?.error.code === "workspace_unavailable";
}

/**
 * A Session keeps its folder for good, and takes no message once the end of a model call is
 * unknown. The work goes on in another Session, with what was typed or left unanswered here.
 */
export function ClosedSessionRow() {
  const t = useT();
  const agent = useAgent();
  const session = useActiveSession();
  const problem = useActiveSessionProblem();
  const { reason } = useAgentInputAvailability();
  const composer = useComposer();
  const typed = composer.useHasInput();
  const { startSessionLike } = useWorkIndexActions();

  const path = session?.workspace.path ?? "";
  const refused = refusedWithoutFolder(problem);
  const folderGone = session?.workspace.availability === "unavailable" || refused;

  const goOnElsewhere = () => {
    if (!session) return;
    if (refused) problem?.dismiss();
    const unanswered =
      folderGone || typed
        ? undefined
        : agent
            .activeAgentConversation()
            ?.messages.findLast(({ role, steer }) => role === "user" && !steer);
    composer.moveDraft(session.id, "");
    startSessionLike(session);
    if (unanswered) composer.captureDraftRecovery("")(messageDraftContent(unanswered));
  };

  return (
    <AgentTrayNotice
      shown={session !== undefined && (folderGone || reason === "effect_unresolved")}
      mark={<Icon name="alert" size="sm" className={stylex.props(vocab.hold).className} />}
      action={
        <Button size="sm" variant="ghost" onClick={goOnElsewhere}>
          {t("closedSession.continue")}
        </Button>
      }
    >
      <span title={folderGone ? path : undefined}>
        {folderGone
          ? t("closedSession.folder", { folder: splitFilePath(path).name || path })
          : t("closedSession.message")}
      </span>
    </AgentTrayNotice>
  );
}
