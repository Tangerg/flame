import {
  invokePluginCommand,
  type InvokePluginOptions,
  callPluginCommand,
  pluginCommand,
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
  BackendStatus,
  RestartBackendRequest,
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
  PutRuleRequest,
  RuleTarget,
  ModelCall,
  GetModelCallRequest,
  Annotation,
  Changes,
  ListChangesRequest,
  WorkspaceRequest,
  Checkout,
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
  CompactSessionRequest,
  CompactionStarted,
  SessionContext,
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
  DiscoverResponse,
  GetModelRoleRequest,
  Rule,
  ListRulesRequest,
  ListFilePathsRequest,
  ListFilesRequest,
  ListItemsRequest,
  ListResultsRequest,
  ResultOrigins,
  ResultOriginsRequest,
  ResultRecord,
  ListRequestsRequest,
  GetRequestRequest,
  PreviewRequest,
  ApprovalPreview,
  Request,
  Started,
  Responded,
  RespondRunRequest,
  InputRecord,
  GetInputRequest,
  Tool,
  ToolSwitch,
  InspectToolRequest,
  ListToolsRequest,
  Diagnostic,
  GetItemRequest,
  Item,
  ItemPage,
  Delivery,
  GetSessionSnapshotRequest,
  WatchSessionRequest,
  ListRunsRequest,
  ListSessionsRequest,
  ListProjectsRequest,
  ListTrajectoryRequest,
  MCPServer,
  MCPStatus,
  PageQuery,
  Executable,
  ListMCPServersRequest,
  MCPServerTarget,
  MCPAuthDetail,
  MCPAuthorization,
  MCPAuthorizationRequest,
  ListMCPResourcesRequest,
  MCPResources,
  ReadMCPResourceRequest,
  MCPResourceContents,
  MCPServerDraft,
  TestMCPServerRequest,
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
  ShellEvent,
  SessionEvent,
  CatalogEvent,
} from "@flame/runtime-client/wire";
import type { MutationPromise } from "./mutation";
import type { WireCallPath, WireCallPathOptions } from "./wireCallPath";
import type { SessionId } from "./ids";
import {
  streamCatalog,
  streamShellOutput,
  streamSession,
  openWatch,
  type StreamingResult,
} from "./stream";
import { createCatalogFeed } from "./catalogFeed";
import { MutationJournalOwnershipError } from "./mutationJournalErrors";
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

import { createRunCommands, type RunCommandRecovery } from "./runCommands";

const worktreeOperations = {
  [CREATE_TASK_WORKTREE]: "create",
  [APPLY_WORKTREE_HANDOFF]: "apply",
  [RELEASE_TASK_WORKTREE]: "release",
} as const;

type WorktreeCommandRecovery = {
  readonly operation: (typeof worktreeOperations)[keyof typeof worktreeOperations];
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

/** Runtime operations grouped by the resource they act on. */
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
      request?: ListSessionsRequest,
      signal?: AbortSignal,
    ) => AutoPagingPromise<Page<SessionCard>>;
    get: (sessionId: SessionId, signal?: AbortSignal) => Promise<SessionInfo>;
    watch: (
      request: WatchSessionRequest,
      signal?: AbortSignal,
    ) => Promise<StreamingResult<SessionView, SessionEvent>>;
    snapshot: (request: GetSessionSnapshotRequest, signal?: AbortSignal) => Promise<SessionView>;
    create: (request?: CreateSessionRequest, signal?: AbortSignal) => MutationPromise<SessionInfo>;
    setDefaults: (
      request: SetSessionDefaultsRequest,
      signal?: AbortSignal,
    ) => MutationPromise<SessionDefaults>;
    setFavorite: (request: SetFavoriteRequest) => MutationPromise<Preferences>;
    acknowledgeEffects: (
      request: AcknowledgeEffectsRequest,
      signal?: AbortSignal,
    ) => MutationPromise<AcknowledgedEffects>;
    context: (sessionId: SessionId, signal?: AbortSignal) => Promise<SessionContext>;
    compact: (
      request: CompactSessionRequest,
      signal?: AbortSignal,
    ) => MutationPromise<CompactionStarted>;
    update: (request: UpdateSessionRequest) => MutationPromise<Session>;
    delete: (request: DeleteSessionRequest) => MutationPromise<Removed>;
  };
  history: {
    preview: (request: HistoryProposal, signal?: AbortSignal) => Promise<HistoryPreview>;
    operation: (request: HistoryOperationRequest, signal?: AbortSignal) => Promise<Maintenance>;
    fork: (review: HistoryPreview, signal?: AbortSignal) => MutationPromise<Forked>;
    pendingForks(sessionId: string): PendingReview<Forked>[];
    rollback: (
      review: HistoryPreview,
      signal?: AbortSignal,
      handoff?: "composer",
    ) => MutationPromise<RollbackResult>;
    pendingRollbacks(sessionId: string): PendingReview<RollbackResult>[];
    export: (request: ExportHistoryRequest, signal?: AbortSignal) => MutationPromise<Exported>;
    previewRestore: (
      request: PreviewRestoreRequest,
      signal?: AbortSignal,
    ) => Promise<RestorePreview>;
    pendingRestores(
      source: Pick<RestorePreview, "sessionId" | "sha256" | "workspaceId">,
    ): PendingReview<Restored>[];
    restore: (review: RestorePreview, signal?: AbortSignal) => MutationPromise<Restored>;
  };
  projects: {
    background: (request: GetBackgroundRequest, signal?: AbortSignal) => Promise<Background>;
    setBackground: (
      request: SetBackgroundPolicyRequest,
      signal?: AbortSignal,
    ) => MutationPromise<BackgroundPolicy>;
    list: (request?: ListProjectsRequest, signal?: AbortSignal) => AutoPagingPromise<Page<Project>>;
    get: (projectId: string, signal?: AbortSignal) => Promise<Project>;
    create: (request: CreateProjectRequest) => MutationPromise<Project>;
    update: (request: UpdateProjectRequest) => MutationPromise<Project>;
  };
  trajectory: {
    list: (request: ListTrajectoryRequest, signal?: AbortSignal) => AutoPagingPromise<Page<Trace>>;
  };
  changes: {
    list: (request: ListChangesRequest, signal?: AbortSignal) => AutoPagingPromise<Changes>;
    diff: (request: GetDiffRequest, signal?: AbortSignal) => Promise<Diff>;
  };
  modelCalls: {
    get: (request: GetModelCallRequest, signal?: AbortSignal) => Promise<ModelCall>;
  };
  runs: {
    pendingStarts: ReturnType<typeof createRunCommands>["pendingStarts"];
    recoverCommands: (signal?: AbortSignal, sessionId?: string) => Promise<RunCommandRecovery[]>;
    start: (request: StartRunRequest, signal?: AbortSignal) => MutationPromise<Started>;
    respond: (request: RespondRunRequest, signal?: AbortSignal) => MutationPromise<Responded>;
    cancel: (request: CancelRunRequest, signal?: AbortSignal) => MutationPromise<Cancellation>;
    steer: (request: SteerRunRequest, signal?: AbortSignal) => MutationPromise<Delivery>;
    get: (request: GetRunRequest, signal?: AbortSignal) => Promise<RunDetail>;
    list: (request?: ListRunsRequest, signal?: AbortSignal) => AutoPagingPromise<Page<Run>>;
  };
  requests: {
    list: (request?: ListRequestsRequest, signal?: AbortSignal) => AutoPagingPromise<Page<Request>>;
    get: (request: GetRequestRequest, signal?: AbortSignal) => Promise<Request>;
    preview: (request: PreviewRequest, signal?: AbortSignal) => Promise<ApprovalPreview>;
  };
  tools: {
    list: (request?: ListToolsRequest, signal?: AbortSignal) => AutoPagingPromise<Page<Tool>>;
    setEnabled: (request: ToolSwitch) => MutationPromise<ToolSwitch>;
    inspect: (request: InspectToolRequest, signal?: AbortSignal) => Promise<Diagnostic>;
  };
  inputs: {
    get: (request: GetInputRequest, signal?: AbortSignal) => Promise<InputRecord>;
  };
  items: {
    get: (request: GetItemRequest, signal?: AbortSignal) => Promise<Item>;
    list: (request: ListItemsRequest, signal?: AbortSignal) => AutoPagingPromise<ItemPage>;
    result: (request: GetItemRequest, signal?: AbortSignal) => Promise<ResultRecord>;
    resultOrigins: (request: ResultOriginsRequest, signal?: AbortSignal) => Promise<ResultOrigins>;
    results: (
      request: ListResultsRequest,
      signal?: AbortSignal,
    ) => AutoPagingPromise<Page<ResultRecord>>;
  };
  workspaces: {
    checkout: (request: WorkspaceRequest, signal?: AbortSignal) => Promise<Checkout | null>;
    resolve: (locator: Locator, signal?: AbortSignal) => Promise<Workspace>;
    list: (
      request?: ListWorkspacesRequest,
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
  skills: {
    discover: (
      request: DiscoverSkillsRequest,
      signal?: AbortSignal,
    ) => AutoPagingPromise<Discovered>;
    get: (request: SkillDetailRequest, signal?: AbortSignal) => Promise<SkillDetail>;
    library: (
      request?: ListManagedSkillsRequest,
      signal?: AbortSignal,
    ) => AutoPagingPromise<Page<ManagedSkill>>;
    proposals: (
      request: ListSkillProposalsRequest,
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
    executables: (request?: PageQuery, signal?: AbortSignal) => AutoPagingPromise<Page<Executable>>;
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
    reconnect: (request: MCPServerTarget, signal?: AbortSignal) => MutationPromise<MCPServer>;
    authorize: (
      request: MCPServerTarget,
      signal?: AbortSignal,
    ) => MutationPromise<MCPAuthorization>;
    authorization: (
      request: MCPAuthorizationRequest,
      signal?: AbortSignal,
    ) => Promise<MCPAuthDetail>;
    resources: (request: ListMCPResourcesRequest, signal?: AbortSignal) => Promise<MCPResources>;
    readResource: (
      request: ReadMCPResourceRequest,
      signal?: AbortSignal,
    ) => Promise<MCPResourceContents>;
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
    install: (
      request: InstallPluginRequest,
      signal?: AbortSignal,
    ) => MutationPromise<PluginInstallation>;
    stage: (
      request: StagePluginRequest,
      signal?: AbortSignal,
    ) => MutationPromise<PluginInstallation>;
    select: (
      request: SelectPluginRequest,
      signal?: AbortSignal,
    ) => MutationPromise<PluginInstallation>;
    setManagement: (
      request: SetPluginManagementRequest,
      signal?: AbortSignal,
    ) => MutationPromise<PluginInstallation>;
    track: (
      request: SetPluginReleaseTrackingRequest,
      signal?: AbortSignal,
    ) => MutationPromise<PluginInstallation>;
    configure: (
      request: ConfigurePluginRequest,
      signal?: AbortSignal,
    ) => MutationPromise<PluginInstallation>;
    setEnabled: (
      request: SetPluginEnablementRequest,
      signal?: AbortSignal,
    ) => MutationPromise<PluginInstallation>;
    uninstall: (request: UninstallPluginRequest, signal?: AbortSignal) => MutationPromise<Removed>;
  };
  backends: {
    list: (request?: PageQuery, signal?: AbortSignal) => AutoPagingPromise<Page<BackendStatus>>;
    restart: (
      request: RestartBackendRequest,
      signal?: AbortSignal,
    ) => MutationPromise<BackendStatus>;
  };
  providers: {
    list: (
      request?: ListProvidersRequest,
      signal?: AbortSignal,
    ) => AutoPagingPromise<Page<Provider>>;
    update: (request: UpdateProviderRequest) => MutationPromise<Provider>;
    test: (request: TestProviderRequest, signal?: AbortSignal) => MutationPromise<Probe>;
  };
  models: {
    list: (request: ListModelsRequest, signal?: AbortSignal) => AutoPagingPromise<Page<ModelInfo>>;
    role: (request: GetModelRoleRequest, signal?: AbortSignal) => Promise<RoleModel>;
    setRole: (request: RoleModel) => MutationPromise<RoleModel>;
  };
  usage: {
    report: (request?: UsageReportRequest, signal?: AbortSignal) => AutoPagingPromise<UsageReport>;
  };
  goals: {
    get: (request: SessionKey, signal?: AbortSignal) => Promise<GoalSlot>;
    start: (request: StartGoalRequest, signal?: AbortSignal) => MutationPromise<Goal>;
    revise: (request: ReviseGoalRequest, signal?: AbortSignal) => MutationPromise<Goal>;
    clear: (request: GoalTarget, signal?: AbortSignal) => MutationPromise<GoalSlot>;
    stop: (request: GoalTarget, signal?: AbortSignal) => MutationPromise<Goal>;
    resume: (request: GoalTarget, signal?: AbortSignal) => MutationPromise<Goal>;
  };
  feedback: {
    record: (request: FeedbackRequest) => MutationPromise<Annotation>;
    retry: (key: string, request: FeedbackRequest) => MutationPromise<Annotation>;
  };
  approval: {
    getMode: (signal?: AbortSignal) => Promise<Policy>;
    getSessionMode: (sessionId: SessionId, signal?: AbortSignal) => Promise<EffectiveMode>;
    setPlanMode: (request: SetPlanModeRequest) => MutationPromise<EffectiveMode>;
    setMode: (request: SetApprovalModeRequest) => MutationPromise<Policy>;
  };
  rules: {
    list: (request?: ListRulesRequest, signal?: AbortSignal) => AutoPagingPromise<Page<Rule>>;
    put: (request: PutRuleRequest) => MutationPromise<Rule>;
    remove: (request: RuleTarget) => MutationPromise<Removed>;
  };
}

function goalTarget({ sessionId, historyId, goalId, version }: GoalTarget): GoalTarget {
  return { sessionId, historyId, goalId, version };
}
/** Bind Runtime operations to one client and its command journal. */
export function createMethods(
  wire: WireCallPath,
  mutationJournal: WireCallPathOptions["mutationJournal"],
): Methods {
  const { call } = wire;

  const runCommands = createRunCommands(wire, mutationJournal);

  type ConfirmationMethod = `history.${ReviewIntent["kind"]}`;
  function confirm<M extends ConfirmationMethod>(
    method: M,
    { preview }: HistoryPreview | RestorePreview,
    reviewIntent: ReviewIntent,
    signal?: AbortSignal,
  ) {
    return wire.openMutation(
      method,
      { preview },
      (params, attempt) => wire.dispatchCommand(method, params, attempt),
      { signal, reviewIntent },
    );
  }

  const pendingReview = <M extends ConfirmationMethod>(
    method: M,
    pending: ReturnType<typeof mutationJournal.pendingReviews>[number],
  ) => ({
    idempotencyKey: pending.idempotencyKey,
    intent: pending.intent,
    acknowledge: pending.acknowledge,
    recover: (signal?: AbortSignal) =>
      wire.retryCommand(method, pending, pending.confirmation, signal),
  });

  return {
    commands: {
      subscribePending: (notify) => mutationJournal.subscribePending(notify),
      get: (request, signal) => call("commands.get", request, signal),
      retire: (request, signal) => call("commands.retire", request, signal),
    },
    runtime: {
      describe: (signal) => call("runtime.describe", {}, signal),
      watch: createCatalogFeed((request, signal) =>
        openWatch(wire.callDirect, RUNTIME_WATCH_METHOD, request, streamCatalog(signal)),
      ),
      pendingCommands: () => mutationJournal.pendingRuntimeCommands(),
      retryCommand: wire.retryCommand,
    },
    shells: {
      list: (request, signal) => call("shells.list", request, signal),
      watch: (request, signal) =>
        openWatch(wire.callDirect, "shells.watch", request, streamShellOutput(signal)),
      stop: (request, signal) => call("shells.stop", request, signal),
      release: (request, signal) => call("shells.release", request, signal),
    },
    sessions: {
      list: (request, signal) => call("sessions.list", request ?? {}, signal),
      get: (sessionId, signal) => call("sessions.get", { sessionId }, signal),
      snapshot: (request, signal) => call("sessions.snapshot", request, signal),
      watch: (request, signal) =>
        openWatch(wire.callDirect, "sessions.watch", request, streamSession(signal)),
      create: (request, signal) => call("sessions.create", request ?? {}, signal),
      update: (request) => call("sessions.update", request),
      setDefaults: (request, signal) => call("sessions.setDefaults", request, signal),
      setFavorite: (request) => call("sessions.setFavorite", request),
      acknowledgeEffects: (request, signal) => call("sessions.acknowledgeEffects", request, signal),
      context: (sessionId, signal) => call("sessions.context", { sessionId }, signal),
      compact: (request, signal) => call("sessions.compact", request, signal),
      delete: (request) => call("sessions.delete", request),
    },
    history: {
      preview: (request, signal) => call("history.preview", request, signal),
      operation: (request, signal) => call("history.operation", request, signal),
      fork: (review, signal) =>
        confirm("history.fork", review, historyIntent(review.proposal), signal),
      pendingForks: (sessionId) =>
        mutationJournal
          .pendingReviews()
          .flatMap((p) =>
            p.intent.kind === "fork" && p.intent.sessionId === sessionId
              ? [pendingReview("history.fork", p)]
              : [],
          ),
      rollback: (review, signal, handoff) =>
        confirm(
          "history.rollback",
          review,
          historyIntent(review.proposal, handoff === "composer"),
          signal,
        ),
      pendingRollbacks: (sessionId) =>
        mutationJournal
          .pendingReviews()
          .flatMap((p) =>
            p.intent.kind === "rollback" && p.intent.sessionId === sessionId
              ? [pendingReview("history.rollback", p)]
              : [],
          ),
      export: (request, signal) => call("history.export", request, signal),
      previewRestore: (request, signal) => call("history.previewRestore", request, signal),
      pendingRestores: ({ sessionId, workspaceId, sha256 }) =>
        mutationJournal
          .pendingReviews()
          .flatMap((p) =>
            p.intent.kind === "restore" &&
            p.intent.sessionId === sessionId &&
            p.intent.workspaceId === workspaceId &&
            p.intent.sha256 === sha256
              ? [pendingReview("history.restore", p)]
              : [],
          ),
      restore: (review, signal) =>
        confirm("history.restore", review, restoreIntent(review), signal),
    },
    projects: {
      background: (request, signal) => call("projects.background", request, signal),
      setBackground: (request, signal) => call("projects.setBackground", request, signal),
      list: (request, signal) => call("projects.list", request ?? {}, signal),
      get: (projectId, signal) => call("projects.get", { projectId }, signal),
      create: (request) => call("projects.create", request),
      update: (request) => call("projects.update", request),
    },
    trajectory: { list: (request, signal) => call("trajectory.list", request, signal) },
    changes: {
      list: (request, signal) => call("changes.list", request, signal),
      diff: (request, signal) => call("changes.diff", request, signal),
    },
    modelCalls: {
      get: (request, signal) => call("modelCalls.get", request, signal),
    },
    runs: {
      pendingStarts: runCommands.pendingStarts,
      recoverCommands: runCommands.recover,
      start: (request, signal) => runCommands.execute("runs.start", request, signal),
      respond: (request, signal) => runCommands.execute("runs.respond", request, signal),
      cancel: (request, signal) => call("runs.cancel", request, signal),
      steer: (request, signal) => runCommands.execute("runs.steer", request, signal),
      get: (request, signal) => call("runs.get", request, signal),
      list: (request, signal) => call("runs.list", request ?? {}, signal),
    },
    requests: {
      get: (request, signal) => call("requests.get", request, signal),
      preview: (request, signal) => call("requests.preview", request, signal),
      list: (request, signal) => call("requests.list", request ?? {}, signal),
    },
    tools: {
      list: (request, signal) => call("tools.list", request ?? {}, signal),
      setEnabled: (request) => call("tools.setEnabled", request),
      inspect: (request, signal) => call("tools.inspect", request, signal),
    },
    inputs: {
      get: (request, signal) => call("inputs.get", request, signal),
    },
    items: {
      result: (request, signal) => call("items.result", request, signal),
      resultOrigins: (request, signal) => call("items.resultOrigins", request, signal),
      results: (request, signal) => call("items.results", request, signal),
      get: (request, signal) => call("items.get", request, signal),
      list: (request, signal) => call("items.list", request, signal),
    },
    workspaces: {
      checkout: (request, signal) => call("workspaces.checkout", request, signal),
      resolve: (locator, signal) => call("workspaces.resolve", { locator }, signal),
      list: (request, signal) => call("workspaces.list", request ?? {}, signal),
    },
    files: {
      list: (request, signal) => call("files.list", request, signal),
      paths: (request, signal) => call("files.paths", request, signal),
      search: (request, signal) => call("files.search", request, signal),
      read: (request, signal) => call("files.read", request, signal),
    },
    tasks: {
      list: (request, signal) => call("tasks.list", request, signal),
      create: (request, signal) => call(CREATE_TASK_WORKTREE, request, signal),
      previewHandoff: (request, signal) => call("tasks.previewHandoff", request, signal),
      handoff: (request, signal) => call(APPLY_WORKTREE_HANDOFF, request, signal),
      release: (request, signal) => call(RELEASE_TASK_WORKTREE, request, signal),
      pendingCommands: () =>
        mutationJournal.pendingWorktreeCommands().map(({ request, ...identity }) => ({
          operation: worktreeOperations[request.method],
          retry: (signal) => wire.retryCommand(request.method, identity, request.params, signal),
        })),
    },

    hooks: {
      list: (request, signal) => call("hooks.list", request, signal),
      setTrust: (request) => call("hooks.setTrust", request),
    },
    skills: {
      discover: (request, signal) => call("skills.discover", request, signal),
      get: (request, signal) => call("skills.get", request, signal),
      library: (request, signal) => call("skills.library", request ?? {}, signal),
      proposals: (request, signal) => call("skills.proposals", request, signal),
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
      executables: (request, signal) => call("host.executables", request ?? {}, signal),
    },
    mcp: {
      servers: (request, signal) => call("mcp.servers", request ?? {}, signal),
      create: (request, signal) => call("mcp.create", request, signal),
      update: (request, signal) => call("mcp.update", request, signal),
      delete: (request, signal) => call("mcp.delete", request, signal),
      test: (request, signal) => call("mcp.test", request, signal),
      reconnect: (request, signal) => call("mcp.reconnect", request, signal),
      authorize: (request, signal) => call("mcp.authorize", request, signal),
      authorization: (request, signal) => call("mcp.authorization", request, signal),
      resources: (request, signal) => call("mcp.resources", request, signal),
      readResource: (request, signal) => call("mcp.readResource", request, signal),
    },
    bindings: {
      roles: (request, signal) => call("bindings.roles", request ?? {}, signal),
      choose: (request, signal) => call("bindings.choose", request, signal),
      compositions: (request, signal) => call("bindings.compositions", request ?? {}, signal),
      compose: (request, signal) => call("bindings.compose", request, signal),
      resolve: (request, signal) => call("bindings.resolve", request, signal),
      point: (request, signal) => call("bindings.point", request, signal),
    },
    plugins: {
      retention: (request, signal) => call("plugins.retention", request ?? {}, signal),
      commands: () =>
        mutationJournal.pluginCommands().map((command) => pluginCommand(command, wire)),
      commandsVersion: mutationJournal.pluginCommandsVersion,
      subscribeCommands: mutationJournal.subscribePluginCommands,
      observeRecovery: mutationJournal.observePluginRecovery,
      queryStream: (request, consume, decode, signal) =>
        queryPluginStream(wire, request, consume, decode, signal),
      stream: (intent, input, prepare, consume, decode, signal) =>
        callPluginStream(wire, intent, input, prepare, consume, decode, signal),
      command: (intent, input, prepare, decode, signal) =>
        callPluginCommand(wire, intent, input, prepare, decode, signal),
      contract: (request, signal) => call("plugins.contract", request, signal),
      release: (request, signal) => call("plugins.release", request, signal),
      asset: (request, signal) => call("plugins.asset", request, signal),
      readLocale: (request, signal) => call("plugins.locale", request, signal),
      call: (request, options) =>
        wire.callDirect("plugins.call", request, { signal: options?.signal }),
      invoke: (request, options) => invokePluginCommand(wire, request, options),
      catalog: (request, signal) => call("plugins.catalog", request ?? {}, signal),
      list: (request, signal) => call("plugins.list", request ?? {}, signal),
      install: (request, signal) => call("plugins.install", request, signal),
      stage: (request, signal) => call("plugins.stage", request, signal),
      select: (request, signal) => call("plugins.select", request, signal),
      setManagement: (request, signal) => call("plugins.setManagement", request, signal),
      track: (request, signal) => call("plugins.track", request, signal),
      configure: (request, signal) => call("plugins.configure", request, signal),
      setEnabled: (request, signal) => call("plugins.setEnabled", request, signal),
      uninstall: (request, signal) => call("plugins.uninstall", request, signal),
    },
    backends: {
      list: (request, signal) => call("backends.list", request ?? {}, signal),
      restart: (request, signal) => call("backends.restart", request, signal),
    },
    providers: {
      list: (request, signal) => call("providers.list", request ?? {}, signal),
      update: (request) => call("providers.update", request),
      test: (request, signal) => call("providers.test", request, signal),
    },
    models: {
      list: (request, signal) => call("models.list", request, signal),
      role: (request, signal) => call("models.role", request, signal),
      setRole: (request) => call("models.setRole", request),
    },
    usage: {
      report: (request, signal) => call("usage.report", request ?? {}, signal),
    },
    goals: {
      get: (request, signal) => call("goals.get", request, signal),
      start: (request, signal) =>
        call(
          "goals.start",
          request.replace ? { ...request, replace: goalTarget(request.replace) } : request,
          signal,
        ),
      revise: (request, signal) =>
        call("goals.revise", { ...goalTarget(request), objective: request.objective }, signal),
      clear: (request, signal) => call("goals.clear", goalTarget(request), signal),
      stop: (request, signal) => call("goals.stop", goalTarget(request), signal),
      resume: (request, signal) => call("goals.resume", goalTarget(request), signal),
    },
    feedback: {
      record: (request) => call("feedback.record", request),
      retry: (key, request) => {
        const original = mutationJournal
          .pendingRuntimeCommands()
          .find((entry) => entry.method === "feedback.record" && entry.idempotencyKey === key);
        if (!original) {
          throw new MutationJournalOwnershipError("Feedback is not pending for this client");
        }
        return wire.retryCommand("feedback.record", original, request);
      },
    },
    approval: {
      getMode: (signal) => call("policy.get", {}, signal),
      getSessionMode: (sessionId, signal) => call("policy.effective", { sessionId }, signal),
      setPlanMode: (request) => call("policy.setPlanMode", request),
      setMode: (request) => call("policy.setMode", request),
    },
    rules: {
      list: (request, signal) => call("rules.list", request ?? {}, signal),
      put: (request) => call("rules.put", request),
      remove: (request) => call("rules.remove", request),
    },
  };
}
