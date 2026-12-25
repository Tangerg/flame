import { useCallback } from "react";
import { useAgentDependencies } from "../agentContext";
import type { AgentRuntimeGateway } from "../runtimeGateway";
import { reportSessionError } from "./reportSessionError";

export function useUnknownOutcomes() {
  return useAgentDependencies().view.useUnknownOutcomes();
}

export function useAcknowledgeEffects() {
  const agent = useAgentDependencies();
  return useCallback(
    async (input: Parameters<AgentRuntimeGateway["acknowledgeEffects"]>[0]): Promise<boolean> => {
      const owner = agent.commands.current();
      try {
        await owner.serializeSessionEdit(input.sessionId, () =>
          agent.runtime.acknowledgeEffects(input),
        );
        return true;
      } catch (error) {
        if (owner.isCurrent()) reportSessionError(agent.notifications, "acknowledge", error);
        return false;
      }
    },
    [agent],
  );
}
