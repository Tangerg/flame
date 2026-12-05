import {
  type CancelRunResponse,
  type Interrupt,
  type Item,
  type PendingInterruptSet,
  type ProblemData,
  type RunEvent,
  type RunMetrics,
  type RunOutcome,
  type RunProgress,
  type RunRef,
  type ToolInvocation,
  type Usage,
} from "@flame/runtime-client";
import { type RecordedToolSource } from "@flame/runtime-client/wire";
import {
  type AgentCancelResult,
  type AgentEventEnvelope,
  type AgentInterrupt,
  type AgentItem,
  type AgentPendingInterruptSet,
  type AgentRunFact,
  type AgentToolInvocation,
} from "@/features/agent/public/events";
import {
  type AgentProblem,
  type AgentRunMetrics,
  type AgentRunOutcome,
  type AgentRunProgress,
  type RunUsage,
} from "@/features/agent/public/sessionView";
import { runtimePlanUpdate } from "@/features/agent/adapters/runtimePlan";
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

function runtimeRunOutcome(outcome: RunOutcome): AgentRunOutcome {
  const evidence = outcome.unresolvedEffects?.length
    ? { unresolvedEffects: outcome.unresolvedEffects.map((effect) => ({ ...effect })) }
    : {};
  switch (outcome.type) {
    case "completed":
      return { type: "completed", ...evidence };
    case "timedOut":
    case "failed":
      return { type: outcome.type, error: runtimeProblem(outcome.error), ...evidence };
    case "lost":
      return {
        type: outcome.type,
        loss: {
          reason: outcome.loss.reason,
          ...(outcome.loss.detail !== undefined ? { detail: outcome.loss.detail } : {}),
        },
        ...evidence,
      };
    case "canceled":
      return {
        type: outcome.type,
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

function capturedToolSource({
  ref,
  modelName,
}: RecordedToolSource): NonNullable<AgentToolInvocation["source"]> {
  if (ref.type === "builtIn") return { modelName, ref: { type: ref.type, name: ref.name } };
  const origin = ref.server.origin;
  return {
    modelName,
    ref: {
      type: ref.type,
      name: ref.name,
      serverName: ref.server.name,
      ...(origin.type === "installation" ? { installationId: origin.installationId } : {}),
    },
  };
}

function runtimeTool({ source, arguments: args, ...tool }: ToolInvocation): AgentToolInvocation {
  return { ...tool, arguments: { ...args }, ...(source && { source: capturedToolSource(source) }) };
}

export function runtimeItem(item: Item): AgentItem {
  if (item.type !== "toolCall") return item;
  const { tool, error, ...record } = item;
  return {
    ...record,
    tool: runtimeTool(tool),
    ...(error && { error: runtimeProblem(error) }),
  };
}

function runtimeInterrupt(interrupt: Interrupt): AgentInterrupt {
  switch (interrupt.type) {
    case "approval":
      return {
        type: "approval",
        itemId: interrupt.itemId,
        runId: interrupt.runId,
        payload: {
          ...(interrupt.payload.reason !== undefined ? { reason: interrupt.payload.reason } : {}),
          ...(interrupt.payload.rememberable !== undefined
            ? { rememberable: interrupt.payload.rememberable }
            : {}),
          tool: runtimeTool(interrupt.payload.tool),
        },
      };
    case "question":
      return interrupt;
  }
}

export function runtimePendingInterruptSet(set: PendingInterruptSet): AgentPendingInterruptSet {
  return { ...set, interrupts: set.interrupts.map(runtimeInterrupt) };
}

function runtimeProgress(progress: RunProgress): AgentRunProgress {
  return {
    ...(progress.step !== undefined ? { step: progress.step } : {}),
    ...(progress.activity !== undefined ? { activity: progress.activity } : {}),
    ...(progress.usage ? { usage: runtimeUsage(progress.usage) } : {}),
    ...(progress.contextTokens !== undefined ? { contextTokens: progress.contextTokens } : {}),
  };
}

function runtimeFinishedInterrupts(run: RunRef, interrupts: Interrupt[]): AgentInterrupt[] {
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
  return interrupts.map(runtimeInterrupt);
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
        return { type: event.type, plan: runtimePlanUpdate(event.plan) } as const;
    }
  })();
  return { ...envelope, event: mapped };
}

export function runtimeCancelResult(response: CancelRunResponse): AgentCancelResult {
  return response.type === "root"
    ? { type: "root", run: runtimeRunFact(response.run) }
    : {
        type: "child",
        run: runtimeRunFact(response.run),
        rootRun: runtimeRunFact(response.rootRun),
      };
}
