import * as stylex from "@stylexjs/stylex";
import { vocab } from "@flame/ui";
import { AgentRow } from "@/ui/agent/index";
import { DataError } from "@/ui/atoms/data-error";
import { useTranscriptReveal } from "@/ui/agent/transcript-reader";
import { useT } from "@/lib/i18n/index";
import { usePendingRunInputs } from "@/features/agent/public/run";
import { sessionDisplayTitle } from "@/features/agent/public/session";
import { approvalHeadline } from "@/features/chat/public/message/rendering";
import { useRuntimeCommandsAvailable } from "@/features/connection/public/serviceStatus";
import { useWorkIndex, useWorkIndexActions } from "@/features/navigation/public/workIndex";
import { useSessionReviews } from "@/features/navigation/public/sessionReviews";
import {
  openWorkspaceSubagentRun,
  selectWorkspaceChat,
} from "@/features/workspace/public/navigation";
import { useWorkspace } from "@/features/workspace/public/workspace";
import { space } from "@flame/ui/tokens.stylex";
import { CollectionSection } from "./CollectionSection";

const styles = stylex.create({
  list: { listStyle: "none", margin: 0, padding: 0 },
});

export function AttentionSection() {
  const t = useT();
  const { recents: sessions } = useWorkIndex();
  const inputs = usePendingRunInputs();
  const reviews = useSessionReviews();
  const available = useRuntimeCommandsAvailable();
  const actions = useWorkIndexActions();
  const workspace = useWorkspace();
  const [, setReveal] = useTranscriptReveal();
  const sessionById = new Map(sessions.map((session) => [session.id, session]));
  const inputFailure = available ? inputs.error : null;
  const currentInputs = inputs.isError ? undefined : inputs.data;
  const pendingInputs = currentInputs?.flatMap((input) => {
    const session = sessionById.get(input.sessionId);
    if (!session) return [];
    const action = input.type === "question"
      ? input.prompt || t("question.action.open")
      : t("workIndex.pending.approval", {
          action: approvalHeadline(t, input.tool.name, input.tool.category),
        });
    return [{
      id: input.itemId,
      title: sessionDisplayTitle(t, session.title),
      detail: input.childRunId ? t("workIndex.pending.subagent", { action }) : action,
      open: (origin: HTMLElement) => {
        actions.selectSession(input.sessionId);
        setReveal?.({
          kind: "interrupt",
          sessionId: input.sessionId,
          itemId: input.itemId,
          childRunId: input.childRunId,
        });
        if (input.childRunId) openWorkspaceSubagentRun(workspace, input.childRunId, origin);
        else selectWorkspaceChat(workspace, "hide-dock");
      },
    }];
  }) ?? [];
  const failures = sessions.flatMap((session) => {
    const result = session.unreadOutcome;
    if (result?.kind !== "failure") return [];
    return [{
      id: result.runId,
      title: sessionDisplayTitle(t, session.title),
      detail: t("workIndex.pending.viewFailure"),
      open: () => {
        actions.selectSession(session.id);
        selectWorkspaceChat(workspace, "hide-dock");
        setReveal?.({ kind: "runOutcome", sessionId: session.id, runId: result.runId });
      },
    }];
  });
  const childFailures = sessions.flatMap((session) =>
    (session.childFailures ?? []).map((failure) => ({
      id: failure.runId,
      title: failure.taskLabel || t("agent.runTree.delegated.one"),
      detail: t("workIndex.pending.childFailure", { session: sessionDisplayTitle(t, session.title) }),
      open: (origin: HTMLElement) => {
        actions.selectSession(session.id);
        setReveal?.({ kind: "childFailure", sessionId: session.id, runId: failure.runId });
        openWorkspaceSubagentRun(workspace, failure.runId, origin);
      },
    })),
  );
  const pendingReviews = reviews.flatMap((review) => {
    const session = sessionById.get(review.sessionId);
    return session ? [{
      ...review,
      detail: t("workIndex.pending.review", { session: sessionDisplayTitle(t, session.title) }),
    }] : [];
  });
  const pending = [...pendingInputs, ...failures, ...childFailures, ...pendingReviews];

  if (pending.length === 0 && !inputFailure) return null;

  return (
    <CollectionSection
      title={t("workIndex.section.pending")}
      collapsible
      defaultOpen
      collapsedCount={pending.length}
    >
      {pending.length > 0 && (
        <ul role="list" {...stylex.props(styles.list, vocab.column)}>
          {pending.map(({ id, title, detail, open }) => (
            <li key={id}>
              <AgentRow
                look="quiet"
                revealOverflow
                detail={<bdi>{detail}</bdi>}
                onClick={({ currentTarget }) => open(currentTarget)}
              >
                {title}
              </AgentRow>
            </li>
          ))}
        </ul>
      )}
      {inputFailure && (
        <DataError
          failure={inputFailure}
          title={t("workIndex.pending.loadFailed")}
          sub=""
          size="compact"
          align="start"
          style={{ paddingInline: space.s2 }}
          onRetry={() => void inputs.refetch()}
        />
      )}
    </CollectionSection>
  );
}
