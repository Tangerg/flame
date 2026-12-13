import {
  type AgentProblem,
  type AgentRunView,
  type ToolCall,
} from "@/features/agent/public/sessionView";
import { approvalHeadline, toolActionLabel } from "@/features/agent/presentation/toolLabel";
import type { PendingRunInput } from "@/features/agent/application/run/pendingInputs";
import type { Activity } from "@flame/runtime-client/wire";
import { type Translate } from "@/lib/i18n/index";
import { describeErrorType } from "@/lib/rpcErrors";
import {
  isAgentRunFailure,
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

function describeActiveRunRefusal(t: Translate, problem: AgentProblem): string | undefined {
  if (problem.code !== "session_has_active_run") return undefined;
  if (problem.activeRun?.status === "running") return t("runError.activeRun.running");
  if (problem.activeRun?.status === "waiting") return t("runError.activeRun.waiting");
  return undefined;
}

export function describeSessionProblem(
  t: Translate,
  error: AgentProblem,
): { headline: string; detail: string | undefined } {
  const named =
    describeActiveRunRefusal(t, error) ??
    (error.lossReason ? t(`agent.loss.${error.lossReason}`) : undefined) ??
    describeErrorType(error.code);
  if (!named) return { headline: error.message ?? t("runError.unknown"), detail: undefined };
  return { headline: named, detail: error.message !== named ? error.message : undefined };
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

function agentRunActivityLabel(
  t: Translate,
  activity: Activity,
  tools: Readonly<Record<string, ToolCall>>,
): string {
  switch (activity.type) {
    case "callingModel":
    case "modelCallFailed":
    case "applyingUserInput":
      return t(`agent.activity.${activity.type}`);
    case "toolCall": {
      const tool = tools[activity.itemId];
      return tool ? toolActionLabel(t, tool, "doing").value : activity.tool;
    }
  }
}

export function agentRunDetail(
  t: Translate,
  run: AgentRunView,
  tools: Readonly<Record<string, ToolCall>>,
): string | null {
  if (!agentRunIsFinished(run)) {
    const activity = run.progress?.activity;
    return activity ? agentRunActivityLabel(t, activity, tools) : null;
  }
  if (run.outcome?.type === "lost") return t(`agent.loss.${run.outcome.loss.reason}`);
  if (isAgentRunFailure(run.outcome)) return run.outcome.error.message ?? null;
  switch (run.outcome?.type) {
    case "canceled":
      return run.outcome.detail ?? null;
    case "completed":
    case undefined:
      return null;
  }
}
