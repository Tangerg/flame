import { type AgentDependencies } from "@/features/agent/application/agentDependencies";
import { refreshAgentSessionProjection } from "@/features/agent/application/session/refreshSessionProjection";

export async function synchronizeRewrittenSessionView(
  agentAccess: AgentDependencies,
  sessionId: string,
  restoredHistoryId?: string,
): Promise<boolean> {
  const entry = agentAccess.view.getSession(sessionId);
  if (!entry) return false;
  // A rollback receipt can precede the old watch's historyChanged reset.
  // That watch cannot own the read which admits the replacement Run.
  const replace =
    entry.synchronize &&
    entry.actions &&
    restoredHistoryId &&
    entry.view.historyId !== restoredHistoryId;
  if (replace) agentAccess.view.retireProjectionGeneration([sessionId]);
  const committed = entry.synchronize
    ? await entry.synchronize(replace ? "replace-live" : "after-live")
    : Boolean(
        await refreshAgentSessionProjection(agentAccess, sessionId, { history: "invalidate" }),
      );
  if (committed || !agentAccess.view.getSession(sessionId)) return committed;
  throw new Error(`could not refresh rewritten Session ${sessionId}`);
}
