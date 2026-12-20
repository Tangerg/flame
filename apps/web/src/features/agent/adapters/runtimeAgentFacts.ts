import {
  type Interrupt,
  type Item,
  type ProblemData,
  type RunEvent,
  type RunMetrics,
  type Outcome,
  type RunProgress,
  type RunRef,
  type Usage,
} from "@flame/runtime-client";
import {
  type AgentEventEnvelope,
  type AgentItem,
  type AgentRunFact,
} from "@/features/agent/public/events";
import {
  type AgentProblem,
  type AgentRunMetrics,
  type AgentRunOutcome,
  type AgentRunProgress,
  type RunUsage,
} from "@/features/agent/public/sessionView";
import { runtimePlan } from "@/features/agent/adapters/runtimePlan";
function runtimeUsage(usage: Usage): RunUsage {
  return {
    inputTokens: usage.inputTokens ?? 0,
    outputTokens: usage.outputTokens ?? 0,
    cacheReadTokens: usage.cacheReadTokens ?? 0,
    ...(usage.costUsd !== undefined ? { costUsd: usage.costUsd } : {}),
  };
}

function runtimeRunMetrics(metrics: RunMetrics): AgentRunMetrics {
  return {
    steps: metrics.steps,
    activeDurationMillis: metrics.activeDurationMillis,
    ...(metrics.usage ? { usage: runtimeUsage(metrics.usage) } : {}),
  };
}

export function runtimeProblem(problem: ProblemData): AgentProblem {
  return {
    code: problem.type,
    ...(problem.detail ? { message: problem.detail } : {}),
    ...(problem.type === "session_has_active_run" ? { activeRun: { ...problem.activeRun } } : {}),
  };
}

function runtimeRunOutcome(outcome: Outcome): AgentRunOutcome {
  const evidence = outcome.unresolved.length ? { unresolvedEffects: outcome.unresolved } : {};
  switch (outcome.kind) {
    case "completed":
      return { type: "completed", ...evidence };
    case "timedOut":
    case "failed":
      return {
        type: outcome.kind,
        error: { code: outcome.problem.code, message: outcome.problem.message },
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

export function runtimeRunFact(run: RunRef): AgentRunFact {
  const child = run.spawnedByItemId !== undefined;

  return {
    id: run.id,
    sessionId: run.sessionId,
    parentRunId: child ? run.parentRunId! : null,
    rootRunId: child ? run.rootRunId! : run.id,
    spawnedByItemId: run.spawnedByItemId ?? null,
    status: run.status,
    activeSegmentId: run.activeSegmentId ?? null,
    outcome: run.outcome ? runtimeRunOutcome(run.outcome) : null,
    modelSelection: {
      provider: run.provider,
      model: run.model,
      ...(run.reasoningEffort !== undefined ? { reasoningEffort: run.reasoningEffort } : {}),
    },
    metrics: runtimeRunMetrics(run.metrics),
    maxModelCalls: run.maxModelCalls,
    ...(run.contextTokens !== undefined && run.contextTokens > 0
      ? { contextTokens: run.contextTokens }
      : {}),
    createdAt: run.createdAt,
    finishedAt: run.finishedAt ?? null,
  };
}

export function runtimeItem(item: Item): AgentItem {
  if (item.type !== "toolCall") return item;
  const { error, ...record } = item;
  return {
    ...record,
    ...(error && { error: runtimeProblem(error) }),
  };
}

function runtimeProgress(progress: RunProgress): AgentRunProgress {
  return {
    ...(progress.step !== undefined ? { step: progress.step } : {}),
    ...(progress.activity !== undefined ? { activity: progress.activity } : {}),
    ...(progress.usage ? { usage: runtimeUsage(progress.usage) } : {}),
    ...(progress.contextTokens !== undefined ? { contextTokens: progress.contextTokens } : {}),
  };
}

function runtimeFinishedInterrupts(run: RunRef, interrupts: Interrupt[]): Interrupt[] {
  if (interrupts.length > 0 && run.status !== "waiting") {
    throw new Error(
      `agent.adapter.segment.interruptsWithoutWaiting:run=${run.id};status=${run.status}`,
    );
  }
  for (const interrupt of interrupts) {
    if (interrupt.runId !== run.id) {
      throw new Error(
        `agent.adapter.segment.foreignInterrupt:run=${run.id};interruptRun=${interrupt.runId};item=${interrupt.itemId}`,
      );
    }
  }
  return interrupts;
}

export function runtimeAgentEvent(envelope: RunEvent): AgentEventEnvelope {
  const event = envelope.event;
  const mapped = (() => {
    switch (event.type) {
      case "segment.started":
        return { type: event.type, run: runtimeRunFact(event.run) } as const;
      case "segment.progress":
        return { type: event.type, progress: runtimeProgress(event.progress) } as const;
      case "segment.finished":
        return {
          type: event.type,
          run: runtimeRunFact(event.run),
          interrupts: runtimeFinishedInterrupts(event.run, event.interrupts ?? []),
        } as const;
      case "item.started":
      case "item.completed":
        return { type: event.type, item: runtimeItem(event.item) } as const;
      case "item.delta":
        return event;
      case "plan.updated":
        return { type: event.type, plan: runtimePlan(event.plan) } as const;
    }
  })();
  return { ...envelope, event: mapped };
}
