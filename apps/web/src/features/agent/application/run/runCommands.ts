import { type AgentDependencies } from "@/features/agent/application/agentDependencies";
import { selectCurrentRootRun } from "@/features/agent/application/view/runTree";

export function stopCurrentRootRun(agentAccess: AgentDependencies): boolean {
  const sessionId = agentAccess.state.getActiveSessionId();
  const entry = agentAccess.view.getSession(sessionId);
  // Escape retains its existing scope even when a waiting turn can be stopped explicitly.
  if (!entry?.actions || selectCurrentRootRun(entry.view)?.status !== "running") return false;
  return entry.actions.stop();
}

interface RunCommandTarget {
  readonly sessionId: string;
  readonly runId: string;
}

export function cancelSessionRun(
  agentAccess: AgentDependencies,
  { sessionId, runId }: RunCommandTarget,
): boolean {
  const entry = agentAccess.view.getSession(sessionId);
  const run = entry?.view.runsById.get(runId);
  if (!entry?.actions || !run || run.sessionId !== sessionId || run.status === "finished") {
    return false;
  }
  return entry.actions.cancellation.cancel(run.id);
}
