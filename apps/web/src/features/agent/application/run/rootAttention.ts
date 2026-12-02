import { type LossReason } from "@/foundation/protocolValues.generated";
import { type AgentRunView, type AgentSessionView } from "@/features/agent/public/sessionView";
import { isAgentRunFailure, runFailureProblem } from "@/features/agent/application/view/runOutcome";
import type { RootRunSettlement as ComponentRootRunSettlement } from "@flame/component-sdk";
export interface RootRunSettlement extends ComponentRootRunSettlement {
  runId: string;
  segmentId: string | null;
  lossReason?: LossReason;
}

export function terminalSettlementStatus(
  outcome: AgentRunView["outcome"],
): Exclude<RootRunSettlement["status"], "needsInput"> {
  if (isAgentRunFailure(outcome)) return "error";
  switch (outcome?.type) {
    case "canceled":
      return "canceled";
    default:
      return "finished";
  }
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
  const problem =
    run.status === "finished" && isAgentRunFailure(run.outcome)
      ? runFailureProblem(run.outcome)
      : null;
  return {
    sessionId: run.sessionId,
    runId,
    segmentId,
    status: run.status === "waiting" ? "needsInput" : terminalSettlementStatus(run.outcome),
    errorMessage: problem?.message ?? null,
    ...(problem?.lossReason ? { lossReason: problem.lossReason } : {}),
  };
}
