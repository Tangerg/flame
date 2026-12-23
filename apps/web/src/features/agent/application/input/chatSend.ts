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

export function useAgentInputAvailability() {
  const { commands, view } = useAgentDependencies();
  const sessionId = useActiveSessionId();
  const opening = useDraftOpening();
  const target = view.useInputTarget();
  const editing = useSyncExternalStore(commands.subscribeEdits, () =>
    commands.isEditing(sessionId),
  );
  return {
    allowed: sessionId ? !editing && target.kind !== "blocked" : !opening,
    reason: target.kind === "blocked" ? target.reason : undefined,
  };
}
