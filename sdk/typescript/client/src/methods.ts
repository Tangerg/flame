import { pluginError } from "./pluginResult";
import {
  invokePluginCommand,
  type InvokePluginOptions,
  callPluginCommand,
  pluginCommandRecovery,
  type PluginCommand,
} from "./pluginCommand";
import { callPluginStream, queryPluginStream } from "./pluginStream";
import type {
  OpenRealmRequest,
  RealmOpened,
  AcquireComponentRequest,
  Use,
  SealRealmRequest,
  RealmClosure,
  ListRetentionRequest,
  Retention,
  PluginAssetRequest,
  Content,
  ReadPluginLocaleRequest,
  PluginLocaleCatalog,
  CallPluginRequest,
  PluginOutput,
  ListPluginsRequest,
  ListPluginCatalogRequest,
  CatalogEntry,
  SelectPluginRequest,
  UninstallPluginRequest,
  PointResult,
  ListRolesRequest,
  Role,
  ChooseRoleRequest,
  ListCompositionsRequest,
  Composition,
  ComposeRequest,
  GetCommandRequest,
  CommandLookup,
  RetireCommandRequest,
  Retirement,
  ResolvePluginPointRequest,
  ResolveBindingsRequest,
  ReleaseID,
  GetPluginContractRequest,
  ContractDoc,
  Release,
  Resolved,
  PluginInstallation,
  InstallPluginRequest,
  StagePluginRequest,
  SetPluginManagementRequest,
  SetPluginReleaseTrackingRequest,
  ConfigurePluginRequest,
  SetPluginEnablementRequest,
  SetMCPToolExposureRequest,
  PutRuleRequest,
  RemoveRuleRequest,
} from "./generated/wire.generated";
import { type MutationPromise } from "./mutation";
import type { WireCallPath, WireCallPathOptions } from "./wireCallPath";
import type { SessionId } from "./ids";
import type {
  Invocation,
  Attempt,
  Annotation,
  Changes,
  ListChangesRequest,
  WorkspaceRequest,
  Checkout,
  ListInvocationsRequest,
  ListAttemptsRequest,
  SetApprovalModeRequest,
  SetPlanModeRequest,
  Policy,
  EffectiveMode,
  Cancellation,
  CancelRunRequest,
  SteerRunRequest,
  UpdateProviderRequest,
  ReviseGoalRequest,
  GoalSlot,
  CreateSessionRequest,
  DeleteSessionRequest,
  Removed,
  CreateProjectRequest,
  Diff,
  ExportHistoryRequest,
  Exported,
  PreviewRestoreRequest,
  RestorePreview,
  Restored,
  FeedbackRequest,
  FilePaths,
  FileRead,
  Files,
  SearchFilesRequest,
  Search,
  HistoryOperationRequest,
  HistoryPreview,
  HistoryProposal,
  Forked,
  RollbackResult,
  Maintenance,
  GetDiffRequest,
  Hooks,
  SetHookTrustRequest,
  ListGuidanceRequest,
  Guidance,
  DiscoverResponse,
  GetModelRoleRequest,
  Rule,
  RuleSet,
  ListRulesRequest,
  ListFilePathsRequest,
  ListFilesRequest,
  ListItemsRequest,
  ListResultsRequest,
  ResultRecord,
  ListRequestsRequest,
  GetRequestRequest,
  OpenSetRequest,
  PreviewRequest,
  AnswerSet,
  ApprovalPreview,
  Request,
  Started,
  Responded,
  RespondRunRequest,
  InputRecord,
  GetInputRequest,
  Tool,
  InspectToolRequest,
  ListToolsRequest,
  Diagnostic,
  GetItemRequest,
  Item,
  ListInputsRequest,
  Delivery,
  GetSessionSnapshotRequest,
  WatchSessionRequest,
  WatchStart,
  ListRunsRequest,
  ListSessionsRequest,
  ListProjectsRequest,
  ListTrajectoryRequest,
  MCPServer,
  MCPStatus,
  PageQuery,
  Executable,
  ListMCPServersRequest,
  ListMCPToolsRequest,
  MCPExposure,
  ListMCPExposureRequest,
  MCPServerTarget,
  MCPAuthDetail,
  MCPAuthorization,
  MCPAuthorizationRequest,
  MCPServerDraft,
  TestMCPServerRequest,
  MCPTool,
  ModelInfo,
  ListModelsRequest,
  ListProvidersRequest,
  TestProviderRequest,
  Page,
  Provider,
  Probe,
  ReadFileRequest,
  WatchShellRequest,
  ShellKey,
  ReleaseShellRequest,
  ListShellsRequest,
  Run,
  RunDetail,
  GetRunRequest,
  GetPlanRequest,
  Plan,
  Project,
  Session,
  SessionCard,
  SessionInfo,
  Shell,
  ShellStart,
  SessionView,
  Trace,
  Discovered,
  DiscoverSkillsRequest,
  SkillDetailRequest,
  ListSkillProposalsRequest,
  ListManagedSkillsRequest,
  SetSkillStateRequest,
  Publication,
  SkillDetail,
  ManagedSkill,
  SkillProposal,
  ReviewSkillRequest,
  Goal,
  GoalTarget,
  SessionKey,
  StartGoalRequest,
  StartRunRequest,
  WatchRuntimeRequest,
  CatalogStart,
  UpdateSessionRequest,
  SetFavoriteRequest,
  SetSessionDefaultsRequest,
  SessionDefaults,
  Preferences,
  AcknowledgeEffectsRequest,
  AcknowledgedEffects,
  UpdateProjectRequest,
  Background,
  GetBackgroundRequest,
  BackgroundPolicy,
  SetBackgroundPolicyRequest,
  UpdateMCPServerRequest,
  UsageReport,
  UsageReportRequest,
  RoleModel,
  Workspace,
  Locator,
  HandoffRequest,
  CreateTaskRequest,
  TaskTree,
  TreeCatalog,
  TaskKey,
  ListTasksRequest,
  Handoff,
  ListWorkspacesRequest,
} from "@flame/runtime-client/wire";
import {
  streamCatalog,
  streamShellOutput,
  streamSession,
  type ShellEvent,
  type SessionEvent,
  type CatalogEvent,
} from "./stream";
import { createCatalogFeed } from "./catalogFeed";
import type { AutoPagingPromise } from "./pagination";
import { RUNTIME_WATCH_METHOD } from "./transport";
import type {
  PluginCommandInput,
  PluginCommandBinding,
  PluginCommandChange,
  MutationJournal,
} from "./mutationJournal";
import {
  APPLY_WORKTREE_HANDOFF,
  CREATE_TASK_WORKTREE,
  RELEASE_TASK_WORKTREE,
  type PendingRuntimeCommand,
  historyIntent,
  restoreIntent,
  type ReviewIntent,
} from "./mutationJournalEntry";

import { callOrDispose, type StreamingResult } from "./stream";
import { createRunCommands, type RunCommandRecovery } from "./runCommands";

type WorktreeCommandRecovery = {
  readonly operation: "create" | "apply" | "release";
  retry(signal?: AbortSignal): MutationPromise<TaskTree>;
};

type PendingReview<T> = {
  readonly idempotencyKey: string;
  readonly intent: ReviewIntent;
  recover(signal?: AbortSignal): MutationPromise<T>;
  acknowledge(): void;
};

interface ControlCommand {
  idempotencyKey: string;
  credential: string;
  signal?: AbortSignal;
}

export interface Methods {
  commands: {
    subscribePending(notify: () => void): () => void;
    get: (request: GetCommandRequest, signal?: AbortSignal) => Promise<CommandLookup>;
    retire: (request: RetireCommandRequest, signal?: AbortSignal) => MutationPromise<Retirement>;
  };
  runtime: {
    describe: (signal?: AbortSignal) => Promise<DiscoverResponse>;
    watch: (
      request: WatchRuntimeRequest,
      signal?: AbortSignal,
    ) => Promise<StreamingResult<CatalogStart, CatalogEvent>>;
    pendingCommands: () => readonly PendingRuntimeCommand[];
    retryCommand: WireCallPath["retryCommand"];
  };
  shells: {
    list: (request: ListShellsRequest, signal?: AbortSignal) => AutoPagingPromise<Page<Shell>>;
    watch: (
      request: WatchShellRequest,
      signal?: AbortSignal,
    ) => Promise<StreamingResult<ShellStart, ShellEvent>>;
    stop: (request: ShellKey, signal?: AbortSignal) => MutationPromise<Shell>;
    release: (request: ReleaseShellRequest, signal?: AbortSignal) => MutationPromise<Removed>;
  };
  sessions: {
    list: (
      query?: ListSessionsRequest,
      signal?: AbortSignal,
    ) => AutoPagingPromise<Page<SessionCard>>;
    get: (sessionId: SessionId, signal?: AbortSignal) => Promise<SessionInfo>;
    watch: (
      params: WatchSessionRequest,
      signal?: AbortSignal,
    ) => Promise<StreamingResult<WatchStart, SessionEvent>>;
    snapshot: (params: GetSessionSnapshotRequest, signal?: AbortSignal) => Promise<SessionView>;
    create: (params?: CreateSessionRequest, signal?: AbortSignal) => MutationPromise<SessionInfo>;
    setDefaults: (
      params: SetSessionDefaultsRequest,
      signal?: AbortSignal,
    ) => MutationPromise<SessionDefaults>;
    setFavorite: (params: SetFavoriteRequest) => MutationPromise<Preferences>;
    acknowledgeEffects: (
      params: AcknowledgeEffectsRequest,
      signal?: AbortSignal,
    ) => MutationPromise<AcknowledgedEffects>;
    update: (params: UpdateSessionRequest) => MutationPromise<Session>;
    delete: (target: DeleteSessionRequest) => MutationPromise<Removed>;
  };
  history: {
    preview: (proposal: HistoryProposal, signal?: AbortSignal) => Promise<HistoryPreview>;
    operation: (input: HistoryOperationRequest, signal?: AbortSignal) => Promise<Maintenance>;
    fork: (review: HistoryPreview, signal?: AbortSignal) => MutationPromise<Forked>;
    pendingForks(sessionId: string): PendingReview<Forked>[];
    rollback: (
      review: HistoryPreview,
      signal?: AbortSignal,
      handoff?: "composer",
    ) => MutationPromise<RollbackResult>;
    pendingRollbacks(sessionId: string): PendingReview<RollbackResult>[];
    export: (input: ExportHistoryRequest, signal?: AbortSignal) => MutationPromise<Exported>;
    previewRestore: (input: PreviewRestoreRequest, signal?: AbortSignal) => Promise<RestorePreview>;
    pendingRestores(
      source: Pick<RestorePreview, "sessionId" | "sha256" | "workspaceId">,
    ): PendingReview<Restored>[];
    restore: (review: RestorePreview, signal?: AbortSignal) => MutationPromise<Restored>;
  };
  projects: {
    background: (params: GetBackgroundRequest, signal?: AbortSignal) => Promise<Background>;
    setBackground: (
      params: SetBackgroundPolicyRequest,
      signal?: AbortSignal,
    ) => MutationPromise<BackgroundPolicy>;
    list: (query?: ListProjectsRequest, signal?: AbortSignal) => AutoPagingPromise<Page<Project>>;
    get: (projectId: string, signal?: AbortSignal) => Promise<Project>;
    create: (params: CreateProjectRequest) => MutationPromise<Project>;
    update: (params: UpdateProjectRequest) => MutationPromise<Project>;
  };
  trajectory: {
    list: (query: ListTrajectoryRequest, signal?: AbortSignal) => AutoPagingPromise<Page<Trace>>;
  };
  changes: {
    list: (query: ListChangesRequest, signal?: AbortSignal) => AutoPagingPromise<Changes>;
    diff: (query: GetDiffRequest, signal?: AbortSignal) => Promise<Diff>;
  };
  invocations: {
    attempts: (
      query: ListAttemptsRequest,
      signal?: AbortSignal,
    ) => AutoPagingPromise<Page<Attempt>>;
    list: (
      query: ListInvocationsRequest,
      signal?: AbortSignal,
    ) => AutoPagingPromise<Page<Invocation>>;
  };
  runs: {
    pendingStarts: ReturnType<typeof createRunCommands>["pendingStarts"];
    recoverCommands: (signal?: AbortSignal, sessionId?: string) => Promise<RunCommandRecovery[]>;
    start: (params: StartRunRequest, signal?: AbortSignal) => MutationPromise<Started>;
    respond: (params: RespondRunRequest, signal?: AbortSignal) => MutationPromise<Responded>;
    cancel: (request: CancelRunRequest) => MutationPromise<Cancellation>;
    steer: (params: SteerRunRequest, signal?: AbortSignal) => MutationPromise<Delivery>;
    get: (request: GetRunRequest, signal?: AbortSignal) => Promise<RunDetail>;
    list: (query?: ListRunsRequest, signal?: AbortSignal) => AutoPagingPromise<Page<Run>>;
  };
  plans: {
    get: (request: GetPlanRequest, signal?: AbortSignal) => Promise<Plan | null>;
  };
  requests: {
    list: (params?: ListRequestsRequest, signal?: AbortSignal) => AutoPagingPromise<Page<Request>>;
    get: (params: GetRequestRequest, signal?: AbortSignal) => Promise<Request>;
    openSet: (params: OpenSetRequest, signal?: AbortSignal) => Promise<AnswerSet>;
    preview: (params: PreviewRequest, signal?: AbortSignal) => Promise<ApprovalPreview>;
  };
  tools: {
    list: (params?: ListToolsRequest, signal?: AbortSignal) => AutoPagingPromise<Page<Tool>>;
    inspect: (params: InspectToolRequest, signal?: AbortSignal) => Promise<Diagnostic>;
  };
  inputs: {
    get: (params: GetInputRequest, signal?: AbortSignal) => Promise<InputRecord>;
    list: (params: ListInputsRequest, signal?: AbortSignal) => AutoPagingPromise<Page<Delivery>>;
  };
  items: {
    get: (params: GetItemRequest, signal?: AbortSignal) => Promise<Item>;
    list: (params: ListItemsRequest, signal?: AbortSignal) => AutoPagingPromise<Page<Item>>;
    result: (params: GetItemRequest, signal?: AbortSignal) => Promise<ResultRecord>;
    results: (
      params: ListResultsRequest,
      signal?: AbortSignal,
    ) => AutoPagingPromise<Page<ResultRecord>>;
  };
  workspaces: {
    checkout: (query: WorkspaceRequest, signal?: AbortSignal) => Promise<Checkout | null>;
    resolve: (locator: Locator, signal?: AbortSignal) => Promise<Workspace>;
    list: (
      query?: ListWorkspacesRequest,
      signal?: AbortSignal,
    ) => AutoPagingPromise<Page<Workspace>>;
  };
  files: {
    list: (request: ListFilesRequest, signal?: AbortSignal) => AutoPagingPromise<Files>;
    paths: (request: ListFilePathsRequest, signal?: AbortSignal) => Promise<FilePaths>;
    search: (request: SearchFilesRequest, signal?: AbortSignal) => AutoPagingPromise<Search>;
    read: (request: ReadFileRequest, signal?: AbortSignal) => Promise<FileRead>;
  };
  tasks: {
    list: (request: ListTasksRequest, signal?: AbortSignal) => AutoPagingPromise<TreeCatalog>;
    create: (request: CreateTaskRequest, signal?: AbortSignal) => MutationPromise<TaskTree>;
    previewHandoff: (request: TaskKey, signal?: AbortSignal) => Promise<Handoff>;
    handoff: (request: HandoffRequest, signal?: AbortSignal) => MutationPromise<TaskTree>;
    release: (request: TaskKey, signal?: AbortSignal) => MutationPromise<TaskTree>;
    pendingCommands: () => readonly WorktreeCommandRecovery[];
  };
  hooks: {
    list: (request: WorkspaceRequest, signal?: AbortSignal) => Promise<Hooks>;
    setTrust: (request: SetHookTrustRequest) => MutationPromise<Hooks>;
  };
  guidance: {
    list: (request: ListGuidanceRequest, signal?: AbortSignal) => AutoPagingPromise<Page<Guidance>>;
  };
  skills: {
    discover: (query: DiscoverSkillsRequest, signal?: AbortSignal) => AutoPagingPromise<Discovered>;
    get: (query: SkillDetailRequest, signal?: AbortSignal) => Promise<SkillDetail>;
    library: (
      query?: ListManagedSkillsRequest,
      signal?: AbortSignal,
    ) => AutoPagingPromise<Page<ManagedSkill>>;
    proposals: (
      query: ListSkillProposalsRequest,
      signal?: AbortSignal,
    ) => AutoPagingPromise<Page<SkillProposal>>;
    review: (request: ReviewSkillRequest) => MutationPromise<Publication>;
    setState: (request: SetSkillStateRequest) => MutationPromise<ManagedSkill>;
  };
  host: {
    openRealm: (
      request: OpenRealmRequest,
      options: { idempotencyKey: string; signal?: AbortSignal },
    ) => Promise<RealmOpened>;
    acquire: (request: AcquireComponentRequest, options: ControlCommand) => Promise<Use>;
    seal: (request: SealRealmRequest, options: ControlCommand) => Promise<RealmClosure>;
    executables: (query?: PageQuery, signal?: AbortSignal) => AutoPagingPromise<Page<Executable>>;
  };
  mcp: {
    servers: (
      request?: ListMCPServersRequest,
      signal?: AbortSignal,
    ) => AutoPagingPromise<Page<MCPServer>>;
    create: (request: MCPServerDraft, signal?: AbortSignal) => MutationPromise<MCPServer>;
    update: (request: UpdateMCPServerRequest, signal?: AbortSignal) => MutationPromise<MCPServer>;
    delete: (request: MCPServerTarget, signal?: AbortSignal) => MutationPromise<Removed>;
    test: (request: TestMCPServerRequest, signal?: AbortSignal) => MutationPromise<MCPStatus>;
    tools: (
      request?: ListMCPToolsRequest,
      signal?: AbortSignal,
    ) => AutoPagingPromise<Page<MCPTool>>;
    exposure: (
      request: ListMCPExposureRequest,
      signal?: AbortSignal,
    ) => AutoPagingPromise<Page<MCPExposure>>;
    setExposure: (
      request: SetMCPToolExposureRequest,
      signal?: AbortSignal,
    ) => MutationPromise<MCPExposure>;
    reconnect: (request: MCPServerTarget, signal?: AbortSignal) => MutationPromise<MCPServer>;
    authorize: (
      request: MCPServerTarget,
      signal?: AbortSignal,
    ) => MutationPromise<MCPAuthorization>;
    authorization: (
      request: MCPAuthorizationRequest,
      signal?: AbortSignal,
    ) => Promise<MCPAuthDetail>;
  };
  bindings: {
    roles: (request?: ListRolesRequest, signal?: AbortSignal) => AutoPagingPromise<Page<Role>>;
    choose: (request: ChooseRoleRequest, signal?: AbortSignal) => MutationPromise<Role>;
    compositions: (
      request?: ListCompositionsRequest,
      signal?: AbortSignal,
    ) => AutoPagingPromise<Page<Composition>>;
    compose: (request: ComposeRequest, signal?: AbortSignal) => MutationPromise<Composition>;
    resolve: (request: ResolveBindingsRequest, signal?: AbortSignal) => Promise<Resolved>;
    point: (request: ResolvePluginPointRequest, signal?: AbortSignal) => Promise<PointResult>;
  };
  plugins: {
    retention: (
      request?: ListRetentionRequest,
      signal?: AbortSignal,
    ) => AutoPagingPromise<Page<Retention>>;
    commands: () => PluginCommand[];
    commandsVersion: () => number;
    subscribeCommands: (listener: (change: PluginCommandChange) => void) => () => void;
    observeRecovery: MutationJournal["observePluginRecovery"];
    queryStream: <T>(
      request: CallPluginRequest,
      consume: (chunk: unknown, signal: AbortSignal) => void | Promise<void>,
      decode: (output: unknown) => T,
      signal?: AbortSignal,
    ) => Promise<T>;
    stream: <T>(
      intent: string,
      input: PluginCommandInput,
      prepare: () => Promise<PluginCommandBinding>,
      consume: (chunk: unknown, signal: AbortSignal) => void | Promise<void>,
      decode: (output: unknown) => T,
      signal?: AbortSignal,
    ) => Promise<T>;
    command: <T>(
      intent: string,
      input: PluginCommandInput,
      prepare: () => Promise<PluginCommandBinding>,
      decode: (output: unknown) => T,
      signal?: AbortSignal,
    ) => Promise<T>;
    contract: (request: GetPluginContractRequest, signal?: AbortSignal) => Promise<ContractDoc>;
    release: (request: ReleaseID, signal?: AbortSignal) => Promise<Release>;
    asset: (request: PluginAssetRequest, signal?: AbortSignal) => Promise<Content>;
    readLocale: (
      request: ReadPluginLocaleRequest,
      signal?: AbortSignal,
    ) => Promise<PluginLocaleCatalog>;
    call: (request: CallPluginRequest, options?: { signal?: AbortSignal }) => Promise<PluginOutput>;
    invoke: (
      request: CallPluginRequest,
      options?: InvokePluginOptions,
    ) => MutationPromise<PluginOutput>;
    catalog: (
      request?: ListPluginCatalogRequest,
      signal?: AbortSignal,
    ) => AutoPagingPromise<Page<CatalogEntry>>;
    list: (
      request?: ListPluginsRequest,
      signal?: AbortSignal,
    ) => AutoPagingPromise<Page<PluginInstallation>>;
    install: (params: InstallPluginRequest) => MutationPromise<PluginInstallation>;
    stage: (params: StagePluginRequest) => MutationPromise<PluginInstallation>;
    select: (params: SelectPluginRequest) => MutationPromise<PluginInstallation>;
    setManagement: (params: SetPluginManagementRequest) => MutationPromise<PluginInstallation>;
    track: (params: SetPluginReleaseTrackingRequest) => MutationPromise<PluginInstallation>;
    configure: (params: ConfigurePluginRequest) => MutationPromise<PluginInstallation>;
    setEnabled: (params: SetPluginEnablementRequest) => MutationPromise<PluginInstallation>;
    uninstall: (params: UninstallPluginRequest) => MutationPromise<Removed>;
  };
  providers: {
    list: (query?: ListProvidersRequest, signal?: AbortSignal) => AutoPagingPromise<Page<Provider>>;
    update: (params: UpdateProviderRequest) => MutationPromise<Provider>;
    test: (query: TestProviderRequest, signal?: AbortSignal) => MutationPromise<Probe>;
  };
  models: {
    list: (query: ListModelsRequest, signal?: AbortSignal) => AutoPagingPromise<Page<ModelInfo>>;
    role: (params: GetModelRoleRequest, signal?: AbortSignal) => Promise<RoleModel>;
    setRole: (params: RoleModel) => MutationPromise<RoleModel>;
  };
  usage: {
    report: (params?: UsageReportRequest, signal?: AbortSignal) => AutoPagingPromise<UsageReport>;
  };
  goals: {
    get: (key: SessionKey, signal?: AbortSignal) => Promise<GoalSlot>;
    start: (params: StartGoalRequest, signal?: AbortSignal) => MutationPromise<Goal>;
    revise: (params: ReviseGoalRequest, signal?: AbortSignal) => MutationPromise<Goal>;
    clear: (params: GoalTarget, signal?: AbortSignal) => MutationPromise<GoalSlot>;
    stop: (params: GoalTarget, signal?: AbortSignal) => MutationPromise<Goal>;
    resume: (params: GoalTarget, signal?: AbortSignal) => MutationPromise<Goal>;
  };
  feedback: {
    record: (params: FeedbackRequest) => MutationPromise<Annotation>;
  };
  approval: {
    getMode: (signal?: AbortSignal) => Promise<Policy>;
    getSessionMode: (sessionId: SessionId, signal?: AbortSignal) => Promise<EffectiveMode>;
    setPlanMode: (request: SetPlanModeRequest) => MutationPromise<EffectiveMode>;
    setMode: (request: SetApprovalModeRequest) => MutationPromise<Policy>;
  };
  rules: {
    list: (params?: ListRulesRequest, signal?: AbortSignal) => AutoPagingPromise<RuleSet>;
    put: (params: PutRuleRequest) => MutationPromise<Rule>;
    remove: (params: RemoveRuleRequest) => MutationPromise<Removed>;
  };
}

function goalTarget({ sessionId, historyId, goalId, version }: GoalTarget): GoalTarget {
  return { sessionId, historyId, goalId, version };
}
export function createMethods(
  wire: WireCallPath,
  mutationJournal: WireCallPathOptions["mutationJournal"],
): Methods {
  const { call } = wire;

  const runCommands = createRunCommands(wire, mutationJournal);

  return {
    commands: {
      subscribePending: (notify) => mutationJournal.subscribePending(notify),
      get: (request, signal) => call("commands.get", request, { signal }),
      retire: (request, signal) => call("commands.retire", request, { signal }),
    },
    runtime: {
      describe: (signal) => call("runtime.describe", {}, { signal }),
      watch: createCatalogFeed(async (params, signal) => {
        const stream = streamCatalog(params, signal);
        const result = await callOrDispose(stream, () =>
          call(RUNTIME_WATCH_METHOD, params, { signal: stream.signal, observe: stream.observe }),
        );
        return { result, events: stream.events };
      }),
      pendingCommands: () => mutationJournal.pendingRuntimeCommands(),
      retryCommand: wire.retryCommand,
    },
    shells: {
      list: (request, signal) => call("shells.list", request, { signal }),
      watch: async (params, signal) => {
        const stream = streamShellOutput(params, signal);
        const result = await callOrDispose(stream, () =>
          call("shells.watch", params, {
            signal: stream.signal,
            observe: stream.observe,
          }),
        );
        return { result, events: stream.events };
      },
      stop: (params, signal) => call("shells.stop", params, { signal }),
      release: (params, signal) => call("shells.release", params, { signal }),
    },
    sessions: {
      list: (query, signal) => call("sessions.list", query ?? {}, { signal }),
      get: (sessionId, signal) => call("sessions.get", { sessionId }, { signal }),
      snapshot: (params, signal) => call("sessions.snapshot", params, { signal }),
      async watch(params, signal) {
        const stream = streamSession(params, signal);
        const result = await callOrDispose(stream, () =>
          call("sessions.watch", params, { signal: stream.signal, observe: stream.observe }),
        );
        return { result, events: stream.events };
      },
      create: (params, signal) => call("sessions.create", params ?? {}, { signal }),
      update: (params) => call("sessions.update", params),
      setDefaults: (params, signal) => call("sessions.setDefaults", params, { signal }),
      setFavorite: (params) => call("sessions.setFavorite", params),
      acknowledgeEffects: (params, signal) =>
        call("sessions.acknowledgeEffects", params, { signal }),
      delete: (target) => call("sessions.delete", target),
    },
    history: {
      preview: (input, signal) => call("history.preview", input, { signal }),
      operation: (input, signal) => call("history.operation", input, { signal }),
      fork: (review, signal) =>
        wire.openMutation(
          "history.fork",
          { preview: review.preview },
          (params, reservation, attempt) =>
            wire.dispatchCommand("history.fork", params, reservation, { signal: attempt }),
          { signal, reviewIntent: historyIntent(review.proposal) },
        ),
      pendingForks: (sessionId) =>
        mutationJournal.pendingReviews().flatMap((p) =>
          p.intent.kind === "fork" && p.intent.sessionId === sessionId
            ? [
                {
                  ...p,
                  recover: (signal?: AbortSignal) =>
                    wire.retryCommand("history.fork", p, p.request.params, signal),
                },
              ]
            : [],
        ),
      rollback: (review, signal, handoff) =>
        wire.openMutation(
          "history.rollback",
          { preview: review.preview },
          (params, reservation, attempt) =>
            wire.dispatchCommand("history.rollback", params, reservation, { signal: attempt }),
          { signal, reviewIntent: historyIntent(review.proposal, handoff === "composer") },
        ),
      pendingRollbacks: (sessionId) =>
        mutationJournal.pendingReviews().flatMap((p) =>
          p.intent.kind === "rollback" && p.intent.sessionId === sessionId
            ? [
                {
                  ...p,
                  recover: (signal?: AbortSignal) =>
                    wire.retryCommand("history.rollback", p, p.request.params, signal),
                },
              ]
            : [],
        ),
      export: (input, signal) => call("history.export", input, { signal }),
      previewRestore: (input, signal) => call("history.previewRestore", input, { signal }),
      pendingRestores: ({ sessionId, workspaceId, sha256 }) =>
        mutationJournal.pendingReviews().flatMap((p) =>
          p.intent.kind === "restore" &&
          p.intent.sessionId === sessionId &&
          p.intent.workspaceId === workspaceId &&
          p.intent.sha256 === sha256
            ? [
                {
                  ...p,
                  recover: (signal?: AbortSignal) =>
                    wire.retryCommand("history.restore", p, p.request.params, signal),
                },
              ]
            : [],
        ),
      restore: (review, signal) =>
        wire.openMutation(
          "history.restore",
          { preview: review.preview },
          (params, reservation, attempt) =>
            wire.dispatchCommand("history.restore", params, reservation, { signal: attempt }),
          { signal, reviewIntent: restoreIntent(review) },
        ),
    },
    projects: {
      background: (params, signal) => call("projects.background", params, { signal }),
      setBackground: (params, signal) => call("projects.setBackground", params, { signal }),
      list: (query, signal) => call("projects.list", query ?? {}, { signal }),
      get: (projectId, signal) => call("projects.get", { projectId }, { signal }),
      create: (params) => call("projects.create", params),
      update: (params) => call("projects.update", params),
    },
    trajectory: { list: (query, signal) => call("trajectory.list", query, { signal }) },
    changes: {
      list: (query, signal) => call("changes.list", query, { signal }),
      diff: (query, signal) => call("changes.diff", query, { signal }),
    },
    invocations: {
      attempts: (query, signal) => call("invocations.attempts", query, { signal }),
      list: (query, signal) => call("invocations.list", query, { signal }),
    },
    runs: {
      pendingStarts: runCommands.pendingStarts,
      recoverCommands: runCommands.recover,
      start: (params, signal) => runCommands.execute("runs.start", params, signal),
      respond: (params, signal) => runCommands.execute("runs.respond", params, signal),
      cancel: (request) => call("runs.cancel", request),
      steer: (params, signal) => runCommands.execute("runs.steer", params, signal),
      get: (request, signal) => call("runs.get", request, { signal }),
      list: (query, signal) => call("runs.list", query ?? {}, signal ? { signal } : undefined),
    },
    plans: {
      get: (request, signal) => call("plans.get", request, { signal }),
    },
    requests: {
      get: (params, signal) => call("requests.get", params, { signal }),
      openSet: (params, signal) => call("requests.openSet", params, { signal }),
      preview: (params, signal) => call("requests.preview", params, { signal }),
      list: (query, signal) => call("requests.list", query ?? {}, signal ? { signal } : undefined),
    },
    tools: {
      list: (params, signal) => call("tools.list", params ?? {}, { signal }),
      inspect: (params, signal) => call("tools.inspect", params, { signal }),
    },
    inputs: {
      get: (params, signal) => call("inputs.get", params, { signal }),
      list: (params, signal) => call("inputs.list", params, { signal }),
    },
    items: {
      result: (params, signal) => call("items.result", params, { signal }),
      results: (params, signal) => call("items.results", params, { signal }),
      get: (params, signal) => call("items.get", params, { signal }),
      list: (params, signal) => call("items.list", params, signal ? { signal } : undefined),
    },
    workspaces: {
      checkout: (query, signal) => call("workspaces.checkout", query, { signal }),
      resolve: (locator, signal) => call("workspaces.resolve", { locator }, { signal }),
      list: (query, signal) => call("workspaces.list", query ?? {}, { signal }),
    },
    files: {
      list: (request, signal) => call("files.list", request, { signal }),
      paths: (request, signal) => call("files.paths", request, { signal }),
      search: (request, signal) => call("files.search", request, { signal }),
      read: (request, signal) => call("files.read", request, { signal }),
    },
    tasks: {
      list: (request, signal) => call("tasks.list", request, { signal }),
      create: (request, signal) => call(CREATE_TASK_WORKTREE, request, { signal }),
      previewHandoff: (request, signal) => call("tasks.previewHandoff", request, { signal }),
      handoff: (request, signal) => call(APPLY_WORKTREE_HANDOFF, request, { signal }),
      release: (request, signal) => call(RELEASE_TASK_WORKTREE, request, { signal }),
      pendingCommands: () =>
        mutationJournal.pendingWorktreeCommands().map(({ request, ...identity }) => {
          switch (request.method) {
            case CREATE_TASK_WORKTREE:
              return {
                operation: "create",
                retry: (signal) =>
                  wire.retryCommand(request.method, identity, request.params, signal),
              };
            case APPLY_WORKTREE_HANDOFF:
              return {
                operation: "apply",
                retry: (signal) =>
                  wire.retryCommand(request.method, identity, request.params, signal),
              };
            case RELEASE_TASK_WORKTREE:
              return {
                operation: "release",
                retry: (signal) =>
                  wire.retryCommand(request.method, identity, request.params, signal),
              };
          }
        }),
    },

    hooks: {
      list: (request, signal) => call("hooks.list", request, { signal }),
      setTrust: (request) => call("hooks.setTrust", request),
    },
    guidance: {
      list: (request, signal) => call("guidance.list", request, { signal }),
    },
    skills: {
      discover: (q, signal) => call("skills.discover", q, { signal }),
      get: (q, signal) => call("skills.get", q, { signal }),
      library: (q, signal) => call("skills.library", q ?? {}, { signal }),
      proposals: (q, signal) => call("skills.proposals", q, { signal }),
      review: (request) => call("skills.review", request),
      setState: (request) => call("skills.setState", request),
    },
    host: {
      openRealm: (request, { idempotencyKey, signal }) =>
        wire.callDirect("host.openRealm", request, { idempotencyKey, signal }),
      acquire: (request, { idempotencyKey, credential, signal }) =>
        wire.callDirect("host.acquire", request, {
          idempotencyKey,
          realmCredential: credential,
          signal,
        }),
      seal: (request, { idempotencyKey, credential, signal }) =>
        wire.callDirect("host.seal", request, {
          idempotencyKey,
          realmCredential: credential,
          signal,
        }),
      executables: (query, signal) => call("host.executables", query ?? {}, { signal }),
    },
    mcp: {
      servers: (request, signal) => call("mcp.servers", request ?? {}, { signal }),
      create: (request, signal) => call("mcp.create", request, { signal }),
      update: (request, signal) => call("mcp.update", request, { signal }),
      delete: (request, signal) => call("mcp.delete", request, { signal }),
      test: (request, signal) => call("mcp.test", request, { signal }),
      tools: (request, signal) => call("mcp.tools", request ?? {}, { signal }),
      exposure: (request, signal) => call("mcp.exposure", request, { signal }),
      setExposure: (request, signal) => call("mcp.setExposure", request, { signal }),
      reconnect: (request, signal) => call("mcp.reconnect", request, { signal }),
      authorize: (request, signal) => call("mcp.authorize", request, { signal }),
      authorization: (request, signal) => call("mcp.authorization", request, { signal }),
    },
    bindings: {
      roles: (request, signal) => call("bindings.roles", request ?? {}, { signal }),
      choose: (request, signal) => call("bindings.choose", request, { signal }),
      compositions: (request, signal) => call("bindings.compositions", request ?? {}, { signal }),
      compose: (request, signal) => call("bindings.compose", request, { signal }),
      resolve: (request, signal) => call("bindings.resolve", request, { signal }),
      point: (request, signal) => call("bindings.point", request, { signal }),
    },
    plugins: {
      retention: (request, signal) => call("plugins.retention", request ?? {}, { signal }),
      commands: () =>
        mutationJournal
          .pluginCommands()
          .map((command) =>
            command.state === "recoverable" ? pluginCommandRecovery(command, wire) : command,
          ),
      commandsVersion: mutationJournal.pluginCommandsVersion,
      subscribeCommands: mutationJournal.subscribePluginCommands,
      observeRecovery: mutationJournal.observePluginRecovery,
      queryStream: (request, consume, decode, signal) =>
        queryPluginStream(wire, request, consume, decode, signal),
      stream: (intent, input, prepare, consume, decode, signal) =>
        callPluginStream(wire, intent, input, prepare, consume, decode, signal),
      command: (intent, input, prepare, decode, signal) =>
        callPluginCommand(wire, intent, input, prepare, decode, signal),
      contract: (request, signal) => call("plugins.contract", request, { signal }),
      release: (request, signal) => call("plugins.release", request, { signal }),
      asset: (request, signal) => call("plugins.asset", request, { signal }),
      readLocale: (request, signal) => call("plugins.locale", request, { signal }),
      call: (request, options) =>
        wire
          .callDirect("plugins.call", request, { signal: options?.signal })
          .catch((error: unknown) => {
            throw pluginError(error, request);
          }),
      invoke: (request, options) => invokePluginCommand(wire, request, options),
      catalog: (request, signal) => call("plugins.catalog", request ?? {}, { signal }),
      list: (request, signal) => call("plugins.list", request ?? {}, { signal }),
      install: (params) => call("plugins.install", params),
      stage: (params) => call("plugins.stage", params),
      select: (params) => call("plugins.select", params),
      setManagement: (params) => call("plugins.setManagement", params),
      track: (params) => call("plugins.track", params),
      configure: (params) => call("plugins.configure", params),
      setEnabled: (params) => call("plugins.setEnabled", params),
      uninstall: (params) => call("plugins.uninstall", params),
    },
    providers: {
      list: (query, signal) => call("providers.list", query ?? {}, { signal }),
      update: (params) => call("providers.update", params),
      test: (query, signal) => call("providers.test", query, { signal }),
    },
    models: {
      list: (query, signal) => call("models.list", query, { signal }),
      role: (params, signal) => call("models.role", params, { signal }),
      setRole: (params) => call("models.setRole", params),
    },
    usage: {
      report: (params, signal) => call("usage.report", params ?? {}, { signal }),
    },
    goals: {
      get: (params, signal) => call("goals.get", params, { signal }),
      start: (params, signal) =>
        call(
          "goals.start",
          params.replace ? { ...params, replace: goalTarget(params.replace) } : params,
          { signal },
        ),
      revise: (params, signal) =>
        call("goals.revise", { ...goalTarget(params), objective: params.objective }, { signal }),
      clear: (params, signal) => call("goals.clear", goalTarget(params), { signal }),
      stop: (params, signal) => call("goals.stop", goalTarget(params), { signal }),
      resume: (params, signal) => call("goals.resume", goalTarget(params), { signal }),
    },
    feedback: {
      record: (params) => call("feedback.record", params),
    },
    approval: {
      getMode: (signal) => call("policy.get", {}, { signal }),
      getSessionMode: (sessionId, signal) => call("policy.effective", { sessionId }, { signal }),
      setPlanMode: (request) => call("policy.setPlanMode", request),
      setMode: (request) => call("policy.setMode", request),
    },
    rules: {
      list: (params, signal) => call("rules.list", params ?? {}, { signal }),
      put: (params) => call("rules.put", params),
      remove: (params) => call("rules.remove", params),
    },
  };
}
