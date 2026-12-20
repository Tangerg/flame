import type {
  SetApprovalModeRequest,
  SetPlanModeRequest,
  EffectiveMode,
  Policy,
  ForkWorktreeConfirmation,
  InputBlock,
  PendingInterruptSet,
  RollbackSessionResponse,
  SessionForkPreview,
  InputRecord,
  TaskWorktree,
  UsageBucket,
} from "@flame/runtime-client/wire";
import { type RestoreType } from "@/foundation/protocolValues.generated";
export type { RestoreType };
import { type AgentItem, type AgentRunFact } from "@/features/agent/public/events";
import { type AgentRunStartOptions } from "@/features/agent/public/runOptions";
import { type InterruptResumeInput } from "@/features/agent/domain/hitl";
import { type AgentPlan } from "@/features/agent/public/sessionView";
import { type AgentOpeningAcceptance } from "@/features/agent/application/input/inputSubmission";
import { type AgentSessionSummary } from "@/features/agent/application/session/sessionQueries";
export type AgentSteerInput = { runId: string; userItemId: string; input: InputBlock[] };

export interface AgentHistoryPage {
  items: AgentItem[];
  runs: readonly AgentRunFact[];
  beforeItems?: string;
}

export interface AgentSessionSnapshot extends AgentHistoryPage {
  historyId: string;
  pendingInterruptSets: PendingInterruptSet[];
  plan?: AgentPlan;
  inputs?: InputRecord[];
}

interface SessionRollbackBasis {
  expectedLastRootRunId: string;
  expectedWorkspaceId?: string;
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

export type AgentSessionUsage = UsageBucket;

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

export type AgentSessionCreation =
  | { type: "confirmed"; sessionId: string }
  | { type: "unconfirmed"; idempotencyKey: string; retry(): Promise<AgentSessionCreation> };

export interface AgentRuntimeGateway {
  createSession(input: { cwd: string; projectId?: string }): Promise<AgentSessionCreation>;
  loadSessionSummary(sessionId: string, signal?: AbortSignal): Promise<AgentSessionSummary | null>;
  loadProjectWorkspace(projectId: string): Promise<string | undefined>;
  deleteSession(
    target: Pick<AgentSessionSummary, "id" | "version" | "historyId" | "lastRootId">,
  ): Promise<void>;
  setFavorite(input: { sessionId: string; favorite: boolean }): Promise<void>;
  updateSession(input: {
    sessionId: string;
    version: string;
    title?: string;
    cwd?: string;
    projectId?: string | null;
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
  prepareSteer(
    sessionId: string,
    historyId: string,
    rootRunId: string,
    input: InputBlock[],
  ): Promise<() => AgentSteerSubmission>;
  isInputReceiptUnknown(error: unknown): boolean;
  isRunGone(error: unknown): boolean;
  isReplayLost(error: unknown): boolean;
  setApprovalMode(request: SetApprovalModeRequest): Promise<Policy>;
  setPlanMode(request: SetPlanModeRequest): Promise<EffectiveMode>;
  forgetApprovalRule(id: string, version: string): Promise<void>;
}
