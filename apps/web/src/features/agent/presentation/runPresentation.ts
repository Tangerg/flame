import {
  type AgentProblem,
  type AgentRunFailureOutcome,
  type AgentRunView,
} from "@/features/agent/public/sessionView";
import { approvalHeadline } from "@/features/agent/presentation/toolLabel";
import type { PendingRunInput } from "@/features/agent/application/run/pendingInputs";
import type { DisplayedSessionProblem } from "@/features/agent/application/view/problemPresentation";
import { type Translate } from "@/lib/i18n/index";
import { describeFailureCode } from "@/lib/rpcErrors";
import {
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

interface Description {
  headline: string;
  detail?: string;
}

function describeProblem(t: Translate, { code, message }: AgentProblem): Description {
  const named = describeFailureCode(code);
  return named
    ? { headline: named, detail: message }
    : { headline: message ?? t("runError.unknown") };
}

/** Says how a Run failed. Only an error of Flame itself has more to it than that. */
export function describeRunFailure(t: Translate, outcome: AgentRunFailureOutcome): Description {
  switch (outcome.type) {
    case "timedOut":
      return { headline: t("agent.runOutcome.timedOut") };
    case "lost":
      return { headline: t(`agent.loss.${outcome.loss.reason}`) };
    case "failed": {
      const { headline, detail } = describeProblem(t, outcome.error);
      return outcome.error.code === "internal" ? { headline, detail } : { headline };
    }
  }
}

export function describeSessionProblem(
  t: Translate,
  problem: DisplayedSessionProblem,
): Description {
  return problem.kind === "command"
    ? describeProblem(t, problem.error)
    : describeRunFailure(t, problem.outcome);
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

function pendingRunInputSubject(t: Translate, input: PendingRunInput): string {
  switch (input.type) {
    case "question":
      return input.prompt;
    case "planReview":
      return t("plan.review.title");
    case "unavailable":
      return t("session.status.waiting");
    case "approval": {
      const headline = approvalHeadline(t, input.tool);
      return input.target ? `${headline} · ${input.target}` : headline;
    }
  }
}

export function pendingRunInputTitle(t: Translate, input: PendingRunInput): string {
  const action = pendingRunInputSubject(t, input);
  return input.childRunId ? t("workIndex.pending.subagent", { action }) : action;
}
