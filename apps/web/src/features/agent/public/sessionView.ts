import type {
  LossReason,
  MessagePhase as AgentMessagePhase,
  ToolCategory,
  RunStatus as AgentRunStatus,
} from "@/foundation/protocolValues.generated";
import type { CapturedToolResult, RecordedFileChange } from "@flame/component-sdk";
import type {
  Action,
  Session,
  Item,
  Request,
  Effect,
  RunActions,
  RunCompaction,
  Plan,
  DeliveryOrigin,
} from "@flame/runtime-client/wire";
import type { ContentBlock, MediaPart } from "./contentBlock";
import type { LiveText } from "@/lib/liveText";

export type { AgentMessagePhase, AgentRunStatus };

type MessageRole = "user" | "assistant" | "system";

export type { PlanStep } from "@flame/runtime-client/wire";
export type AgentPlan = Pick<Plan, "version" | "steps">;

export type ToolCallStatus = CapturedToolResult["status"];

type Mutable<T> = { -readonly [K in keyof T]: T[K] };

/** Session projection for the activity row and its result inspector. */
export type ToolCall = Mutable<Omit<CapturedToolResult, "changes" | "range">> & {
  /** Why it has no result, from the person who denied it or the Runtime that lost it. */
  reason?: string;
  title?: string;
  /** When it began to run. The wait for a decision on it came before. */
  startedAt?: number;
  /** What it has put out so far, while it runs. */
  output?: LiveText;
  category?: ToolCategory;
  changes?: Mutable<RecordedFileChange>[];
  range?: Mutable<NonNullable<CapturedToolResult["range"]>>;
  replacements?: number;
  readWithoutLines?: "past-end" | "empty-window";
  /** The pictures and files that it returned. */
  attachments?: MediaPart[];
};

export interface Message {
  evidence?: Pick<Item, "id" | "historyId" | "evidenceDigest">;
  id: string;
  /** Sent from this window. The row drawn for it outlives the id the Runtime gives it later. */
  localId?: string;
  role: MessageRole;
  phase?: AgentMessagePhase;
  createdAt?: string;
  /** When the last of what it holds was finished. */
  finishedAt?: number;
  runId: string | null;
  inputOrigin?: DeliveryOrigin;
  blocks: ContentBlock[];
  steer?: {
    runId: string;
    receipt?: "accepted" | "retired";
    application?: "notApplied" | "applied";
    reason?: string;
    delivery?: "pending" | "unknown";
  };
}

export function messageRowKey({ id, localId }: Pick<Message, "id" | "localId">): string {
  return localId ?? id;
}

export function selectOpeningUserMessage(
  messages: readonly Message[],
  runId: string,
): Message | undefined {
  return messages.find((message) => message.runId === runId && message.inputOrigin === "opening");
}

export interface AgentProblem {
  code?: string;
  /** What the code alone does not say, in English. */
  message?: string;
  retryAfterMs?: number;
}

export type AgentRunFailureOutcome =
  | { type: "timedOut" }
  | { type: "failed"; error: AgentProblem }
  | { type: "lost"; loss: AgentRunLoss };

interface AgentRunLoss {
  reason: LossReason;
  /** An operator diagnostic, never shown as the explanation. */
  detail?: string;
}

export type AgentRunOutcome =
  { type: "completed" } | AgentRunFailureOutcome | { type: "canceled"; detail?: string };

export interface AgentModelSelection {
  provider: string;
  model: string;
  reasoningEffort?: string;
}

export interface AgentRunView {
  id: string;
  ordinal: string;
  sessionId: string;
  parentRunId: string | null;
  rootRunId: string;
  spawnedByItemId: string | null;
  /** Set if it only summarizes its Session, which the user asked for. */
  compaction: RunCompaction | null;
  status: AgentRunStatus;
  actions: RunActions;
  stopping: boolean;
  recovering: boolean;
  outcome: AgentRunOutcome | null;
  modelSelection?: AgentModelSelection | null;
  createdAt: string;
  finishedAt: string | null;
  /** How long a finished Run worked, without the time it waited for an answer. */
  activeMs: number | null;
}

export type ObservedSession = Pick<
  Session,
  "id" | "historyId" | "version" | "workspaceId" | "projectId" | "isolated"
>;

export interface AgentSessionView {
  session: ObservedSession | null;
  currentRootId: string | null;
  annotationCount: string;
  messages: Message[];
  beforeItems: string | null;
  toolCalls: Record<string, ToolCall>;
  /** Iteration preserves Runtime snapshot and subsequent Run admission order. */
  runsById: ReadonlyMap<string, AgentRunView>;
  assistantTurnByRunId: Record<string, string>;
  /** What waits for an answer. All of it is answered together. */
  requests: readonly Request[];
  start: Action | null;
  /** Actions with an unknown result that the owner has not acknowledged. */
  unresolved: readonly Effect[];
  plan: AgentPlan | null;
  shared: Record<string, unknown>;
}

export const EMPTY_AGENT_SESSION_VIEW: AgentSessionView = {
  session: null,
  currentRootId: null,
  annotationCount: "0",
  messages: [],
  beforeItems: null,
  toolCalls: {},
  runsById: new Map(),
  assistantTurnByRunId: {},
  requests: [],
  start: null,
  unresolved: [],
  plan: null,
  shared: {},
};
