import type { ContentBlock as AgentMessagePart } from "@flame/runtime-client";
import type { UserInputOrigin } from "@flame/runtime-client/wire";
import type { CapturedToolSource } from "@flame/component-sdk";
import { type ResultShape } from "@/foundation/protocolValues.generated";
import { type ItemStatus as AgentItemStatus } from "@/foundation/protocolValues.generated";
export type { AgentItemStatus };
import { type ApprovalDecision } from "@/features/agent/domain/hitl";
import {
  type AgentProblem,
  type AgentRunMetrics,
  type AgentModelSelection,
  type AgentRunOutcome,
  type AgentRunProgress,
  type AgentRunStatus,
  type AgentSafetyClass,
  type AgentMessagePhase,
  type AgentPlan,
  type ToolCategory,
} from "@/features/agent/public/sessionView";
export type { AgentMessagePart };

interface AgentQuestionOption {
  label: string;
  description?: string;
  preview?: string;
}

type AgentQuestionField =
  | { type: "text"; header?: string; prompt: string }
  | {
      type: "choice";
      allowCustom?: boolean;
      header?: string;
      multiple?: boolean;
      options: AgentQuestionOption[];
      prompt: string;
    };

export interface AgentQuestion {
  fields: AgentQuestionField[];
  answers?: string[][];
}

export interface AgentToolInvocation {
  source?: CapturedToolSource;
  argumentsText?: string;
  name: string;
  category?: ToolCategory;
  resultShape?: ResultShape;
  arguments: Record<string, unknown>;
  result?: unknown;
}

export type AgentItem =
  | {
      type: "userMessage";
      inputOrigin: UserInputOrigin;
      content: AgentMessagePart[];
      createdAt: string;
      id: string;
      runId: string;
      status: "completed";
    }
  | {
      type: "agentMessage";
      content?: AgentMessagePart[];
      createdAt: string;
      id: string;
      phase?: AgentMessagePhase;
      runId: string;
      status: AgentItemStatus;
    }
  | {
      type: "reasoning";
      createdAt: string;
      id: string;
      redacted?: boolean;
      runId: string;
      status: AgentItemStatus;
      text?: string;
    }
  | {
      type: "question";
      createdAt: string;
      id: string;
      question: AgentQuestion;
      runId: string;
      status: "completed";
    }
  | {
      type: "toolCall";
      approvalDecision?: ApprovalDecision;
      durationMillis?: number;
      error?: AgentProblem;
      finishedAt?: string;
      id: string;
      runId: string;
      safetyClass?: AgentSafetyClass;
      startedAt: string;
      status: AgentItemStatus;
      tool: AgentToolInvocation;
    }
  | {
      type: "compaction";
      createdAt: string;
      droppedMessages?: number;
      id: string;
      runId: string;
      status: "completed";
      summary: string;
    };

export type AgentItemDelta =
  | { type: "content"; text: string }
  | { type: "reasoning"; text: string }
  | { type: "toolArguments"; argumentsTextDelta: string }
  | { type: "toolOutput"; text: string };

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
  | {
      type: "question";
      itemId: string;
      runId: string;
      payload: { question: AgentQuestion };
    };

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
  | { type: "item.delta"; delta: AgentItemDelta; itemId: string }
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
