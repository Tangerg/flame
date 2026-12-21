import type { DraftPart } from "@/features/agent/public/contentBlock";
import type {
  SessionView,
  SessionModel,
  SetApprovalModeRequest,
  SetPlanModeRequest,
  EffectiveMode,
  Policy,
  HistoryPreview,
  InputBlock,
  Action,
  AnswerSet,
  Answer,
  Item,
  Delivery,
  PreviewRequest,
  ApprovalPreview,
  RunOptions,
  InputRecord,
  UsageBucket,
} from "@flame/runtime-client/wire";
import { type RollbackScope } from "@/foundation/protocolValues.generated";
export type { RollbackScope };
import type { AgentRunView } from "@/features/agent/public/sessionView";
import { type AgentPlan } from "@/features/agent/public/sessionView";
import { type AgentOpeningAcceptance } from "@/features/agent/application/input/inputSubmission";
import { type AgentSessionSummary } from "@/features/agent/application/session/sessionQueries";
export type AgentSteerInput = { runId: string; userItemId: string; input: DraftPart[] };

export interface AgentHistoryPage {
  items: Item[];
  runs: readonly AgentRunView[];
  media: ReadonlyMap<string, Exclude<DraftPart, { kind: "text" }>>;
  beforeItems?: string;
}

export interface AgentSessionSnapshot extends AgentHistoryPage {
  historyId: string;
  openSet: AnswerSet | null;
  start: Action;
  plan?: AgentPlan;
  inputs?: InputRecord[];
}

export interface AgentSessionMaterialRead {
  cursor: string;
  snapshot: AgentSessionSnapshot;
  projectAssociatedSharedMaterial(shared: Record<string, unknown>): Record<string, unknown>;
  acknowledgeRecoveredCommands?: () => void;
  retiredSteers?: AgentSteerInput[];
  unresolvedSteers?: AgentUnresolvedSteer[];
  unresolvedOpenings?: AgentOpeningCommand[];
}

export type AgentOpeningCommand = (
  | { operation: "start"; input: InputBlock[]; options?: RunOptions }
  | { operation: "respond"; runId: string; input?: InputBlock[]; answers: Answer[] }
) & {
  idempotencyKey: string;
  receipt: "notRecorded" | "unknown";
  retry(): Promise<AgentOpeningAcceptance>;
};

export type AgentSessionUsage = UsageBucket;

export interface AgentSteerSubmission extends Promise<Delivery> {
  readonly idempotencyKey: string;
  retry(): AgentSteerSubmission;
}

export interface AgentUnresolvedSteer {
  idempotencyKey: string;
  runId: string;
  input: DraftPart[];
  retry(): AgentSteerSubmission;
}

export type AgentSessionCreation =
  | { type: "confirmed"; sessionId: string }
  | { type: "unconfirmed"; idempotencyKey: string; retry(): Promise<AgentSessionCreation> };

export type SessionLocation =
  { cwd: string; workspaceId?: never } | { workspaceId: string; cwd?: never };
export interface RecoveredOpening {
  draftId?: string;
  userInput?: DraftPart[];
  acknowledge?: () => void;
}
export interface PendingHistoryAction {
  key: string;
  kind: "fork" | "rollback";
  historyId: string;
  scope?: string;
  runId?: string;
  workspaceId?: string;
  recover(): Promise<RecoveredOpening & { forkedId?: string }>;
}

export interface AgentRuntimeGateway {
  setSessionModel(input: {
    sessionId: string;
    version: string;
    model: SessionModel;
  }): Promise<void>;
  createSession(
    input: SessionLocation & { projectId?: string; model?: SessionModel },
  ): Promise<AgentSessionCreation>;
  loadSessionSummary(sessionId: string, signal?: AbortSignal): Promise<AgentSessionSummary | null>;
  loadProjectWorkspaceId(projectId: string): Promise<string | undefined>;
  deleteSession(
    target: Pick<AgentSessionSummary, "id" | "version" | "historyId" | "lastRootId">,
  ): Promise<void>;
  setFavorite(input: { sessionId: string; favorite: boolean }): Promise<void>;
  updateSession(input: {
    sessionId: string;
    version: string;
    title?: string;
    location?: SessionLocation;
    projectId?: string | null;
  }): Promise<AgentSessionSummary>;
  previewSessionFork(
    sessionId: string,
    signal?: AbortSignal,
  ): Promise<{ review: HistoryPreview; destination: string; patch: string }>;
  listAvailableTaskWorktrees(
    workspaceId: string,
    signal?: AbortSignal,
  ): Promise<{ id: string; workspaceId: string; path: string }[]>;
  forkSession(input: {
    sessionId: string;
    fromRunId?: string;
    expectedWorkspaceId?: string;
    review?: HistoryPreview;
  }): Promise<string>;
  loadSessionSnapshot(
    sessionId: string,
    signal?: AbortSignal,
    baseline?: SessionView,
  ): Promise<AgentSessionMaterialRead | null>;
  loadSessionHistoryPage(
    sessionId: string,
    historyId: string,
    beforeItems: string,
    signal?: AbortSignal,
  ): Promise<AgentHistoryPage>;
  loadSessionUsage(sessionId: string, signal?: AbortSignal): Promise<AgentSessionUsage>;
  pendingHistory(sessionId: string): PendingHistoryAction[];
  subscribePending(notify: () => void): () => void;
  startInWorkspace(
    workspaceId: string,
    input: DraftPart[],
    model?: SessionModel,
  ): Promise<
    { status: "accepted"; sessionId: string } | { status: "unknown"; idempotencyKey: string }
  >;
  pendingStarts(): {
    key: string;
    workspaceId?: string;
    summary?: string;
    recover(): Promise<string>;
  }[];
  rollbackSession(input: {
    sessionId: string;
    historyId?: string;
    runId: string;
    openingItemId?: string;
    scope: RollbackScope;
    handoff: boolean;
  }): Promise<RecoveredOpening | null>;
  prepareSteer(
    sessionId: string,
    historyId: string,
    rootRunId: string,
    input: DraftPart[],
    condition: string,
  ): Promise<() => AgentSteerSubmission>;
  isInputReceiptUnknown(error: unknown): boolean;
  previewAnswer(request: PreviewRequest, signal?: AbortSignal): Promise<ApprovalPreview>;
  setApprovalMode(request: SetApprovalModeRequest): Promise<Policy>;
  setPlanMode(request: SetPlanModeRequest): Promise<EffectiveMode>;
  forgetApprovalRule(id: string, version: string): Promise<void>;
}
