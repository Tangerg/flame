import {
  type AgentRunFailureOutcome,
  type AgentSessionView,
} from "@/features/agent/public/sessionView";
import {
  isAgentRunFailure,
  terminalRunPresentationState,
} from "@/features/agent/application/view/runOutcome";
import type { RootRunSettlement as ComponentRootRunSettlement } from "@flame/component-sdk";
export interface RootRunSettlement extends Pick<
  ComponentRootRunSettlement,
  "sessionId" | "status"
> {
  runId: string;
  failure?: AgentRunFailureOutcome;
}

export function projectRootRunSettlement(
  previous: AgentSessionView,
  next: AgentSessionView,
  runId: string,
): RootRunSettlement | null {
  if (previous === next) return null;
  const before = previous.runsById.get(runId);
  const run = next.runsById.get(runId);
  if (
    (before === undefined && previous.session?.historyId !== next.session?.historyId) ||
    !run ||
    run.parentRunId !== null ||
    before?.status === run.status ||
    before?.status === "finished" ||
    run.status === "running"
  )
    return null;
  const outcome = run.status === "finished" ? run.outcome : null;
  const state = terminalRunPresentationState(outcome);
  return {
    sessionId: run.sessionId,
    runId,
    status: run.status === "waiting" ? "needsInput" : state === "unconfirmed" ? "error" : state,
    ...(isAgentRunFailure(outcome) ? { failure: outcome } : {}),
  };
}
