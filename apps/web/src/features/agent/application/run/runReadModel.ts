import { useAgentDependencies } from "@/features/agent/application/agentContext";
import { useCallback, useMemo, useSyncExternalStore } from "react";
import type {
  AgentModelSelection,
  AgentRunOutcome,
  AgentRunView,
} from "@/features/agent/public/sessionView";

import { cancelSessionRun } from "./runCommands";
import type { DisplayedSessionProblem } from "@/features/agent/application/view/problemPresentation";
export class CurrentRootMaterial {
  static readonly idle = new CurrentRootMaterial(null);

  readonly runId: string | null;
  readonly ordinal: string | null;
  readonly status: AgentRunView["status"] | "idle";
  readonly outcome: AgentRunOutcome | null;
  /** It summarizes the Session and takes no message in. */
  readonly compacts: boolean;
  readonly contextTokens: number | null;
  readonly modelSelection: AgentModelSelection | null;
  readonly startedAt: number | null;
  readonly finishedAt: string | null;

  private constructor(run: AgentRunView | null) {
    this.runId = run?.id ?? null;
    this.ordinal = run?.ordinal ?? null;
    this.status = run?.status ?? "idle";
    this.outcome = run?.outcome ?? null;
    this.compacts = Boolean(run?.compaction);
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
  const agentAccess = useAgentDependencies();
  const run = agentAccess.view.useCurrentRootRun();
  const target = run?.actions.cancel.condition ? run : null;
  const stop = useCallback(
    () =>
      target !== null &&
      cancelSessionRun(agentAccess, { sessionId: target.sessionId, runId: target.id }),
    [agentAccess, target],
  );
  return target && stop;
}

function useStopRequested(runId: string | null): boolean {
  const { stops } = useAgentDependencies();
  return useSyncExternalStore(stops.subscribe, () => runId !== null && stops.isRequested(runId));
}

export function useRunCancellationPending(runId: string | null): boolean {
  const run = useActiveRun(runId);
  const requested = useStopRequested(runId);
  return run !== null && run.status !== "finished" && (run.stopping || requested);
}

/** The turn is asked to stop, and the Runtime has not said that it knows. */
export function useStopHeld(): boolean {
  const run = useAgentDependencies().view.useCurrentRootRun();
  const requested = useStopRequested(run?.id ?? null);
  return run !== null && run.status !== "finished" && !run.stopping && requested;
}

export function useCurrentRootMaterial(): CurrentRootMaterial {
  const agentAccess = useAgentDependencies();

  const run = agentAccess.view.useCurrentRootRun();
  return useMemo(() => CurrentRootMaterial.from(run), [run]);
}

export function useActiveRun(runId: string | null): AgentRunView | null {
  return useAgentDependencies().view.useActiveRun(runId);
}

/**
 * What is written now joins the turn under way, or the one that the last message starts. A turn
 * that stops leaves its place to the next.
 */
export function useTurnTakesSupplements(): boolean {
  const { state, view } = useAgentDependencies();
  const runId = view.useSupplementedRunId();
  const stopRequested = useStopRequested(runId);
  const runOpening = view.useRunOpening();
  const sessionId = state.useActiveSessionId();
  const draftOpening = state.useDraftOpening();
  return runOpening || (draftOpening && !sessionId) || (runId !== null && !stopRequested);
}

export function useIsRunOpening(): boolean {
  return useAgentDependencies().view.useRunOpening();
}

interface SessionProblemNotice {
  readonly problem: DisplayedSessionProblem;
  dismiss(): void;
}

export function useActiveSessionProblem(): SessionProblemNotice | null {
  const agentAccess = useAgentDependencies();
  const problem = agentAccess.view.useProblem();
  return useMemo(
    () => problem && { problem, dismiss: () => agentAccess.view.dismissProblem(problem) },
    [agentAccess, problem],
  );
}

function epochMillis(iso: string | undefined): number | null {
  if (iso === undefined) return null;
  const parsed = Date.parse(iso);
  return Number.isNaN(parsed) ? null : parsed;
}
