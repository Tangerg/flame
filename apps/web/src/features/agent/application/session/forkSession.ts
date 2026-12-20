import { type AgentDependencies } from "@/features/agent/application/agentDependencies";
import { invalidateAgentSessions } from "@/features/agent/application/session/sessionQueries";
import { reportSessionError } from "@/features/agent/application/session/reportSessionError";
import { type AgentRuntimeGateway } from "@/features/agent/application/runtimeGateway";

export function forkSession(
  agentAccess: AgentDependencies,
  request: Parameters<AgentRuntimeGateway["forkSession"]>[0],
  failureTarget: "notification" | "caller" = "notification",
): Promise<void> {
  const owner = agentAccess.commands.current();
  const runtime = agentAccess.runtime;
  const state = agentAccess.state;
  const { sessionId, fromRunId, review } = request;
  const key = review?.preview.id ?? (fromRunId ? `${sessionId}:${fromRunId}` : sessionId);
  return owner
    .runSessionFork(key, async () => {
      const forkedId = await runtime.forkSession(request);
      owner.assertCurrent();
      state.selectSession(forkedId);
      invalidateAgentSessions([forkedId]);
    })
    .catch((error: unknown) => {
      if (failureTarget === "caller") throw error;
      if (owner.isCurrent()) reportSessionError(agentAccess.notifications, "fork", error);
    });
}
