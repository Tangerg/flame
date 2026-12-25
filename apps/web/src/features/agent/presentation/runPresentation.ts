import {
  type AgentProblem,
  type AgentRunFailureOutcome,
  type AgentRunView,
  type ToolCall,
} from "@/features/agent/public/sessionView";
import { approvalHeadline, toolActionLabel } from "@/features/agent/presentation/toolLabel";
import type { PendingRunInput } from "@/features/agent/application/run/pendingInputs";
import { type Translate } from "@/lib/i18n/index";
import { describeFailureCode } from "@/lib/rpcErrors";
import {
  isAgentRunFailure,
  runFailureProblem,
  terminalRunPresentationState,
  type TerminalRunPresentationState,
} from "@/features/agent/application/view/runOutcome";

export type AgentRunPresentationState = "running" | "waiting" | TerminalRunPresentationState;

const statusKeys = {
  running: "session.status.running",
  waiting: "session.status.waiting",
  error: "agent.runOutcome.failed",
  canceled: "session.status.stopped",
  unconfirmed: "agent.runOutcome.ended",
  finished: "agent.runOutcome.ended",
} as const satisfies Record<AgentRunPresentationState, string>;

export function agentRunStatusLabel(t: Translate, state: AgentRunPresentationState): string {
  return t(statusKeys[state]);
}

export function describeSessionProblem(
  t: Translate,
  error: AgentProblem,
): { headline: string; detail: string | undefined } {
  const named =
    (error.lossReason ? t(`agent.loss.${error.lossReason}`) : undefined) ??
    describeFailureCode(error.code);
  if (!named) return { headline: error.message ?? t("runError.unknown"), detail: undefined };
  return { headline: named, detail: error.message !== named ? error.message : undefined };
}

/** Says how a Run failed. Only an error of Flame itself has more to it than that. */
export function describeRunFailure(
  t: Translate,
  outcome: AgentRunFailureOutcome,
): { headline: string; detail?: string } {
  if (outcome.type === "timedOut") return { headline: t("agent.runOutcome.timedOut") };
  const problem = runFailureProblem(outcome);
  if (
    problem.code === "provider_unavailable" &&
    outcome.unresolvedEffects?.some(({ subject }) => subject?.type === "Invocation")
  )
    return { headline: t("agent.runOutcome.cutOff") };
  const { headline, detail } = describeSessionProblem(t, problem);
  return { headline, detail: problem.code === "internal" ? detail : undefined };
}

export function agentRunIsRunning(run: Pick<AgentRunView, "status">): boolean {
  return run.status === "running";
}

export function agentRunIsFinished(run: Pick<AgentRunView, "status">): boolean {
  return run.status === "finished";
}

export function agentRunPresentationState(
  run: Pick<AgentRunView, "status" | "outcome">,
): AgentRunPresentationState {
  return agentRunIsFinished(run) ? terminalRunPresentationState(run.outcome) : run.status;
}

export function pendingRunInputTitle(t: Translate, input: PendingRunInput): string {
  const action =
    input.type === "question"
      ? input.prompt || t("question.action.open")
      : t("workIndex.pending.approval", { action: approvalHeadline(t, input.tool) });
  return input.childRunId ? t("workIndex.pending.subagent", { action }) : action;
}

export function agentRunDetail(
  t: Translate,
  run: AgentRunView,
  tools: Readonly<Record<string, ToolCall>>,
): string | null {
  if (run.status === "waiting") return null;
  if (agentRunIsRunning(run)) {
    const tool = Object.values(tools).find((t) => t.runId === run.id && t.status === "running");
    return tool ? toolActionLabel(t, tool, "doing").value : null;
  }
  if (isAgentRunFailure(run.outcome)) return describeRunFailure(t, run.outcome).headline;
  switch (run.outcome?.type) {
    case "canceled":
      return run.outcome.detail ?? null;
    case "completed":
    case undefined:
      return null;
  }
}
