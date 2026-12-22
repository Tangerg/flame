import { useCallback, useSyncExternalStore } from "react";
import type { Answer, Request } from "@flame/runtime-client/wire";
import { useAgentDependencies } from "@/features/agent/application/agentContext";

export function usePendingRequest(runId?: string) {
  const { view, answers } = useAgentDependencies();
  const set = view.useOpenSet();
  return useSyncExternalStore(answers.subscribe, () =>
    set?.condition
      ? set.requests.find(
          (request) =>
            (!runId || request.runId === runId) &&
            request.answer.allowed &&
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
    (answer: Answer) => request !== undefined && answers.stage(request, answer),
    [answers, request],
  );
  return { state, available: !!request?.answer.allowed && state === "unsubmitted", submit };
}
