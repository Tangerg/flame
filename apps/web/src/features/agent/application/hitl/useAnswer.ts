import { useCallback, useState, useSyncExternalStore } from "react";
import type { Request } from "@flame/runtime-client/wire";
import { useAgentDependencies } from "@/features/agent/application/agentContext";
import type { AnswerContent } from "@/features/agent/domain/hitl";

/** The request that the reader answers now, and how many more wait behind it. */
export function useRequestInTurn(pickedItemId?: string) {
  const { view, answers } = useAgentDependencies();
  const requests = view.useRequests();
  const request = useSyncExternalStore(answers.subscribe, () =>
    answers.inTurn(requests, pickedItemId),
  );
  const waiting = useSyncExternalStore(answers.subscribe, () => answers.waiting(requests).length);
  return { request, others: Math.max(0, waiting - 1) };
}

/** The first of these requests that still waits for its answer. */
export function useUnanswered(requests: readonly Request[]): Request | undefined {
  const { answers } = useAgentDependencies();
  return useSyncExternalStore(answers.subscribe, () => answers.waiting(requests)[0]);
}

export function useAnswer(request?: Request) {
  const { answers } = useAgentDependencies();
  const state = useSyncExternalStore(answers.subscribe, () =>
    request ? answers.state(request) : "unsubmitted",
  );
  const submit = useCallback(
    (content: AnswerContent) => request !== undefined && answers.stage(request, content),
    [answers, request],
  );
  return { state, available: !!request?.answer.condition && state === "unsubmitted", submit };
}

/** State of a form that lasts as long as its request, even while another conversation is shown. */
export function useRequestState<T>(request: Request, initial: () => T): [T, (next: T) => void] {
  const { answers } = useAgentDependencies();
  const [state, setState] = useState(() => (answers.form(request) as T | undefined) ?? initial());
  const change = useCallback(
    (next: T) => {
      answers.keepForm(request, next);
      setState(next);
    },
    [answers, request],
  );
  return [state, change];
}
