import { type AgentDependencies } from "@/features/agent/application/agentDependencies";
import { selectCurrentRootRun } from "@/features/agent/application/view/runTree";

export function stopCurrentRootRun(agentAccess: AgentDependencies): boolean {
  const sessionId = agentAccess.state.getActiveSessionId();
  const view = agentAccess.view.getSession(sessionId)?.view;
  const root = view && selectCurrentRootRun(view);
  // Escape retains its existing scope even when a waiting turn can be stopped explicitly.
  return root?.status === "running" && cancelSessionRun(agentAccess, { sessionId, runId: root.id });
}

interface RunCommandTarget {
  readonly sessionId: string;
  readonly runId: string;
}

export function cancelSessionRun(
  { stops, view }: AgentDependencies,
  { sessionId, runId }: RunCommandTarget,
): boolean {
  const session = view.getSession(sessionId)?.view;
  const run = session?.runsById.get(runId);
  if (!session?.historyId || run?.sessionId !== sessionId || !run.actions.cancel.condition)
    return false;
  return stops.request({ sessionId, historyId: session.historyId, runId });
}
