import { useCallback, useSyncExternalStore } from "react";
import type { Request } from "@flame/runtime-client/wire";
import { useAgentDependencies } from "@/features/agent/application/agentContext";
import type { AnswerContent } from "@/features/agent/domain/hitl";

export function usePendingRequest(runId?: string) {
  const { view, answers } = useAgentDependencies();
  const set = view.useOpenSet();
  return useSyncExternalStore(answers.subscribe, () =>
    set?.condition
      ? set.requests.find(
          (request) =>
            (!runId || request.runId === runId) &&
            request.answer.condition &&
            answers.state(set.sessionId, request.id) === "unsubmitted",
        )
      : undefined,
  );
}

export function useAnswer(request?: Request) {
  const { answers } = useAgentDependencies();
  const state = useSyncExternalStore(answers.subscribe, () =>
    request ? answers.state(request.sessionId, request.id) : "unsubmitted",
  );
  const submit = useCallback(
    (content: AnswerContent) => request !== undefined && answers.stage(request, content),
    [answers, request],
  );
  return { state, available: !!request?.answer.condition && state === "unsubmitted", submit };
}
