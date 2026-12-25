import type { DraftPart } from "@/features/agent/public/contentBlock";
import { useAgentDependencies } from "@/features/agent/application/agentContext";
import { useCallback, useSyncExternalStore } from "react";

import {
  useActiveSessionId,
  useDraftOpening,
} from "@/features/agent/application/session/activeSession";
import { submitAgentInput } from "@/features/agent/application/input/submitAgentInput";
import { type AgentInputSettlement } from "@/features/agent/application/input/inputSubmission";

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
  const { commands, view } = useAgentDependencies();
  const sessionId = useActiveSessionId();
  const resending = useSyncExternalStore(
    commands.subscribe,
    () => commands.resendingRunId(sessionId) !== null,
  );
  return view.useMessageUnderWay() || resending;
}

export function useAgentInputAvailability() {
  const { commands, view } = useAgentDependencies();
  const sessionId = useActiveSessionId();
  const opening = useDraftOpening();
  const target = view.useInputTarget();
  const editing = useSyncExternalStore(commands.subscribe, () => commands.isEditing(sessionId));
  return {
    allowed: sessionId ? !editing && target.kind !== "blocked" : !opening,
    reason: target.kind === "blocked" ? target.reason : undefined,
    // The Session is still being read, or an earlier message is on its way out.
    pending: Boolean(sessionId) && !editing && target.kind === "blocked" && !target.reason,
  };
}
