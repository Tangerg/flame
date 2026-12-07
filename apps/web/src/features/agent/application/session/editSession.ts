import { type AgentCommandOwner } from "@/features/agent/application/agentCommandOwner";
import {
  invalidateAgentSessions,
  publishAgentSessionSummary,
  type AgentSessionSummary,
} from "@/features/agent/application/session/sessionQueries";

export function editAgentSession(
  owner: AgentCommandOwner,
  sessionId: string,
  write: () => Promise<AgentSessionSummary>,
): Promise<void> {
  return owner.serializeSessionEdit(sessionId, async () => {
    let updated: AgentSessionSummary | undefined;
    try {
      updated = await write();
    } finally {
      if (owner.isCurrent()) {
        invalidateAgentSessions([sessionId]);
        if (updated) publishAgentSessionSummary(updated);
      }
    }
  });
}
