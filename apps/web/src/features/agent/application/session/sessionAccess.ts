import type { DraftPart } from "@/features/agent/public/contentBlock";
import { type RootRunSettlement } from "@/features/agent/application/run/rootAttention";
import { type AgentSessionLifecycle } from "@/features/agent/application/session/sessionSelectionModel";
import type { RunAdmission } from "@flame/runtime-client";
import type { RespondRunRequest } from "@flame/runtime-client/wire";
import {
  type AgentRunView,
  type AgentSessionView,
  type Message,
} from "@/features/agent/public/sessionView";
import { type DisplayedSessionProblem } from "@/features/agent/application/view/problemPresentation";
import { type MessageHistory } from "@/features/agent/application/view/runTree";
import { type UnknownOutcome } from "@/features/agent/application/view/unknownOutcomes";
import { type TranscriptRow } from "@/features/agent/application/conversation/transcriptRows";
import {
  type AgentOpeningCommand,
  type AgentSteerInput,
} from "@/features/agent/application/runtimeGateway";
import {
  type AgentInputSettlement,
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

export type SessionProjectionSynchronizationOwnership =
  "after-live" | "replace-live" | "retire-live" | "replace-server";

export type SynchronizeSessionAction = (
  ownership: SessionProjectionSynchronizationOwnership,
) => Promise<boolean>;

/** A message sent again names the row it was drawn in, and stays there. */
export type SendAgentInputAction = (
  input: DraftPart[],
  rowKey?: string,
) => Promise<AgentInputSettlement> | null;

export type RetryOpeningAction = (command: AgentOpeningCommand) => Promise<RunAdmission> | null;

export type RespondAction = (
  request: RespondRunRequest,
  onSettled?: () => void,
  onStartError?: () => void,
) => boolean;

export interface AgentSessionActions {
  readonly send: SendAgentInputAction;
  readonly respond: RespondAction;
  readonly retryOpening: RetryOpeningAction;
  /** Adds the page of history before what the view has. */
  readonly loadEarlier: (signal?: AbortSignal) => Promise<void>;
}

export interface AgentSessionViewEntry {
  view: AgentSessionView;
  generation: bigint;
  viewRevision: bigint;
  actions: AgentSessionActions | null;
  synchronize: SynchronizeSessionAction | null;
  openingCommands: readonly AgentOpeningCommand[];
}

export type SessionContent = "loading" | "empty" | "present";

export function sessionContent(entry: AgentSessionViewEntry | undefined): SessionContent {
  if (!entry?.view.session) return "loading";
  const empty =
    entry.openingCommands.length === 0 &&
    entry.view.messages.length === 0 &&
    entry.view.runsById.size === 0;
  return empty ? "empty" : "present";
}

export interface AgentViewRefreshToken {
  readonly generation: bigint;
  readonly refreshSequence: bigint;
  readonly viewRevision: bigint;
}

/** A read is outdated when the window has changed the view since it began, by a sent message say. */
export type AgentViewCommit = "committed" | "outdated" | "superseded";

export interface AgentProjectionMaterial<T> {
  readonly generation: bigint;
  readonly value: T | undefined;
}

export interface AgentSessionViewPort {
  subscribeRootRunSettlements(onSettled: (settlement: RootRunSettlement) => void): () => void;
  useCurrentRootRun(): AgentRunView | null;
  useToolCalls(): AgentSessionView["toolCalls"];
  useActiveRun(runId: string | null): AgentRunView | null;
  usePlan(): AgentSessionView["plan"];
  useRequests(): AgentSessionView["requests"];
  useSupplementedRunId(): string | null;
  useRunOpening(): boolean;
  useMessageUnderWay(): boolean;
  subscribeAnySessionRunning(onChange: (running: boolean) => void): () => void;
  useHasPrecedingRootRun(runId: string | null): boolean;
  useMessageHistory(): MessageHistory;
  useUnknownOutcomes(): readonly UnknownOutcome[];
  useSteerInputs(): Message[];
  useTranscriptRows(): readonly TranscriptRow[];
  useSessionContent(sessionId: string): SessionContent;
  useAnnotationCount(sessionId: string, historyId?: string): string | undefined;
  useHistoryId(): string | null;
  useEarlierHistoryCursor(): string | null;
  useProblem(): DisplayedSessionProblem | null;
  useOpeningCommands(): readonly AgentOpeningCommand[];
  useSharedMaterial<T = unknown>(path?: string): AgentProjectionMaterial<T>;
  useSessionActions(): AgentSessionActions | null;
  useInputTarget(): InputTarget;
  getCurrentView(): AgentSessionView;
  getSessions(): Record<string, AgentSessionViewEntry>;
  getSession(sessionId: string): AgentSessionViewEntry | undefined;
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
  ): AgentViewCommit;
  retireProjectionGeneration(sessionIds: readonly string[]): void;
  replaceServerScope(sessionIds: readonly string[]): void;
  dismissProblem(target: DisplayedSessionProblem): void;
  subscribeSessions(
    onChange: (sessions: Record<string, AgentSessionViewEntry>) => void,
  ): () => void;
}
