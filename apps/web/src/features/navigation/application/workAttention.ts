import { useTranscriptReveal } from "@/ui/agent/transcript-reader";
import { useT } from "@/lib/i18n/index";
import { usePendingRunInputs } from "@/features/agent/public/run";
import { sessionDisplayTitle } from "@/features/agent/public/session";
import { approvalHeadline } from "@/features/chat/public/message/rendering";
import { useRuntimeCommandsAvailable } from "@/features/connection/public/serviceStatus";
import { useWorkspace } from "@/features/workspace/public/workspace";
import { useOpenInterrupt } from "@/features/workspace/public/useOpenInterrupt";
import { useShowTranscript } from "@/features/workspace/public/useShowTranscript";
import { openWorkspaceSubagentRun } from "@/features/workspace/public/navigation";
import { type WorkSession } from "@/features/navigation/domain/workIndex";
import { useWorkIndexActions } from "@/features/navigation/application/workIndexActions";
import { useSessionReviews } from "@/features/navigation/application/sessionReviews";

export function useWorkAttention(sessions: readonly WorkSession[]) {
  const t = useT();
  const inputs = usePendingRunInputs();
  const reviews = useSessionReviews();
  const available = useRuntimeCommandsAvailable();
  const actions = useWorkIndexActions();
  const workspace = useWorkspace();
  const openInterrupt = useOpenInterrupt();
  const showTranscript = useShowTranscript();
  const [, setReveal] = useTranscriptReveal();
  const sessionById = new Map(sessions.map((session) => [session.id, session]));
  const inputFailure = available ? inputs.error : null;
  const currentInputs = inputs.isCurrent ? inputs.data : undefined;
  const pendingInputs =
    currentInputs?.flatMap((input) => {
      const session = sessionById.get(input.sessionId);
      if (!session) return [];
      const action =
        input.type === "question"
          ? input.prompt || t("question.action.open")
          : t("workIndex.pending.approval", {
              action: approvalHeadline(t, input.tool.name, input.tool.category),
            });
      return [
        {
          id: input.itemId,
          sessionId: input.sessionId,
          title: sessionDisplayTitle(t, session.title),
          detail: input.childRunId ? t("workIndex.pending.subagent", { action }) : action,
          open: (origin: HTMLElement) => {
            actions.selectSession(input.sessionId);
            openInterrupt?.(input, origin);
          },
        },
      ];
    }) ?? [];
  const failures = sessions.flatMap((session) => {
    const result = session.unreadOutcome;
    if (result?.kind !== "failure") return [];
    return [
      {
        id: result.runId,
        sessionId: session.id,
        title: sessionDisplayTitle(t, session.title),
        detail: t("workIndex.pending.viewFailure"),
        open: () => {
          actions.selectSession(session.id);
          showTranscript(session.id);
          setReveal?.({ kind: "runOutcome", sessionId: session.id, runId: result.runId });
        },
      },
    ];
  });
  const childFailures = sessions.flatMap((session) =>
    (session.childFailures ?? []).map((failure) => ({
      id: failure.runId,
      sessionId: session.id,
      title: failure.taskLabel || t("agent.runTree.delegated.one"),
      detail: t("workIndex.pending.childFailure", {
        session: sessionDisplayTitle(t, session.title),
      }),
      open: (origin: HTMLElement) => {
        actions.selectSession(session.id);
        setReveal?.({ kind: "childFailure", sessionId: session.id, runId: failure.runId });
        openWorkspaceSubagentRun(workspace, failure.runId, origin);
      },
    })),
  );
  const pendingReviews = reviews.flatMap((review) => {
    const session = sessionById.get(review.sessionId);
    return session
      ? [
          {
            ...review,
            detail: t("workIndex.pending.review", {
              session: sessionDisplayTitle(t, session.title),
            }),
          },
        ]
      : [];
  });
  const pending = [...pendingInputs, ...failures, ...childFailures, ...pendingReviews];
  return { pending, inputFailure, retry: inputs.refetch };
}
