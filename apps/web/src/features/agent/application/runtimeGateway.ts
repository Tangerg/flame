import type {
  ApprovalMode,
  ApprovalModeResult,
  ForkWorktreeConfirmation,
  InputBlock,
  PendingInterruptSet,
  RollbackSessionResponse,
  SessionForkPreview,
  SteerInput,
  TaskWorktree,
} from "@flame/runtime-client/wire";
import { type ApprovalRuleDecision, type RestoreType } from "@/foundation/protocolValues.generated";
export type { RestoreType };
import {
  type AgentItem,
  type AgentRunFact,
} from "@/features/agent/public/events";
import { type AgentRunStartOptions } from "@/features/agent/public/runOptions";
import { type InterruptResumeInput } from "@/features/agent/domain/hitl";
import { type AgentPlan } from "@/features/agent/public/sessionView";
import { type AgentOpeningAcceptance } from "@/features/agent/application/input/inputSubmission";
import { type AgentSessionSummary } from "@/features/agent/application/session/sessionQueries";
export type AgentSteerInput = Pick<SteerInput, "runId" | "userItemId" | "input">;

export interface AgentHistoryPage {
  items: AgentItem[];
  runs: readonly AgentRunFact[];
  beforeItems?: string;
}

export interface AgentSessionSnapshot extends AgentHistoryPage {
  pendingInterruptSets: PendingInterruptSet[];
  plan?: AgentPlan;
  unappliedSteerInputs?: AgentSteerInput[];
}

interface SessionRollbackBasis {
  expectedLastRootRunId: string;
  expectedWorkspacePath: string;
}

export interface AgentSessionMaterialRead {
  snapshot: AgentSessionSnapshot;
  rollbackBasis: SessionRollbackBasis;
  projectAssociatedSharedMaterial(shared: Record<string, unknown>): Record<string, unknown>;
  acknowledgeRecoveredCommands?: () => void;
  retiredSteers?: AgentSteerInput[];
  unresolvedSteers?: AgentUnresolvedSteer[];
  unresolvedOpenings?: AgentOpeningCommand[];
}

export interface AgentOpeningRecovery extends AgentOpeningAcceptance {
  releaseObservation?(): Promise<void>;
}

export type AgentOpeningCommand = (
  | {
      operation: "start";
      input: InputBlock[];
      options: AgentRunStartOptions;
      generation?: Record<string, unknown>;
    }
  | { operation: "resume"; runId: string; input?: InputBlock[]; responses: InterruptResumeInput[] }
) & {
  idempotencyKey: string;
  receipt: "notRecorded" | "unknown";
  retry(): Promise<AgentOpeningRecovery>;
};

export interface AgentSessionUsage {
  inputTokens?: number;
  outputTokens?: number;
  cacheReadTokens?: number;
  cacheWriteTokens?: number;
  reasoningTokens?: number;
  costUsd?: number;
}

export interface AgentSteerSubmission extends Promise<{
  type: "accepted" | "retired";
  userItemId: string;
}> {
  readonly idempotencyKey: string;
  retry(): AgentSteerSubmission;
}

export interface AgentUnresolvedSteer {
  idempotencyKey: string;
  runId: string;
  input: InputBlock[];
  retry(): AgentSteerSubmission;
}

export type AgentSessionProjectChange = { type: "set"; projectId: string } | { type: "clear" };

export type AgentSessionCreation =
  | { type: "confirmed"; sessionId: string }
  | { type: "unconfirmed"; idempotencyKey: string; retry(): Promise<AgentSessionCreation> };

export interface AgentRuntimeGateway {
  createSession(input: { cwd: string; projectId?: string }): Promise<AgentSessionCreation>;
  loadSessionSummary(sessionId: string, signal?: AbortSignal): Promise<AgentSessionSummary | null>;
  loadProjectWorkspace(projectId: string): Promise<string | undefined>;
  deleteSession(sessionId: string): Promise<void>;
  updateSession(input: {
    sessionId: string;
    expectedRevision: number;
    title?: string;
    favorite?: boolean;
    cwd?: string;
    project?: AgentSessionProjectChange;
  }): Promise<AgentSessionSummary>;
  previewSessionFork(sessionId: string, signal?: AbortSignal): Promise<SessionForkPreview>;
  listAvailableTaskWorktrees(cwd: string, signal?: AbortSignal): Promise<TaskWorktree[]>;
  forkSession(input: {
    sessionId: string;
    fromRunId?: string;
    expectedWorkspacePath?: string;
    worktree?: ForkWorktreeConfirmation;
  }): Promise<string>;
  loadSessionSnapshot(
    sessionId: string,
    signal?: AbortSignal,
  ): Promise<AgentSessionMaterialRead | null>;
  loadSessionHistoryPage(
    sessionId: string,
    beforeItems: string,
    signal?: AbortSignal,
  ): Promise<AgentHistoryPage>;
  loadOpeningItemId(runId: string, signal?: AbortSignal): Promise<string | undefined>;
  loadRollbackBoundary(sessionId: string, runId: string): Promise<{ toRunId?: string } | null>;
  loadSessionUsage(sessionId: string, signal?: AbortSignal): Promise<AgentSessionUsage>;
  rollbackSession(
    input: SessionRollbackBasis & {
      sessionId: string;
      toRunId?: string;
      restoreType?: RestoreType;
    },
  ): Promise<Pick<RollbackSessionResponse, "droppedRuns">>;
  steerRun(runId: string, segmentId: string, input: InputBlock[]): AgentSteerSubmission;
  isInputReceiptUnknown(error: unknown): boolean;
  isRunGone(error: unknown): boolean;
  isReplayLost(error: unknown): boolean;
  setApprovalMode(mode: ApprovalMode): Promise<ApprovalModeResult>;
  setPlanMode(sessionId: string, enabled: boolean): Promise<void>;
  forgetApprovalRule(id: string, expectedDecision: ApprovalRuleDecision): Promise<void>;
}
