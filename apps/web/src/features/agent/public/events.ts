import type { Interrupt, Item, ItemDelta, ToolInvocation } from "@flame/runtime-client";
import type { CapturedToolSource } from "@flame/component-sdk";
import {
  type AgentProblem,
  type AgentRunMetrics,
  type AgentModelSelection,
  type AgentRunOutcome,
  type AgentRunProgress,
  type AgentRunStatus,
  type AgentPlan,
} from "@/features/agent/public/sessionView";

export type AgentToolInvocation = Omit<ToolInvocation, "source"> & {
  source?: CapturedToolSource;
};

export type AgentItem =
  | Exclude<Item, { type: "toolCall" }>
  | (Omit<Extract<Item, { type: "toolCall" }>, "tool" | "error"> & {
      tool: AgentToolInvocation;
      error?: AgentProblem;
    });

export interface AgentRunFact {
  id: string;
  sessionId: string;
  parentRunId: string | null;
  rootRunId: string;
  spawnedByItemId: string | null;
  status: AgentRunStatus;
  activeSegmentId: string | null;
  outcome: AgentRunOutcome | null;
  modelSelection: AgentModelSelection;
  metrics: AgentRunMetrics;
  maxModelCalls?: number;
  contextTokens?: number;
  createdAt: string;
  finishedAt: string | null;
}

export type AgentInterrupt =
  | {
      type: "approval";
      itemId: string;
      runId: string;
      payload: {
        reason?: string;
        rememberable?: boolean;
        tool: AgentToolInvocation;
      };
    }
  | Extract<Interrupt, { type: "question" }>;

export interface AgentPendingInterruptSet {
  createdAt: string;
  interrupts: AgentInterrupt[];
  rootRunId: string;
  sessionId: string;
}

type AgentStreamEvent =
  | { type: "segment.started"; run: AgentRunFact }
  | { type: "segment.progress"; progress: AgentRunProgress }
  | { type: "segment.finished"; interrupts: AgentInterrupt[]; run: AgentRunFact }
  | { type: "item.started"; item: AgentItem }
  | { type: "item.delta"; delta: ItemDelta; itemId: string }
  | { type: "item.completed"; item: AgentItem }
  | { type: "plan.updated"; plan: AgentPlan };

export interface AgentEventEnvelope {
  event: AgentStreamEvent;
  eventId: string;
  runId: string;
  segmentId: string;
  timestamp: string;
}

export type AgentCancelResult =
  { type: "root"; run: AgentRunFact } | { type: "child"; rootRun: AgentRunFact; run: AgentRunFact };
