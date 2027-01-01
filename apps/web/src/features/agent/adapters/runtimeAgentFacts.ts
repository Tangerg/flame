import type { Outcome, Run } from "@flame/runtime-client";
import type { AgentRunOutcome, AgentRunView } from "@/features/agent/public/sessionView";

function runtimeRunOutcome(outcome: Outcome): AgentRunOutcome {
  switch (outcome.kind) {
    case "completed":
    case "timedOut":
      return { type: outcome.kind };
    case "failed":
      return { type: outcome.kind, error: outcome.problem };
    case "lost":
      return {
        type: outcome.kind,
        loss: {
          reason: outcome.lossReason,
          ...(outcome.detail !== undefined ? { detail: outcome.detail } : {}),
        },
      };
    case "canceled":
      return {
        type: outcome.kind,
        ...(outcome.detail !== undefined ? { detail: outcome.detail } : {}),
      };
  }
}

export function runtimeRun(run: Run): AgentRunView {
  const tokens = run.contextTokens && Number(run.contextTokens);
  return {
    id: run.id,
    ordinal: run.ordinal,
    sessionId: run.sessionId,
    parentRunId: run.parentRunId ?? null,
    rootRunId: run.rootRunId,
    spawnedByItemId: run.spawnedByItemId ?? null,
    compaction: run.compaction ?? null,
    status: run.status,
    stopping: run.stopping,
    recovering: run.recovering,
    actions: run.actions,
    outcome: run.outcome ? runtimeRunOutcome(run.outcome) : null,
    modelSelection: run.model,
    contextTokens: typeof tokens === "number" && Number.isSafeInteger(tokens) ? tokens : null,
    createdAt: run.createdAt,
    finishedAt: run.finishedAt ?? null,
    // It grows with every segment, and a Run that is still at work has no use for it.
    activeMs: run.status === "finished" ? Number(run.activeMs) : null,
  };
}
