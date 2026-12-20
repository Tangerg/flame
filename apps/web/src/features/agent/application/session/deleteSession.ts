import { useAgentDependencies } from "@/features/agent/application/agentContext";
import { useCallback } from "react";
import { invalidateAgentSessions } from "@/features/agent/application/session/sessionQueries";

import { reportSessionError } from "@/features/agent/application/session/reportSessionError";

import type { AgentSessionSummary } from "./sessionQueries";

export function useDeleteSession(): (
  target: Pick<AgentSessionSummary, "id" | "version" | "historyId" | "lastRootId">,
) => Promise<void> {
  const agentAccess = useAgentDependencies();

  return useCallback(
    async (target) => {
      const { id } = target;
      const owner = agentAccess.commands.current();
      const runtime = agentAccess.runtime;
      const state = agentAccess.state;
      try {
        await owner.run(() => runtime.deleteSession(target));
        owner.assertCurrent();
        state.deleteSession(id);
        invalidateAgentSessions([id]);
      } catch (err) {
        if (owner.isCurrent()) reportSessionError(agentAccess.notifications, "delete", err);
      }
    },
    [agentAccess],
  );
}
