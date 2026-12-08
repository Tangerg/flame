import { type AgentDependencies } from "@/features/agent/application/agentDependencies";
import { selectCurrentRootRun } from "@/features/agent/application/view/runTree";

export function stopCurrentRootRun(agentAccess: AgentDependencies): boolean {
  const sessionId = agentAccess.state.getActiveSessionId();
  const entry = agentAccess.view.getSession(sessionId);
  // Escape retains its existing scope even when a waiting turn can be stopped explicitly.
  if (!entry?.stop || selectCurrentRootRun(entry.view)?.status !== "running") return false;
  return entry.stop();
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
  if (!entry?.cancellation || !run || run.sessionId !== sessionId || run.status === "finished") {
    return false;
  }
  return entry.cancellation.cancel(run.id);
}
