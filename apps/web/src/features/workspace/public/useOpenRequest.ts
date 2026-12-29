import { useMemo } from "react";
import { usePendingRequest } from "@/features/agent/public/hitl";
import { useT } from "@/lib/i18n/index";
import { useTranscriptReveal } from "@/ui/agent/transcript-reader";
import { useShowTranscript } from "./useShowTranscript";
import { useOptionalWorkspace } from "./workspace";

export function useOpenRequest() {
  const workspace = useOptionalWorkspace();
  const showTranscript = useShowTranscript();
  const [, setReveal] = useTranscriptReveal();
  return useMemo(() => {
    if (!workspace || !setReveal) return undefined;
    return (
      {
        sessionId,
        itemId,
        childRunId,
      }: { sessionId: string; itemId: string; childRunId: string | null },
      origin?: HTMLElement,
    ) => {
      setReveal({ kind: "request", sessionId, itemId, childRunId });
      if (childRunId) {
        workspace.navigation.openSubagentRun(childRunId, origin);
      } else {
        showTranscript(sessionId);
      }
    };
  }, [workspace, setReveal, showTranscript]);
}

const ACTIONS = {
  approval: "composer.action.reviewApproval",
  question: "question.action.open",
  planReview: "plan.review.title",
  unavailable: "session.status.waiting",
} as const;

export function usePendingRequestJump(runId?: string) {
  const t = useT();
  const request = usePendingRequest(runId);
  const open = useOpenRequest();
  if (!request || !open) return;
  const { sessionId, itemId, kind } = request;
  const childRunId = request.runId !== request.rootRunId ? request.runId : null;
  // Root questions already have an answer action in the composer.
  if (!childRunId && kind !== "approval") return;
  return {
    label: t(ACTIONS[kind]),
    childRunId,
    open: (origin: HTMLElement) => open({ sessionId, itemId, childRunId }, origin),
  };
}
