import type { DraftPart } from "@/features/agent/public/contentBlock";
import { type RootRunSettlement } from "@/features/agent/application/run/rootAttention";
import { type AgentSessionLifecycle } from "@/features/agent/application/session/sessionSelectionModel";
import type { RespondRunRequest } from "@flame/runtime-client/wire";
import {
  type AgentRunView,
  type AgentSessionView,
  type Message,
} from "@/features/agent/public/sessionView";
import { type DisplayedSessionProblem } from "@/features/agent/application/view/problemPresentation";
import { type UnknownOutcome } from "@/features/agent/application/view/unknownOutcomes";
import { type TranscriptRow } from "@/features/agent/application/conversation/transcriptRows";
import {
  type AgentHistoryPage,
  type AgentOpeningCommand,
  type AgentSteerInput,
} from "@/features/agent/application/runtimeGateway";
import {
  type AgentInputSettlement,
  type AgentOpeningAcceptance,
  type InputTarget,
} from "@/features/agent/application/input/inputSubmission";
import { type ChildFailureReads, type RunOutcomeRead, type RunOutcomeReads } from "./outcomeReads";
import { type AgentSessionChildFailure, type AgentSessionSummary } from "./sessionQueries";
import { type HiddenSessions, type SessionListEntry } from "./sessionListVisibility";
import { type SessionPlace } from "./sessionPlace";

export type HistoryRefresh = "retain" | "invalidate";
export type { AgentSessionLifecycle };
export type SessionSelectionOutcome = "opened" | "missing" | "superseded";

export interface AgentDraftOpening {
  /** Binds the Session while the draft stays on the page. */
  prepare(sessionId: string): void;
  /** Turns the page from the draft to its Session. False once the reader has left the draft. */
  show(): boolean;
  release(): void;
}

export interface AgentSessionStatePort {
  /** Null until the first Session catalog suggests a place. */
  useDraftPlace(): SessionPlace | null;
  getDraftPlace(): SessionPlace | null;
  setDraftPlace(place: SessionPlace): void;
  startDraft(place?: SessionPlace): void;
  /** Null while an earlier message is still opening its Session. */
  beginDraftOpening(): AgentDraftOpening | null;
  useDraftOpening(): boolean;
  /** Runs before the page turns, so owners can hand the draft's state to its Session. */
  subscribeDraftOpened(listener: (sessionId: string) => void): () => void;
  /** Identifies what is on the page. A draft and the Session it becomes share one key. */
  conversationKey(sessionId: string): string;
  /** The Session whose live view is bound: the active one, or the one a draft is opening. */
  useObservedSessionId(): string;
  useActiveSessionId(): string;
  getActiveSessionId(): string;
  getLifecycleSnapshot(): AgentSessionLifecycle;
  subscribeActiveSessionId(onChange: (sessionId: string) => void): () => void;
  subscribeLifecycle(onChange: (snapshot: AgentSessionLifecycle) => void): () => void;
  selectSession(id: string): void;
  selectExistingSession(
    id: string,
    signal: AbortSignal,
    verify: (signal: AbortSignal) => Promise<boolean>,
  ): Promise<SessionSelectionOutcome>;
  closeSession(id: string): void;
  deleteSession(id: string): void;
  subscribeDeletedSession(listener: (id: string) => void): () => void;
  useRunOutcomeReads(): RunOutcomeReads;
  useChildFailureReads(): ChildFailureReads;
  useHiddenSessions(): HiddenSessions;
  getHiddenSessions(): HiddenSessions;
  setSessionHidden(session: SessionListEntry, hidden: boolean): boolean;
  reconcileSessionCatalog(sessions: readonly AgentSessionSummary[]): void;
  markRunOutcomeRead(id: string, outcome: RunOutcomeRead): void;
  markChildFailureRead(
    id: string,
    failure: Pick<AgentSessionChildFailure, "runId" | "rootRunId">,
  ): void;
}

export type StopCurrentRootRunAction = () => boolean;

export type SessionProjectionSynchronizationOwnership =
  "after-live" | "replace-live" | "retire-live" | "replace-server";

export type SynchronizeSessionAction = (
  ownership: SessionProjectionSynchronizationOwnership,
) => Promise<boolean>;

export interface RunCancellationAccess {
  cancel(runId: string): boolean;
  isPending(runId: string): boolean;
  subscribe(listener: () => void): () => void;
}

/** A message sent again names the row it was drawn in, and stays there. */
export type SendAgentInputAction = (
  input: DraftPart[],
  rowKey?: string,
) => Promise<AgentInputSettlement> | null;

export type RetryOpeningAction = (
  command: AgentOpeningCommand,
) => Promise<AgentOpeningAcceptance> | null;

export type RespondAction = (
  request: RespondRunRequest,
  onSettled?: () => void,
  onStartError?: () => void,
) => boolean;

export interface AgentSessionActions {
  readonly send: SendAgentInputAction;
  readonly stop: StopCurrentRootRunAction;
  readonly respond: RespondAction;
  readonly retryOpening: RetryOpeningAction;
  readonly cancellation: RunCancellationAccess;
}

export interface AgentSessionViewEntry {
  view: AgentSessionView;
  viewEpoch: bigint;
  viewRevision: bigint;
  hasAuthoritativeSnapshot: boolean;
  actions: AgentSessionActions | null;
  synchronize: SynchronizeSessionAction | null;
  openingCommands: readonly AgentOpeningCommand[];
}

export function isEmptySession(entry: AgentSessionViewEntry | undefined): boolean {
  return (
    entry?.hasAuthoritativeSnapshot === true &&
    entry.openingCommands.length === 0 &&
    entry.view.messages.length === 0 &&
    entry.view.runsById.size === 0
  );
}

export interface AgentViewRefreshToken {
  readonly generation: bigint;
  readonly requestSequence: bigint;
  readonly viewRevision: bigint;
}

export interface AgentHistoryAnchor {
  beforeItems: string;
  viewEpoch: bigint;
}

export interface AgentProjectionMaterial<T> {
  readonly generation: bigint;
  readonly value: T | undefined;
}

export interface AgentSessionViewPort {
  subscribeRootRunSettlements(onSettled: (settlement: RootRunSettlement) => void): () => void;
  useCurrentRootRun(): AgentRunView | null;
  useToolCalls(): AgentSessionView["toolCalls"];
  useActiveRun(runId: string | null): AgentRunView | null;
  useRunCancellationPending(runId: string | null): boolean;
  usePlan(): AgentSessionView["plan"];
  useOpenSet(): AgentSessionView["openSet"];
  useCurrentRootRunning(): boolean;
  useRunOpening(): boolean;
  subscribeAnySessionRunning(onChange: (running: boolean) => void): () => void;
  useHasPrecedingRootRun(runId: string | null): boolean;
  useRootNarrativeMessages(): Message[];
  useUnknownOutcomes(): readonly UnknownOutcome[];
  useSteerInputs(): Message[];
  useTranscriptRows(): readonly TranscriptRow[];
  useSessionEmpty(sessionId: string): boolean;
  useHistoryId(): string | null;
  useEarlierHistoryCursor(): string | null;
  useProblem(): DisplayedSessionProblem | null;
  useOpeningCommands(): readonly AgentOpeningCommand[];
  useSharedMaterial<T = unknown>(path?: string): AgentProjectionMaterial<T>;
  useStopAction(): StopCurrentRootRunAction | null;
  useInputTarget(): InputTarget;
  getCurrentView(): AgentSessionView;
  getSessions(): Record<string, AgentSessionViewEntry>;
  getSession(sessionId: string): AgentSessionViewEntry | undefined;
  commitEarlierHistory(sessionId: string, anchor: AgentHistoryAnchor, page: AgentHistoryPage): void;
  dropMessage(sessionId: string, messageId: string): void;
  appendRetiredSteer(sessionId: string, steer: AgentSteerInput): void;
  projectSteerDelivery(
    sessionId: string,
    messageId: string,
    command: Pick<NonNullable<Message["steer"]>, "runId" | "delivery">,
  ): void;
  reconcileMessageIdentity(
    sessionId: string,
    fromId: string,
    toId: string,
    steer?: Required<Pick<NonNullable<Message["steer"]>, "runId" | "receipt">>,
  ): void;
  appendSteerInput(
    sessionId: string,
    messageId: string,
    input: DraftPart[],
    steer: NonNullable<Message["steer"]>,
  ): void;
  beginViewRefresh(sessionId: string, history: HistoryRefresh): AgentViewRefreshToken | null;
  commitViewRefresh(
    sessionId: string,
    token: AgentViewRefreshToken,
    view: AgentSessionView,
    openingCommands?: readonly AgentOpeningCommand[],
  ): boolean;
  retireProjectionGeneration(sessionIds: readonly string[]): void;
  replaceServerScope(sessionIds: readonly string[]): void;
  dismissProblem(target: DisplayedSessionProblem): void;
  subscribeSessions(
    onChange: (sessions: Record<string, AgentSessionViewEntry>) => void,
  ): () => void;
}
