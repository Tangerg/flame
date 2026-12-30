import type { DraftPart } from "@/features/agent/public/contentBlock";
import { useAgentDependencies } from "@/features/agent/application/agentContext";
import { useCallback, useSyncExternalStore } from "react";

import {
  useActiveSessionId,
  useDraftOpening,
  useHistoryRewrite,
} from "@/features/agent/application/session/activeSession";
import { useRunCancellationPending } from "@/features/agent/application/run/runReadModel";
import { submitAgentInput } from "./submitAgentInput";
import type { AgentInputSettlement } from "./inputSubmission";

export type SubmitChatInput = (
  sessionId: string,
  input: DraftPart[],
) => Promise<AgentInputSettlement> | null;

export function useSubmitChatInput(): SubmitChatInput {
  const agentAccess = useAgentDependencies();

  return useCallback(
    (sessionId: string, input: DraftPart[]) => submitAgentInput(agentAccess, sessionId, input),
    [agentAccess],
  );
}

export function useMessageUnderWay(): boolean {
  const resending = useHistoryRewrite()?.resending;
  return useAgentDependencies().view.useMessageUnderWay() || Boolean(resending);
}

export function useAgentInputAvailability() {
  const { commands, view } = useAgentDependencies();
  const sessionId = useActiveSessionId();
  const opening = useDraftOpening();
  const target = view.useInputTarget();
  const editing = useSyncExternalStore(commands.subscribe, () => commands.isEditing(sessionId));
  const rewrite = useHistoryRewrite();
  const stopping = useRunCancellationPending(target.kind === "steer" ? target.runId : null);
  const ready = target.kind !== "blocked" && !stopping && !rewrite;
  const reason = target.kind === "blocked" ? target.reason : undefined;
  return {
    allowed: sessionId ? !editing && ready : !opening,
    reason,
    // The Session is being opened, read or taken back, an earlier message is on its way out, or a
    // Run is stopping or waits for an answer.
    pending: sessionId ? !editing && !ready && (!reason || reason === "run_waiting") : opening,
  };
}

/** A message can also go out again during a turn, which is then stopped for it. */
export function useResendAvailable(): boolean {
  const { allowed, reason } = useAgentInputAvailability();
  return allowed || reason === "run_waiting";
}
