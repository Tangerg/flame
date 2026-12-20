import type { Outcome, Run, RunDetail } from "@flame/runtime-client";
import type { AgentRunOutcome, AgentRunView } from "@/features/agent/public/sessionView";

function runtimeRunOutcome(outcome: Outcome): AgentRunOutcome {
  const evidence = outcome.unresolved.length ? { unresolvedEffects: outcome.unresolved } : {};
  switch (outcome.kind) {
    case "completed":
      return { type: "completed", ...evidence };
    case "timedOut":
    case "failed":
      return {
        type: outcome.kind,
        error: outcome.problem,
        ...evidence,
      };
    case "lost":
      return {
        type: outcome.kind,
        loss: {
          reason: outcome.lossReason,
          ...(outcome.detail !== undefined ? { detail: outcome.detail } : {}),
        },
        ...evidence,
      };
    case "canceled":
      return {
        type: outcome.kind,
        ...evidence,
        ...(outcome.detail !== undefined ? { detail: outcome.detail } : {}),
      };
  }
}

export function runtimeRun(run: Run, detail?: RunDetail): AgentRunView {
  const tokens = detail?.contextTokens && Number(detail.contextTokens);
  return {
    id: run.id,
    sessionId: run.sessionId,
    parentRunId: run.parentRunId ?? null,
    rootRunId: run.rootRunId,
    spawnedByItemId: run.spawnedByItemId ?? null,
    status: run.status,
    stopping: run.stopping,
    recovering: run.recovering,
    actions: run.actions,
    outcome: run.outcome ? runtimeRunOutcome(run.outcome) : null,
    modelSelection: run.model,
    maxModelCalls: detail?.options.maxModelCalls,
    contextTokens: typeof tokens === "number" && Number.isSafeInteger(tokens) ? tokens : null,
    createdAt: run.createdAt,
    finishedAt: run.finishedAt ?? null,
  };
}
