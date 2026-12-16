import { useAgentDependencies } from "@/features/agent/application/agentContext";
import { useCallback } from "react";
import { invalidateAgentSessions } from "@/features/agent/application/session/sessionQueries";

import { reportSessionError } from "@/features/agent/application/session/reportSessionError";

export function useDeleteSession(): (id: string) => Promise<void> {
  const agentAccess = useAgentDependencies();

  return useCallback(
    async (id) => {
      const owner = agentAccess.commands.current();
      const runtime = agentAccess.runtime;
      const state = agentAccess.state;
      try {
        await owner.run(() => runtime.deleteSession(id));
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
