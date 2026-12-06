import { type LossReason } from "@/foundation/protocolValues.generated";
import { type AgentSessionView } from "@/features/agent/public/sessionView";
import {
  isAgentRunFailure,
  runFailureProblem,
  terminalRunPresentationState,
} from "@/features/agent/application/view/runOutcome";
import type { RootRunSettlement as ComponentRootRunSettlement } from "@flame/component-sdk";
export interface RootRunSettlement extends ComponentRootRunSettlement {
  runId: string;
  segmentId: string | null;
  lossReason?: LossReason;
}

export function projectRootRunSettlement(
  previous: AgentSessionView,
  next: AgentSessionView,
  runId: string,
  segmentId: string | null,
): RootRunSettlement | null {
  if (previous === next) return null;
  const before = previous.runsById.get(runId);
  const run = next.runsById.get(runId);
  if (
    !before ||
    !run ||
    run.parentRunId !== null ||
    before.status === run.status ||
    before.status === "finished" ||
    run.status === "running"
  )
    return null;
  const outcome = run.status === "finished" ? run.outcome : null;
  const problem = isAgentRunFailure(outcome) ? runFailureProblem(outcome) : null;
  const state = terminalRunPresentationState(outcome);
  return {
    sessionId: run.sessionId,
    runId,
    segmentId,
    status: run.status === "waiting" ? "needsInput" : state === "unconfirmed" ? "error" : state,
    errorMessage: problem?.message ?? null,
    ...(problem?.lossReason ? { lossReason: problem.lossReason } : {}),
  };
}
