import {
  type ActivityType,
  type LossReason,
  type MessagePhase as AgentMessagePhase,
  type ToolCategory,
  type RunStatus as AgentRunStatus,
  type InterruptType as PendingInterruptType,
  type UnresolvedEffectCause,
} from "@/foundation/protocolValues.generated";
export type { AgentMessagePhase, AgentRunStatus };
import { type CapturedToolResult, type RecordedFileChange } from "@flame/component-sdk";
import type { UserInputOrigin } from "@flame/runtime-client/wire";
import { type ContentBlock } from "@/features/agent/public/contentBlock";
type MessageRole = "user" | "assistant" | "system";

export interface PlanStep {
  readonly id: string;
  readonly text: string;
  readonly status: "done" | "active" | "pending";
}

export interface AgentPlan {
  readonly revision: number;
  readonly steps: readonly PlanStep[];
}

export type ToolCallStatus = CapturedToolResult["status"];

export type AgentSafetyClass = NonNullable<CapturedToolResult["safetyClass"]>;

type Mutable<T> = { -readonly [K in keyof T]: T[K] };

export type ToolCall = Mutable<Omit<CapturedToolResult, "changes" | "range">> & {
  title?: string;
  category?: ToolCategory;
  changes?: Mutable<RecordedFileChange>[];
  range?: Mutable<NonNullable<CapturedToolResult["range"]>>;
  readWithoutLines?: "past-end" | "empty-window";
};

export interface Message {
  id: string;
  role: MessageRole;
  phase?: AgentMessagePhase;
  createdAt?: string;
  runId: string | null;
  inputOrigin?: UserInputOrigin;
  blocks: ContentBlock[];
  steer?: {
    runId: string;
    receipt?: "accepted" | "retired";
    /** Only a coherent terminal Session read can prove an absent committed Item. */
    application?: "notApplied";
    delivery?: "pending" | "unknown";
  };
}

export function selectOpeningUserMessage(
  messages: readonly Message[],
  runId: string,
): Message | undefined {
  return messages.find((message) => message.runId === runId && message.inputOrigin === "opening");
}

export interface RunUsage {
  inputTokens: number;
  outputTokens: number;
  cacheReadTokens: number;
  costUsd?: number;
}

export interface AgentProblem {
  message?: string;
  code?: string;
  lossReason?: LossReason;
  activeRun?: { runId: string; status: string };
}

export interface AgentUnresolvedEffect {
  processId: string;
  effectId: string;
  cause: UnresolvedEffectCause;
  reason?: string;
  detail?: string;
  output?: string;
}

export type AgentRunFailureOutcome =
  | {
      type: "timedOut" | "failed";
      error: AgentProblem;
      unresolvedEffects?: AgentUnresolvedEffect[];
    }
  | { type: "lost"; loss: AgentRunLoss; unresolvedEffects?: AgentUnresolvedEffect[] };

interface AgentRunLoss {
  reason: LossReason;
  /** An operator diagnostic, never shown as the explanation. */
  detail?: string;
}

export type AgentRunOutcome =
  | { type: "completed"; unresolvedEffects?: AgentUnresolvedEffect[] }
  | AgentRunFailureOutcome
  | { type: "canceled"; detail?: string; unresolvedEffects?: AgentUnresolvedEffect[] };

export interface AgentRunMetrics {
  steps: number;
  activeDurationMillis: number;
  /** Absent when the Run reported no model usage; never a zero stand-in. */
  usage?: RunUsage;
}

export type AgentRunActivity =
  { type: Exclude<ActivityType, "toolCall"> } | { type: "toolCall"; itemId: string; tool: string };

export interface AgentRunProgress {
  step?: number;
  activity?: AgentRunActivity;
  usage?: RunUsage;
  contextTokens?: number;
}

export interface AgentModelSelection {
  provider: string;
  model: string;
  reasoningEffort?: string;
}

export interface AgentRunView {
  id: string;
  sessionId: string;
  parentRunId: string | null;
  rootRunId: string;
  spawnedByItemId: string | null;
  status: AgentRunStatus;
  activeSegmentId: string | null;
  outcome: AgentRunOutcome | null;
  modelSelection?: AgentModelSelection | null;
  metrics: AgentRunMetrics;
  maxModelCalls?: number;
  progress: Omit<AgentRunProgress, "contextTokens"> | null;
  contextTokens: number | null;
  createdAt: string;
  finishedAt: string | null;
}

export interface PendingInterrupt {
  itemId: string;
  type: PendingInterruptType;
}

interface PendingInterruptGroup {
  runId: string;
  interrupts: PendingInterrupt[];
}

export interface AgentSessionView {
  messages: Message[];
  beforeItems: string | null;
  toolCalls: Record<string, ToolCall>;
  /** Iteration preserves Runtime snapshot and subsequent Run admission order. */
  runsById: ReadonlyMap<string, AgentRunView>;
  assistantTurnByRunId: Record<string, string>;
  pendingInterrupts: PendingInterruptGroup[];
  plan: AgentPlan | null;
  shared: Record<string, unknown>;
}

export const EMPTY_AGENT_SESSION_VIEW: AgentSessionView = {
  messages: [],
  beforeItems: null,
  toolCalls: {},
  runsById: new Map(),
  assistantTurnByRunId: {},
  pendingInterrupts: [],
  plan: null,
  shared: {},
};
