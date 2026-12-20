import type { DraftPart } from "@/features/agent/public/contentBlock";
import { useAgentDependencies } from "@/features/agent/application/agentContext";
import { useCallback } from "react";
import { resolveAgentRunStartOptions } from "@/features/agent/public/runOptions";

import { useActiveSessionId } from "@/features/agent/application/session/activeSession";
import { useCurrentRootMaterial } from "@/features/agent/application/run/runReadModel";
import { submitAgentInput } from "@/features/agent/application/input/submitAgentInput";
import { type AgentInputSettlement } from "@/features/agent/application/input/inputSubmission";

export type SubmitChatInput = (
  sessionId: string,
  input: DraftPart[],
) => Promise<AgentInputSettlement> | null;

export function useSubmitChatInput(): SubmitChatInput {
  const agentAccess = useAgentDependencies();

  return useCallback(
    (sessionId: string, input: DraftPart[]) =>
      submitAgentInput(agentAccess, sessionId, input, resolveAgentRunStartOptions(sessionId)),
    [agentAccess],
  );
}

export function useCanSendToAgent(): boolean {
  const agentAccess = useAgentDependencies();

  const sessionId = useActiveSessionId();
  const send = agentAccess.view.useAction("send");
  const root = useCurrentRootMaterial();
  return canAcceptChatInput(sessionId, Boolean(send), root.status);
}

function canAcceptChatInput(
  sessionId: string,
  mountedSendAvailable: boolean,
  rootStatus: "idle" | "running" | "waiting" | "finished",
): boolean {
  return Boolean(sessionId) && mountedSendAvailable && rootStatus !== "waiting";
}
