import { useTranscriptActions } from "@/ui/agent/transcript-reader";
import { useT } from "@/lib/i18n/index";
import { usePendingRunInputs } from "@/features/agent/public/run";
import { sessionDisplayTitle } from "@/features/agent/public/session";
import { pendingRunInputTitle } from "@/features/agent/public/runPresentation";
import { useRuntimeCommandsAvailable } from "@/features/connection/public/serviceStatus";
import { useWorkspace } from "@/features/workspace/public/workspace";
import { useOpenRequest } from "@/features/workspace/public/useOpenRequest";
import { useShowTranscript } from "@/features/workspace/public/useShowTranscript";
import { openWorkspaceSubagentRun } from "@/features/workspace/public/navigation";
import type { WorkSession } from "@/features/navigation/domain/workIndex";
import { useWorkIndexActions } from "./workIndexActions";
import { useSessionReviews } from "./sessionReviews";

interface WorkAttentionTarget {
  kind: "request" | "runOutcome" | "childFailure" | "review";
  /** Names the asking Item, the failed Run or the review. */
  id: string;
  sessionId: string;
}

export interface WorkAttentionItem extends WorkAttentionTarget {
  title: string;
  detail: string;
}

export function useWorkAttention(sessions: readonly WorkSession[]) {
  const t = useT();
  const inputs = usePendingRunInputs();
  const reviews = useSessionReviews();
  const available = useRuntimeCommandsAvailable();
  const actions = useWorkIndexActions();
  const workspace = useWorkspace();
  const openRequest = useOpenRequest();
  const showTranscript = useShowTranscript();
  const transcript = useTranscriptActions();
  const sessionById = new Map(sessions.map((session) => [session.id, session]));
  const pending: WorkAttentionItem[] = [];
  for (const input of inputs.data ?? []) {
    const session = sessionById.get(input.sessionId);
    if (!session) continue;
    pending.push({
      kind: "request",
      id: input.itemId,
      sessionId: session.id,
      title: sessionDisplayTitle(t, session.title),
      detail: pendingRunInputTitle(t, input),
    });
  }
  for (const session of sessions) {
    const result = session.unreadOutcome;
    if (result?.kind !== "failure") continue;
    pending.push({
      kind: "runOutcome",
      id: result.runId,
      sessionId: session.id,
      title: sessionDisplayTitle(t, session.title),
      detail: t("workIndex.pending.viewFailure"),
    });
  }
  for (const session of sessions) {
    for (const failure of session.childFailures ?? []) {
      pending.push({
        kind: "childFailure",
        id: failure.runId,
        sessionId: session.id,
        title: failure.taskLabel || t("agent.runTree.delegated.one"),
        detail: t("workIndex.pending.childFailure", {
          session: sessionDisplayTitle(t, session.title),
        }),
      });
    }
  }
  for (const review of reviews) {
    const session = sessionById.get(review.sessionId);
    if (!session) continue;
    pending.push({
      kind: "review",
      id: review.id,
      sessionId: session.id,
      title: review.title,
      detail: t("workIndex.pending.review", { session: sessionDisplayTitle(t, session.title) }),
    });
  }

  const open = ({ kind, id, sessionId }: WorkAttentionTarget, origin: HTMLElement) => {
    if (kind === "review") {
      reviews.find((review) => review.id === id)?.open(origin);
      return;
    }
    actions.selectSession(sessionId);
    if (kind === "request") {
      openRequest?.({ sessionId, itemId: id });
      return;
    }
    transcript?.setReveal({ kind, sessionId, runId: id });
    if (kind === "childFailure") {
      openWorkspaceSubagentRun(workspace, id, origin);
    } else {
      showTranscript(sessionId);
    }
  };

  return {
    pending,
    open,
    isPending: inputs.isPending,
    inputFailure: available ? inputs.error : null,
    retry: inputs.refetch,
  };
}

export type OpenWorkAttention = ReturnType<typeof useWorkAttention>["open"];
