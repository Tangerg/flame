import { useAgentDependencies } from "@/features/agent/application/agentContext";
import { useMemo } from "react";
import {
  type AgentProblem,
  type AgentModelSelection,
  type AgentRunOutcome,
  type AgentRunView,
} from "@/features/agent/public/sessionView";

import { runFailureProblem } from "@/features/agent/application/view/runOutcome";
export class CurrentRootMaterial {
  static readonly idle = new CurrentRootMaterial(null);

  readonly runId: string | null;
  readonly status: AgentRunView["status"] | "idle";
  readonly outcome: AgentRunOutcome | null;
  readonly maxModelCalls: number | null;
  readonly contextTokens: number | null;
  readonly modelSelection: AgentModelSelection | null;
  readonly startedAt: number | null;
  readonly finishedAt: string | null;

  private constructor(run: AgentRunView | null) {
    this.runId = run?.id ?? null;
    this.status = run?.status ?? "idle";
    this.outcome = run?.outcome ?? null;
    this.maxModelCalls = run?.maxModelCalls ?? null;
    this.contextTokens = run?.contextTokens ?? null;
    this.modelSelection = run?.modelSelection ?? null;
    this.startedAt = epochMillis(run?.createdAt);
    this.finishedAt = run?.finishedAt ?? null;
    Object.freeze(this);
  }

  static from(run: AgentRunView | null): CurrentRootMaterial {
    return run ? new CurrentRootMaterial(run) : CurrentRootMaterial.idle;
  }

  get running(): boolean {
    return this.status === "running";
  }
}

export function useStopCurrentRootRun(): (() => boolean) | null {
  const { view } = useAgentDependencies();
  const run = view.useCurrentRootRun();
  const stop = view.useStopAction();
  return run?.actions.cancel.allowed && run.actions.cancel.condition && !run.stopping ? stop : null;
}

export function useRunCancellationPending(runId: string | null): boolean {
  return useAgentDependencies().view.useRunCancellationPending(runId);
}

export function useRunningTools(runId: string | null) {
  const tools = useAgentDependencies().view.useToolCalls();
  // A resumed approval can already have a running item before the next progress event.
  return useMemo(
    () =>
      runId
        ? Object.values(tools).filter((tool) => tool.runId === runId && tool.status === "running")
        : [],
    [runId, tools],
  );
}

export function useCurrentRootMaterial(): CurrentRootMaterial {
  const agentAccess = useAgentDependencies();

  const run = agentAccess.view.useCurrentRootRun();
  return useMemo(() => CurrentRootMaterial.from(run), [run]);
}

export function useActiveRun(runId: string | null): AgentRunView | null {
  return useAgentDependencies().view.useActiveRun(runId);
}

export function useIsCurrentRootRunning(): boolean {
  const agentAccess = useAgentDependencies();

  return agentAccess.view.useCurrentRootRunning();
}

export function useIsRunOpening(): boolean {
  return useAgentDependencies().view.useRunOpening();
}

interface SessionProblemNotice {
  readonly error: AgentProblem;
  readonly runId?: string;
  dismiss(): void;
}

export function useActiveSessionProblem(): SessionProblemNotice | null {
  const agentAccess = useAgentDependencies();
  const displayed = agentAccess.view.useProblem();
  return useMemo(() => {
    if (!displayed) return null;
    return {
      error: displayed.kind === "command" ? displayed.error : runFailureProblem(displayed.outcome),
      ...(displayed.kind === "run" && { runId: displayed.runId }),
      dismiss: () => agentAccess.view.dismissProblem(displayed),
    };
  }, [agentAccess, displayed]);
}

function epochMillis(iso: string | undefined): number | null {
  if (iso === undefined) return null;
  const parsed = Date.parse(iso);
  return Number.isNaN(parsed) ? null : parsed;
}
