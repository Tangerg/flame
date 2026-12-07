import {
  type AgentProblem,
  type AgentRunFailureOutcome,
  type AgentRunOutcome,
} from "@/features/agent/public/sessionView";
export function isAgentRunFailure(
  outcome: AgentRunOutcome | null | undefined,
): outcome is AgentRunFailureOutcome {
  return outcome?.type === "timedOut" || outcome?.type === "failed" || outcome?.type === "lost";
}

export function hasRunOutcomeDetails(outcome: AgentRunOutcome | null | undefined): boolean {
  return outcome != null && (outcome.type !== "completed" || !!outcome.unresolvedEffects?.length);
}

export function runFailureProblem(outcome: AgentRunFailureOutcome): AgentProblem {
  return outcome.type === "lost" ? { lossReason: outcome.loss.reason } : outcome.error;
}

export type TerminalRunPresentationState = "finished" | "error" | "canceled" | "unconfirmed";

export function terminalRunPresentationState(
  outcome: AgentRunOutcome | null | undefined,
): TerminalRunPresentationState {
  if (outcome?.type === "lost") return "unconfirmed";
  if (isAgentRunFailure(outcome)) return "error";
  return outcome?.type === "canceled" ? "canceled" : "finished";
}
