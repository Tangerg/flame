import type { DraftPart } from "@/features/agent/public/contentBlock";
import type {
  SessionView,
  SessionModel,
  SetApprovalModeRequest,
  SetFavoriteRequest,
  Policy,
  HistoryPreview,
  HistoryProposal,
  InputBlock,
  Action,
  Answer,
  Item,
  Delivery,
  PreviewRequest,
  ApprovalPreview,
  RunOptions,
  InputRecord,
  Effect,
  Request,
} from "@flame/runtime-client/wire";
import type { RollbackScope } from "@/foundation/protocolValues.generated";
import type {
  AgentPlan,
  AgentRunView,
  AgentSessionView,
  ObservedSession,
} from "@/features/agent/public/sessionView";
import type { RunAdmission } from "@flame/runtime-client";
import type { RecordedMedia } from "@/features/agent/application/session/recordedMedia";
import type { AgentSessionSummary } from "@/features/agent/application/session/sessionQueries";

export type { RollbackScope };

export type AgentSteerInput = { runId: string; userItemId: string; input: DraftPart[] };

export interface AgentSessionSnapshot {
  session: ObservedSession;
  currentRootId: string | null;
  annotationCount: string;
  /** Oldest first, with their whole content. */
  items: readonly Item[];
  runs: readonly AgentRunView[];
  /** Messages that a Run accepted and that are not in the history. */
  inputs: readonly InputRecord[];
  media: RecordedMedia;
  beforeItems?: string;
  requests: readonly Request[];
  start: Action;
  unresolved: Effect[];
  plan?: AgentPlan;
}

export interface AgentSessionMaterialRead {
  snapshot: AgentSessionSnapshot;
  projectAssociatedSharedMaterial(shared: Record<string, unknown>): Record<string, unknown>;
  recorded: RecordedRunCommand[];
  publishedOpenings: ReadonlyMap<string, string>;
  unresolvedSteers: AgentUnresolvedSteer[];
  unresolvedOpenings: AgentOpeningCommand[];
}

export type RecordedRunCommand = {
  idempotencyKey: string;
  admission: RunAdmission;
  acknowledge(): void;
} & ({ operation: "steer"; input: DraftPart[] } | { operation: "start" | "respond" });

export type AgentOpeningCommand = (
  | { operation: "start"; input: DraftPart[]; options?: RunOptions }
  | { operation: "respond"; runId: string; answers: Answer[] }
) & {
  idempotencyKey: string;
  receipt: "notRecorded" | "unknown";
  /** What can go back into the Composer. An earlier window left no more than its text. */
  returnable: DraftPart[];
  retry(): Promise<RunAdmission>;
};

export interface AgentSteerSubmission extends Promise<Delivery> {
  readonly idempotencyKey: string;
  retry(): AgentSteerSubmission;
}

export interface AgentUnresolvedSteer {
  idempotencyKey: string;
  historyId: string;
  runId: string;
  input: DraftPart[];
  retry(): AgentSteerSubmission;
}

export interface RecoveredOpening {
  restoredHistoryId?: string;
  openingItemId?: string;
  draftId?: string;
  userInput?: DraftPart[];
  acknowledge?: () => void;
}
export interface PendingHistoryAction {
  key: string;
  kind: "fork" | "rollback";
  newTask?: boolean;
  historyId: string;
  scope?: string;
  runId?: string;
  workspaceId?: string;
  recover(): Promise<RecoveredOpening & { forkedId?: string }>;
}

export type SessionForkProposal = HistoryProposal & {
  kind: "fork";
  sourceVersion: string;
};

export type SessionForkReview =
  | { kind: "shared"; review: HistoryPreview }
  | { kind: "new"; review: HistoryPreview; destination: string; patch: string };

export interface AgentRuntimeGateway {
  setSessionModel(input: {
    sessionId: string;
    version: string;
    model: SessionModel;
  }): Promise<void>;
  createSession(input: {
    workspaceId: string;
    projectId?: string;
    model?: SessionModel;
  }): Promise<AgentSessionSummary>;
  loadSessionSummary(sessionId: string, signal?: AbortSignal): Promise<AgentSessionSummary | null>;
  deleteSession(
    target: Pick<AgentSessionSummary, "id" | "version" | "historyId" | "lastRootId">,
  ): Promise<void>;
  setFavorite(input: SetFavoriteRequest): Promise<void>;
  acknowledgeEffects(input: {
    sessionId: string;
    historyId: string;
    effectIds: string[];
  }): Promise<void>;
  previewSessionFork(
    proposal: SessionForkProposal,
    signal?: AbortSignal,
  ): Promise<SessionForkReview>;
  listAvailableTaskWorktrees(
    workspaceId: string,
    signal?: AbortSignal,
  ): Promise<{ id: string; workspaceId: string; path: string }[]>;
  forkSession(review: HistoryPreview): Promise<string>;
  /** Reads what is `shown` anew, unless a watch has brought the `baseline`. */
  loadSessionMaterial(
    sessionId: string,
    known: { baseline?: SessionView; shown?: AgentSessionView; signal?: AbortSignal },
  ): Promise<AgentSessionMaterialRead | null>;
  pendingHistory(sessionId: string): PendingHistoryAction[];
  subscribePending(notify: () => void): () => void;
  rollbackSession(input: {
    sessionId: string;
    historyId: string;
    runId: string;
    openingItemId?: string;
    scope: RollbackScope;
    handoff: boolean;
  }): Promise<RecoveredOpening | null>;
  /** Asks a new connection about every opening the last one left without an answer. */
  resumeOpenings(): Array<{ sessionId: string; opening: Promise<unknown> }>;
  prepareSteer(
    sessionId: string,
    historyId: string,
    rootRunId: string,
    input: DraftPart[],
    condition: string,
  ): Promise<() => AgentSteerSubmission>;
  previewAnswer(request: PreviewRequest, signal?: AbortSignal): Promise<ApprovalPreview>;
  setApprovalMode(request: SetApprovalModeRequest): Promise<Policy>;
  forgetApprovalRule(id: string, version: string): Promise<void>;
}
