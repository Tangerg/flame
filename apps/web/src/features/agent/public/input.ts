import type { DraftPart } from "@/features/agent/public/contentBlock";
import { useCallback } from "react";
import { useAgentDependencies } from "@/features/agent/application/agentContext";
import { submitCapturedAgentInput } from "@/features/agent/application/input/submitAgentInput";

export {
  useAgentInputAvailability,
  useMessageUnderWay,
  useResendAvailable,
  useSubmitChatInput,
  type SubmitChatInput,
} from "@/features/agent/application/input/chatSend";
export { type AgentInputSettlement } from "@/features/agent/application/input/inputSubmission";
export { withSavedContents } from "@/features/agent/application/session/historyActions";
export {
  useUnansweredInput,
  type UnansweredInput,
} from "@/features/agent/application/input/unansweredInput";

export function useSubmitCapturedAgentInput() {
  const agentAccess = useAgentDependencies();
  return useCallback(
    (sessionId: string, input: DraftPart[], signal: AbortSignal) =>
      submitCapturedAgentInput(agentAccess, sessionId, input, signal),
    [agentAccess],
  );
}
