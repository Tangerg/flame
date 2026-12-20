import { callPluginCommand, pluginCommandRecovery, type PluginCommand } from "./pluginCommand";
import { callPluginStream, queryPluginStream } from "./pluginStream";
import type {
  OpenPluginBrowserRealmRequest,
  PluginBrowserRetention,
  PluginBrowserSession,
  AcquirePluginComponentRequest,
  ClosePluginBrowserRealmRequest,
  PluginBrowserUseGrant,
  ReadPluginResourceRequest,
  ReadPluginLocaleRequest,
  PluginLocaleCatalog,
  PluginResource,
  CallPluginRequest,
  PluginCommandRequest,
  GetCommandRequest,
  CommandLookup,
  RetireCommandRequest,
  Retirement,
  CallPluginResponse,
  ResolvePluginPointRequest,
  PluginPointBinding,
  ResolveBindingsRequest,
  ReleaseID,
  GetPluginContractRequest,
  ContractDoc,
  Release,
  Resolved,
  PluginProviderSelection,
  SelectPluginProviderRequest,
  PluginComposition,
  SetPluginCompositionRequest,
  PluginInstallation,
  PluginEnablement,
  InstallPluginRequest,
  StagePluginRequest,
  PluginReleaseRef,
  PluginReleaseTracking,
  SetPluginReleaseTrackingRequest,
  ConfigurePluginRequest,
  SetPluginEnablementRequest,
  MCPDirectoryTarget,
  MCPServerID,
  MCPToolExposure,
  SetMCPToolExposureRequest,
  PutRuleRequest,
  RemoveRuleRequest,
} from "./generated/wire.generated";
import type { RpcCallOptions } from "./client";
import { type MutationPromise } from "./mutation";
import type { WireCall, WireCallPath, WireCallPathOptions } from "./wireCallPath";
import type { SessionId } from "./ids";
import type {
  ModelInvocation,
  ListModelInvocationsRequest,
  ListModelEndpointsRequest,
  ModelEndpointInvocation,
  SetApprovalModeRequest,
  SetPlanModeRequest,
  Policy,
  EffectiveMode,
  Cancellation,
  CancelRunRequest,
  SteerRunRequest,
  MCPServerCandidate,
  UpdateProviderRequest,
  UpdateGoalRequest,
  CreateSessionRequest,
  DeleteSessionRequest,
  Removed,
  CreateProjectRequest,
  Diff,
  ExportFormat,
  ExportSessionResponse,
  ExportTrajectoryRequest,
  ExportTrajectoryResponse,
  FeedbackRequest,
  FileContent,
  FileListPage,
  ForkSessionRequest,
  PreviewSessionForkRequest,
  SessionForkPreview,
  GetDiffRequest,
  HooksListResult,
  ImportSessionResponse,
  DiscoverResponse,
  GetModelRoleRequest,
  Rule,
  RuleSet,
  ListRulesRequest,
  ListFilesRequest,
  ListItemsRequest, ListResultsRequest,ResultRecord,
  ListRequestsRequest,GetRequestRequest,OpenSetRequest,PreviewRequest,AnswerSet,ApprovalPreview,Request,Started,Responded,RespondRunRequest,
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
  ListSessionTrajectoryRequest,
  MCPAuthorizationAttempt,
  MCPAuthorizationAttemptRef,
  MCPServer,
  MCPTestResult,
  MCPTool,
  Model,
  List,
  Page,
  Provider,
  ProviderTestResult,
  RollbackSessionRequest,
  RollbackSessionResponse,
  ReadFileRequest,
  ReadSessionShellRequest,
  Run,
  RunDetail,
  GetRunRequest,
  GetPlanRequest,
  Plan,
  Project,
  Session,
  SessionCard,
  SessionInfo,
  SessionArtifact,
  SessionShell,
  SessionShellOutput,
  SessionShellRequest,
  SessionView,
  TrajectoryEntry,
  SkillDiscovery,
  SkillDetail,
  ManagedSkill,
  SkillProposal,
  SkillProposalRef,
  Goal,
  GoalTarget,
  StartGoalRequest,
  StartRunRequest,
  RuntimeSubscribeRequest,
  RuntimeSubscribeResponse,
  UpdateSessionRequest,
  SetFavoriteRequest,
  SetSessionDefaultsRequest,
  SessionDefaults,
  Preferences,
  UpdateProjectRequest,
  ProjectBackgroundActivity,
  ProjectBackgroundPolicy,
  SetProjectBackgroundPolicyRequest,
  UpdateMCPServerRequest,
  UsageReport,
  UsageReportRequest,
  RoleModel,
  RuntimeEvent,
  WorkspaceCheckoutResult,
  WorkspaceFileChange,
  Workspace,
  Locator,
  ApplyWorktreeHandoffRequest,
  CreateTaskWorktreeRequest,
  TaskWorktree,
  TaskWorktreeCatalog,
  TaskWorktreeCatalogRequest,
  WorktreeHandoff,
  WorkspaceRef,
  ListWorkspacesRequest,
} from "@flame/runtime-client/wire";
import { streamRuntimeEvents, streamShellOutput, streamSession, type SessionEvent } from "./stream";
import { createRuntimeEventFeed } from "./runtimeEventFeed";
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
} from "./mutationJournalEntry";

import { callOrDispose, type StreamingResult } from "./stream";
import {
  createRunCommands,
  type RunCommandRecovery,
} from "./runCommands";

interface WorkspaceMethods {
  readonly ref: Readonly<WorkspaceRef>;
  checkout: {
    get: (signal?: AbortSignal) => Promise<WorkspaceCheckoutResult>;
  };
  changes: {
    list: (signal?: AbortSignal) => Promise<List<WorkspaceFileChange>>;
  };
  diff: {
    get: (params?: Omit<GetDiffRequest, "workspace">, signal?: AbortSignal) => Promise<Diff>;
  };
  files: {
    list: (
      params?: Omit<ListFilesRequest, "workspace">,
      signal?: AbortSignal,
    ) => AutoPagingPromise<FileListPage>;
    read: (
      params: Omit<ReadFileRequest, "workspace">,
      signal?: AbortSignal,
    ) => Promise<FileContent>;
  };
  hooks: {
    list: (signal?: AbortSignal) => Promise<HooksListResult>;
  };
  skills: {
    listDiscovered: (signal?: AbortSignal) => Promise<SkillDiscovery>;
    getDiscovered: (name: string, signal?: AbortSignal) => Promise<SkillDetail>;
    listProposals: (signal?: AbortSignal) => Promise<List<SkillProposal>>;
    approveProposal: (ref: Omit<SkillProposalRef, "workspace">) => MutationPromise<void>;
    rejectProposal: (ref: Omit<SkillProposalRef, "workspace">) => MutationPromise<void>;
  };
}

type WorktreeCommandRecovery =
  | { readonly operation: "create"; retry(signal?: AbortSignal): MutationPromise<TaskWorktree> }
  | { readonly operation: "apply"; retry(signal?: AbortSignal): MutationPromise<WorktreeHandoff> }
  | { readonly operation: "release"; retry(signal?: AbortSignal): MutationPromise<void> };

export interface Methods {
  commands: {
    get: (request: GetCommandRequest, signal?: AbortSignal) => Promise<CommandLookup>;
    retire: (request: RetireCommandRequest, signal?: AbortSignal) => MutationPromise<Retirement>;
  };
  runtime: {
    describe: (signal?: AbortSignal) => Promise<DiscoverResponse>;
    pendingCommands: () => readonly PendingRuntimeCommand[];
    retryCommand: WireCallPath["retryCommand"];
  };
  sessions: {
    shells: {
      list: (sessionId: SessionId, signal?: AbortSignal) => Promise<List<SessionShell>>;
      subscribe: (
        params: ReadSessionShellRequest,
        signal?: AbortSignal,
      ) => Promise<StreamingResult<SessionShellRequest, SessionShellOutput>>;
      stop: (params: SessionShellRequest, signal?: AbortSignal) => Promise<void>;
      release: (params: SessionShellRequest, signal?: AbortSignal) => Promise<void>;
    };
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
    trajectory: (
      query: ListSessionTrajectoryRequest,
      signal?: AbortSignal,
    ) => AutoPagingPromise<Page<TrajectoryEntry>>;
    create: (params?: CreateSessionRequest, signal?: AbortSignal) => MutationPromise<SessionInfo>;
    setDefaults: (params: SetSessionDefaultsRequest) => MutationPromise<SessionDefaults>;
    setFavorite: (params: SetFavoriteRequest) => MutationPromise<Preferences>;
    update: (params: UpdateSessionRequest) => MutationPromise<Session>;
    delete: (target: DeleteSessionRequest) => MutationPromise<Removed>;
    previewFork: (
      params: PreviewSessionForkRequest,
      signal?: AbortSignal,
    ) => Promise<SessionForkPreview>;
    fork: (params: ForkSessionRequest) => MutationPromise<Session>;
    rollback: (params: RollbackSessionRequest) => MutationPromise<RollbackSessionResponse>;
    export: (
      sessionId: SessionId,
      format?: ExportFormat,
      signal?: AbortSignal,
    ) => Promise<ExportSessionResponse>;
    exportTrajectory: (
      params: ExportTrajectoryRequest,
      signal?: AbortSignal,
    ) => Promise<ExportTrajectoryResponse>;
    import: (
      artifact: SessionArtifact,
      signal?: AbortSignal,
    ) => MutationPromise<ImportSessionResponse>;
  };
  projects: {
    background: {
      get: (projectId: string, signal?: AbortSignal) => Promise<ProjectBackgroundActivity>;
      setPolicy: (
        params: SetProjectBackgroundPolicyRequest,
        signal?: AbortSignal,
      ) => MutationPromise<ProjectBackgroundPolicy>;
    };
    list: (query?: ListProjectsRequest, signal?: AbortSignal) => AutoPagingPromise<Page<Project>>;
    get: (projectId: string, signal?: AbortSignal) => Promise<Project>;
    create: (params: CreateProjectRequest) => MutationPromise<Project>;
    update: (params: UpdateProjectRequest) => MutationPromise<Project>;
  };
  modelInvocations: {
    endpoints: (
      query: ListModelEndpointsRequest,
      signal?: AbortSignal,
    ) => AutoPagingPromise<Page<ModelEndpointInvocation>>;
    list: (
      query: ListModelInvocationsRequest,
      signal?: AbortSignal,
    ) => AutoPagingPromise<Page<ModelInvocation>>;
  };
  runs: {
    recoverCommands: (signal?: AbortSignal) => Promise<RunCommandRecovery[]>;
    start:(params:StartRunRequest,signal?:AbortSignal)=>MutationPromise<Started>;
    respond:(params:RespondRunRequest,signal?:AbortSignal)=>MutationPromise<Responded>;
    cancel: (request: CancelRunRequest) => MutationPromise<Cancellation>;
    steer: (params: SteerRunRequest, signal?: AbortSignal) => MutationPromise<Delivery>;
    get: (request: GetRunRequest, signal?: AbortSignal) => Promise<RunDetail>;
    list: (
      query?: Omit<ListRunsRequest, "sessionId"> & { sessionId?: SessionId },
      signal?: AbortSignal,
    ) => AutoPagingPromise<Page<Run>>;
  };
  plans: {
    get: (request:GetPlanRequest, signal?: AbortSignal) => Promise<Plan|null>;
  };
  requests: {
    list:(params?:ListRequestsRequest,signal?:AbortSignal)=>AutoPagingPromise<Page<Request>>;
    get:(params:GetRequestRequest,signal?:AbortSignal)=>Promise<Request>;
    openSet:(params:OpenSetRequest,signal?:AbortSignal)=>Promise<AnswerSet>;
    preview:(params:PreviewRequest,signal?:AbortSignal)=>Promise<ApprovalPreview>;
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
    result:(params:GetItemRequest,signal?:AbortSignal)=>Promise<ResultRecord>;
    results:(params:ListResultsRequest,signal?:AbortSignal)=>AutoPagingPromise<Page<ResultRecord>>;
  };
  workspaces: {
    resolve: (locator: Locator, signal?: AbortSignal) => Promise<Workspace>;
    list: (
      query?: ListWorkspacesRequest,
      signal?: AbortSignal,
    ) => AutoPagingPromise<Page<Workspace>>;
    open: (ref?: WorkspaceRef, signal?: AbortSignal) => Promise<WorkspaceMethods>;
    tasks: {
      list: (
        request: TaskWorktreeCatalogRequest,
        signal?: AbortSignal,
      ) => Promise<TaskWorktreeCatalog>;
      create: (
        request: CreateTaskWorktreeRequest,
        signal?: AbortSignal,
      ) => MutationPromise<TaskWorktree>;
      preview: (id: string, signal?: AbortSignal) => Promise<WorktreeHandoff>;
      apply: (
        request: ApplyWorktreeHandoffRequest,
        signal?: AbortSignal,
      ) => MutationPromise<WorktreeHandoff>;
      release: (id: string, signal?: AbortSignal) => MutationPromise<void>;
      pendingCommands: () => readonly WorktreeCommandRecovery[];
    };
  };
  workspace: (ref: WorkspaceRef) => WorkspaceMethods;
  runtimeEvents: {
    subscribe: (
      params: RuntimeSubscribeRequest,
      signal?: AbortSignal,
    ) => Promise<StreamingResult<RuntimeSubscribeResponse, RuntimeEvent>>;
  };
  hooks: {
    setTrust: (repositoryRoot: string, trusted: boolean) => MutationPromise<void>;
  };
  skills: {
    listLibrary: (signal?: AbortSignal) => Promise<List<ManagedSkill>>;
    archive: (name: string) => MutationPromise<void>;
    restore: (name: string) => MutationPromise<void>;
  };
  mcp: {
    list: (signal?: AbortSignal) => Promise<List<MCPServer>>;
    create: (params: MCPServerCandidate) => MutationPromise<void>;
    update: (params: UpdateMCPServerRequest) => MutationPromise<void>;
    delete: (target: MCPDirectoryTarget) => MutationPromise<void>;
    test: (params: MCPServerCandidate, signal?: AbortSignal) => Promise<MCPTestResult>;
    listTools: (server?: MCPServerID, signal?: AbortSignal) => Promise<List<MCPTool>>;
    toolExposure: (server: MCPServerID, signal?: AbortSignal) => Promise<MCPToolExposure>;
    setToolExposure: (params: SetMCPToolExposureRequest) => MutationPromise<void>;
    reconnect: (server: MCPServerID) => MutationPromise<void>;
    authorizationAttempts: {
      create: (
        server: MCPServerID,
        signal?: AbortSignal,
      ) => MutationPromise<MCPAuthorizationAttemptRef>;
      get: (attemptId: string, signal?: AbortSignal) => Promise<MCPAuthorizationAttempt>;
    };
  };
  plugins: {
    listBrowserRetention: (signal?: AbortSignal) => Promise<List<PluginBrowserRetention>>;
    openBrowserRealm: (
      request: OpenPluginBrowserRealmRequest,
      signal?: AbortSignal,
    ) => Promise<PluginBrowserSession>;
    acquireComponent: (
      request: AcquirePluginComponentRequest,
      signal?: AbortSignal,
    ) => Promise<PluginBrowserUseGrant>;
    closeBrowserRealm: (
      request: ClosePluginBrowserRealmRequest,
      signal?: AbortSignal,
    ) => Promise<void>;
    getCommand: (request: PluginCommandRequest, signal?: AbortSignal) => Promise<CallPluginRequest>;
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
    listProviders: (signal?: AbortSignal) => Promise<List<PluginProviderSelection>>;
    listCompositions: (signal?: AbortSignal) => Promise<List<PluginComposition>>;
    setComposition: (
      request: SetPluginCompositionRequest,
      signal?: AbortSignal,
    ) => MutationPromise<PluginComposition>;
    contract: (request: GetPluginContractRequest, signal?: AbortSignal) => Promise<ContractDoc>;
    release: (request: ReleaseID, signal?: AbortSignal) => Promise<Release>;
    resolve: (request: ResolveBindingsRequest, signal?: AbortSignal) => Promise<Resolved>;
    selectProvider: (
      request: SelectPluginProviderRequest,
      signal?: AbortSignal,
    ) => MutationPromise<PluginProviderSelection>;
    readResource: (
      request: ReadPluginResourceRequest,
      signal?: AbortSignal,
    ) => Promise<PluginResource>;
    readLocale: (
      request: ReadPluginLocaleRequest,
      signal?: AbortSignal,
    ) => Promise<PluginLocaleCatalog>;
    resolvePoint: (
      request: ResolvePluginPointRequest,
      signal?: AbortSignal,
    ) => Promise<List<PluginPointBinding>>;
    call: (
      request: CallPluginRequest,
      options?: RpcCallOptions,
    ) => Promise<CallPluginResponse> | MutationPromise<CallPluginResponse>;
    list: (signal?: AbortSignal) => Promise<List<PluginInstallation>>;
    install: (params: InstallPluginRequest) => MutationPromise<PluginReleaseRef>;
    stage: (params: StagePluginRequest) => MutationPromise<PluginReleaseRef>;
    select: (params: PluginReleaseRef) => MutationPromise<PluginReleaseRef>;
    setReleaseTracking: (
      params: SetPluginReleaseTrackingRequest,
    ) => MutationPromise<PluginReleaseTracking>;
    configure: (params: ConfigurePluginRequest) => MutationPromise<PluginReleaseRef>;
    setEnablement: (params: SetPluginEnablementRequest) => MutationPromise<PluginEnablement>;
    uninstall: (installationId: string) => MutationPromise<void>;
  };
  providers: {
    list: (signal?: AbortSignal) => Promise<List<Provider>>;
    update: (params: UpdateProviderRequest) => MutationPromise<Provider>;
    test: (provider: string, signal?: AbortSignal) => Promise<ProviderTestResult>;
  };
  models: {
    list: (provider: string, signal?: AbortSignal) => Promise<List<Model>>;
    role: (params: GetModelRoleRequest, signal?: AbortSignal) => Promise<RoleModel>;
    setRole: (params: RoleModel) => MutationPromise<RoleModel>;
  };
  usage: {
    report: (params?: UsageReportRequest, signal?: AbortSignal) => AutoPagingPromise<UsageReport>;
  };
  goals: {
    get: (sessionId: SessionId, signal?: AbortSignal) => Promise<Goal | null>;
    start: (
      params: Omit<StartGoalRequest, "sessionId"> & { sessionId: SessionId },
      signal?: AbortSignal,
    ) => MutationPromise<Goal>;
    update: (params: UpdateGoalRequest, signal?: AbortSignal) => MutationPromise<Goal>;
    clear: (target: GoalTarget, signal?: AbortSignal) => MutationPromise<void>;
    stop: (target: GoalTarget, signal?: AbortSignal) => MutationPromise<void>;
    resume: (target: GoalTarget, signal?: AbortSignal) => MutationPromise<Goal>;
  };
  feedback: {
    create: (params: FeedbackRequest) => MutationPromise<void>;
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

function bindWorkspace(call: WireCall, ref: WorkspaceRef): WorkspaceMethods {
  const workspace = Object.freeze({ path: ref.path });

  return {
    ref: workspace,
    checkout: {
      get: (signal) => call("workspaces.checkout", { workspace }, { signal }),
    },
    changes: {
      list: (signal) => call("changes.list", { workspace }, signal ? { signal } : undefined),
    },
    diff: {
      get: (params, signal) => call("changes.diff", { ...params, workspace }, { signal }),
    },
    files: {
      list: (params, signal) =>
        call("files.list", { ...params, workspace }, signal ? { signal } : undefined),
      read: (params, signal) => call("files.read", { ...params, workspace }, { signal }),
    },
    hooks: {
      list: (signal) => call("hooks.list", { workspace }, { signal }),
    },
    skills: {
      listDiscovered: (signal) => call("skills.discover", { workspace }, { signal }),
      getDiscovered: (name, signal) => call("skills.get", { workspace, name }, { signal }),
      listProposals: (signal) => call("skills.proposals", { workspace }, { signal }),
      approveProposal: (ref) => call("skills.proposals.approve", { ...ref, workspace }),
      rejectProposal: (ref) => call("skills.proposals.reject", { ...ref, workspace }),
    },
  };
}

export function createMethods(
  wire: WireCallPath,
  { capabilities, mutationJournal }: Pick<WireCallPathOptions, "capabilities" | "mutationJournal">,
): Methods {
  const { call } = wire;

  const runCommands = createRunCommands(wire, mutationJournal);

  const openWorkspace = async (
    ref?: WorkspaceRef,
    signal?: AbortSignal,
  ): Promise<WorkspaceMethods> => {
    signal?.throwIfAborted();
    const resolved = await call(
      "workspaces.resolve",
      { locator: ref ? { kind: "hostPath", path: ref.path } : { kind: "default" } },
      { signal },
    );
    signal?.throwIfAborted();
    if (!resolved.root.hostPath || resolved.state !== "ready")
      throw new Error("Workspace is unavailable");
    return bindWorkspace(call, { path: resolved.root.hostPath });
  };

  return {
    commands: {
      get: (request, signal) => call("commands.get", request, { signal }),
      retire: (request, signal) => call("commands.retire", request, { signal }),
    },
    runtime: {
      describe: (signal) => call("runtime.describe", {}, { signal }),
      pendingCommands: () => mutationJournal.pendingRuntimeCommands(),
      retryCommand: wire.retryCommand,
    },
    sessions: {
      shells: {
        list: (sessionId, signal) => call("shells.list", { sessionId }, { signal }),
        subscribe: async (params, signal) => {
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
      trajectory: (query, signal) => call("trajectory.list", query, { signal }),
      create: (params, signal) => call("sessions.create", params ?? {}, { signal }),
      update: (params) => call("sessions.update", params),
      setDefaults: (params) => call("sessions.setDefaults", params),
      setFavorite: (params) => call("sessions.setFavorite", params),
      delete: (target) => call("sessions.delete", target),
      previewFork: (params, signal) => call("history.preview", params, { signal }),
      fork: (params) => call("history.fork", params),
      rollback: (params) => call("history.rollback", params),
      export: (sessionId, format, signal) =>
        call("history.export", { sessionId, format }, { signal }),
      exportTrajectory: (params, signal) => call("sessions.exportTrajectory", params, { signal }),
      import: (artifact, signal) => call("history.restore", { artifact }, { signal }),
    },
    projects: {
      background: {
        get: (projectId, signal) => call("projects.background", { projectId }, { signal }),
        setPolicy: (params, signal) => call("projects.setBackground", params, { signal }),
      },
      list: (query, signal) => call("projects.list", query ?? {}, { signal }),
      get: (projectId, signal) => call("projects.get", { projectId }, { signal }),
      create: (params) => call("projects.create", params),
      update: (params) => call("projects.update", params),
    },
    modelInvocations: {
      endpoints: (query, signal) => call("invocations.attempts", query, { signal }),
      list: (query, signal) => call("invocations.list", query, { signal }),
    },
    runs: {
      recoverCommands: (signal) => runCommands.recover(signal),
      start:(params,signal)=>runCommands.execute("runs.start",params,signal),
      respond:(params,signal)=>runCommands.execute("runs.respond",params,signal),
      cancel: (request) => call("runs.cancel", request),
      steer: (params, signal) => runCommands.execute("runs.steer",params,signal),
      get: (request, signal) => call("runs.get", request, { signal }),
      list: (query, signal) => call("runs.list", query ?? {}, signal ? { signal } : undefined),
    },
    plans: {
      get: (request, signal) => call("plans.get", request, {signal}),
    },
    runtimeEvents: createRuntimeEventFeed(
      async (params, signal) => {
        const stream = streamRuntimeEvents(signal);
        const result = await callOrDispose(stream, () =>
          call(RUNTIME_WATCH_METHOD, params, {
            signal: stream.signal,
            observe: stream.observe,
          }),
        );
        return { result, events: stream.events };
      },
      () => capabilities?.()?.runtimeTopics,
    ),
    requests: {
     get:(params,signal)=>call("requests.get",params,{signal}),
     openSet:(params,signal)=>call("requests.openSet",params,{signal}),
     preview:(params,signal)=>call("requests.preview",params,{signal}),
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
    items:{
     result:(params,signal)=>call("items.result",params,{signal}),
     results:(params,signal)=>call("items.results",params,{signal}),
     get: (params, signal) => call("items.get", params, { signal }),
      list: (params, signal) => call("items.list", params, signal ? { signal } : undefined),
    },
    workspaces: {
      resolve: (locator, signal) => call("workspaces.resolve", { locator }, { signal }),
      list: (query, signal) => call("workspaces.list", query ?? {}, { signal }),
      open: openWorkspace,
      tasks: {
        list: (request, signal) => call("tasks.list", request, { signal }),
        create: (request, signal) => call(CREATE_TASK_WORKTREE, request, { signal }),
        preview: (id, signal) => call("tasks.previewHandoff", { id }, { signal }),
        apply: (request, signal) => call(APPLY_WORKTREE_HANDOFF, request, { signal }),
        release: (id, signal) => call(RELEASE_TASK_WORKTREE, { id }, { signal }),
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
    },
    workspace: (ref) => bindWorkspace(call, ref),
    hooks: {
      setTrust: (repositoryRoot, trusted) =>
        call("hooks.setTrust", {
          repositoryRoot,
          trusted,
        }),
    },
    skills: {
      listLibrary: (signal) => call("skills.library", {}, { signal }),
      archive: (name) => call("skills.library.archive", { name }),
      restore: (name) => call("skills.library.restore", { name }),
    },
    mcp: {
      list: (signal) => call("mcp.servers", {}, { signal }),
      create: (params) => call("mcp.create", params),
      update: (params) => call("mcp.update", params),
      delete: (target) => call("mcp.delete", target),
      test: (params, signal) => call("mcp.test", params, { signal }),
      listTools: (server, signal) => call("mcp.tools", server ? { server } : {}, { signal }),
      toolExposure: (server, signal) => call("mcp.exposure", { server }, { signal }),
      setToolExposure: (params) => call("mcp.setExposure", params),
      reconnect: (server) => call("mcp.reconnect", { server }),
      authorizationAttempts: {
        create: (server, signal) => call("mcp.authorize", { server }, { signal }),
        get: (attemptId, signal) => call("mcp.authorization", { attemptId }, { signal }),
      },
    },
    plugins: {
      listBrowserRetention: (signal) => call("plugins.retention", {}, { signal }),
      openBrowserRealm: (request, signal) => call("host.openRealm", request, { signal }),
      acquireComponent: (request, signal) => call("host.acquire", request, { signal }),
      closeBrowserRealm: (request, signal) => call("host.seal", request, { signal }),
      getCommand: (request, signal) => call("plugins.getCommand", request, { signal }),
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
      listProviders: (signal) => call("bindings.roles", {}, { signal }),
      listCompositions: (signal) => call("bindings.compositions", {}, { signal }),
      setComposition: (request, signal) => call("bindings.compose", request, { signal }),
      contract: (request, signal) => call("plugins.contract", request, { signal }),
      release: (request, signal) => call("plugins.release", request, { signal }),
      resolve: (request, signal) => call("bindings.resolve", request, { signal }),
      selectProvider: (request, signal) => call("bindings.choose", request, { signal }),
      readResource: (request, signal) => call("plugins.asset", request, { signal }),
      readLocale: (request, signal) => call("plugins.locale", request, { signal }),
      resolvePoint: (request, signal) => call("bindings.point", request, { signal }),
      call: (request, options) => call("plugins.call", request, options),
      list: (signal) => call("plugins.list", {}, { signal }),
      install: (params) => call("plugins.install", params),
      stage: (params) => call("plugins.stage", params),
      select: (params) => call("plugins.select", params),
      setReleaseTracking: (params) => call("plugins.track", params),
      configure: (params) => call("plugins.configure", params),
      setEnablement: (params) => call("plugins.setEnabled", params),
      uninstall: (installationId) => call("plugins.uninstall", { installationId }),
    },
    providers: {
      list: (signal) => call("providers.list", {}, { signal }),
      update: (params) => call("providers.update", params),
      test: (provider, signal) => call("providers.test", { provider }, { signal }),
    },
    models: {
      list: (provider, signal) => call("models.list", { provider }, { signal }),
      role: (params, signal) => call("models.role", params, { signal }),
      setRole: (params) => call("models.setRole", params),
    },
    usage: {
      report: (params, signal) => call("usage.report", params ?? {}, { signal }),
    },
    goals: {
      get: (sessionId, signal) => call("goals.get", { sessionId }, { signal }),
      start: (params, signal) => call("goals.start", params, { signal }),
      update: ({ sessionId, incarnationId, objective }, signal) =>
        call("goals.revise", { sessionId, incarnationId, objective }, { signal }),
      clear: ({ sessionId, incarnationId }, signal) =>
        call("goals.clear", { sessionId, incarnationId }, { signal }),
      stop: ({ sessionId, incarnationId }, signal) =>
        call("goals.stop", { sessionId, incarnationId }, { signal }),
      resume: ({ sessionId, incarnationId }, signal) =>
        call("goals.resume", { sessionId, incarnationId }, { signal }),
    },
    feedback: {
      create: (params) => call("feedback.record", params),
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
