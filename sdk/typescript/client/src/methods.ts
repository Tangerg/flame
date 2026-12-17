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
  CallPluginResponse,
  ResolvePluginPointRequest,
  PluginPointBinding,
  ResolvePluginRequirementsRequest,
  PluginCollaborator,
  PluginProviderSelection,
  SelectPluginProviderRequest,
  PluginComposition,
  SetPluginCompositionRequest,
  ResolvePluginCompositionRequest,
  PluginOperationBinding,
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
  SetApprovalRuleRequest,
  ForgetApprovalRuleRequest,
} from "./generated/wire.generated";
import type { RpcCallOptions } from "./client";
import { type MutationPromise } from "./mutation";
import type { WireCall, WireCallPath, WireCallPathOptions } from "./wireCallPath";
import type { RunId, SegmentId, SessionId } from "./ids";
import type {
  ModelInvocation,
  ListModelInvocationsRequest,
  ListModelEndpointsRequest,
  ModelEndpointInvocation,
  ApprovalMode,
  ApprovalModeResult,
  SessionApprovalModeResult,
  CancelRunResponse,
  InputBlock,
  MCPServerCandidate,
  UpdateProviderRequest,
  UpdateGoalRequest,
  CreateSessionRequest,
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
  EmbeddingRole,
  ListApprovalRulesResult,
  ListFilesRequest,
  ListInterruptsRequest,
  ListItemsRequest,
  GetSessionSnapshotRequest,
  ListItemsResponse,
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
  PendingInterruptSet,
  List,
  Page,
  Provider,
  ProviderTestResult,
  ResumeRunRequest,
  ResumeRunResponse,
  StartRunResponse,
  SubscribeRunRequest,
  SubscribeRunResponse,
  RollbackSessionRequest,
  RollbackSessionResponse,
  RunEvent,
  ReadFileRequest,
  ReadSessionShellRequest,
  RunRef,
  RunAcceptance,
  GetRunAcceptanceRequest,
  Plan,
  Project,
  Session,
  SessionArtifact,
  SessionShell,
  SessionShellOutput,
  SessionShellRequest,
  SessionSnapshot,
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
  UpdateProjectRequest,
  ProjectBackgroundActivity,
  ProjectBackgroundPolicy,
  SetProjectBackgroundPolicyRequest,
  UpdateMCPServerRequest,
  SessionUsage,
  UsageSummary,
  UsageSummaryRequest,
  UtilityRole,
  RuntimeEvent,
  WorkspaceCheckoutResult,
  WorkspaceFileChange,
  WorkspaceInfo,
  ApplyWorktreeHandoffRequest,
  CreateTaskWorktreeRequest,
  TaskWorktree,
  TaskWorktreeCatalog,
  TaskWorktreeCatalogRequest,
  WorktreeHandoff,
  WorkspaceRef,
  WorkspaceSummary,
} from "@flame/runtime-client/wire";
import { streamRuntimeEvents, streamShellOutput } from "./stream";
import { createRuntimeEventFeed } from "./runtimeEventFeed";
import type { AutoPagingPromise } from "./pagination";
import { RUNTIME_SUBSCRIBE_METHOD } from "./transport";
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
  type RunOpeningResult,
  type SteerCommandResult,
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
  runtime: {
    discover: (signal?: AbortSignal) => Promise<DiscoverResponse>;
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
    list: (query?: ListSessionsRequest, signal?: AbortSignal) => AutoPagingPromise<Page<Session>>;
    get: (sessionId: SessionId, signal?: AbortSignal) => Promise<Session>;
    snapshot: (params: GetSessionSnapshotRequest, signal?: AbortSignal) => Promise<SessionSnapshot>;
    trajectory: (
      query: ListSessionTrajectoryRequest,
      signal?: AbortSignal,
    ) => AutoPagingPromise<Page<TrajectoryEntry>>;
    create: (params?: CreateSessionRequest, signal?: AbortSignal) => MutationPromise<Session>;
    update: (params: UpdateSessionRequest) => MutationPromise<Session>;
    delete: (sessionId: SessionId) => MutationPromise<void>;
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
    start: (
      params: StartRunRequest,
      signal?: AbortSignal,
    ) => MutationPromise<RunOpeningResult<StartRunResponse>>;
    resume: (
      params: ResumeRunRequest,
      signal?: AbortSignal,
    ) => MutationPromise<RunOpeningResult<ResumeRunResponse>>;
    getAcceptance: (
      params: GetRunAcceptanceRequest,
      signal?: AbortSignal,
    ) => Promise<RunAcceptance>;
    subscribe: (
      params: SubscribeRunRequest,
      signal?: AbortSignal,
      options?: { lastEventId?: string },
    ) => Promise<StreamingResult<SubscribeRunResponse, RunEvent>>;
    cancel: (runId: RunId, reason?: string) => MutationPromise<CancelRunResponse>;
    steer: (
      runId: RunId,
      expectedSegmentId: SegmentId,
      input: InputBlock[],
    ) => MutationPromise<SteerCommandResult>;
    get: (runId: RunId, signal?: AbortSignal) => Promise<RunRef>;
    list: (
      query?: Omit<ListRunsRequest, "sessionId"> & { sessionId?: SessionId },
      signal?: AbortSignal,
    ) => AutoPagingPromise<Page<RunRef>>;
  };
  plan: {
    get: (sessionId: SessionId, signal?: AbortSignal) => Promise<Plan>;
  };
  interrupts: {
    list: (
      query?: Omit<ListInterruptsRequest, "sessionId" | "rootRunId"> & {
        sessionId?: SessionId;
        rootRunId?: RunId;
      },
      signal?: AbortSignal,
    ) => AutoPagingPromise<Page<PendingInterruptSet>>;
  };
  items: {
    list: (params: ListItemsRequest, signal?: AbortSignal) => AutoPagingPromise<ListItemsResponse>;
  };
  workspaces: {
    resolve: (ref?: WorkspaceRef, signal?: AbortSignal) => Promise<WorkspaceInfo>;
    list: (signal?: AbortSignal) => Promise<List<WorkspaceSummary>>;
    open: (ref?: WorkspaceRef, signal?: AbortSignal) => Promise<WorkspaceMethods>;
    tasks: {
      list: (request: TaskWorktreeCatalogRequest, signal?: AbortSignal) => Promise<TaskWorktreeCatalog>;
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
    retireCommand: (request: PluginCommandRequest, signal?: AbortSignal) => Promise<void>;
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
    resolveComposition: (
      request: ResolvePluginCompositionRequest,
      signal?: AbortSignal,
    ) => Promise<List<PluginOperationBinding>>;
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
    resolveRequirements: (
      request: ResolvePluginRequirementsRequest,
      signal?: AbortSignal,
    ) => Promise<List<PluginCollaborator>>;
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
    getUtilityRole: (signal?: AbortSignal) => Promise<UtilityRole>;
    setUtilityRole: (params: UtilityRole) => MutationPromise<UtilityRole>;
    getEmbeddingRole: (signal?: AbortSignal) => Promise<EmbeddingRole>;
    setEmbeddingRole: (params: EmbeddingRole) => MutationPromise<EmbeddingRole>;
  };
  usage: {
    session: (sessionId: SessionId, signal?: AbortSignal) => Promise<SessionUsage>;
    summary: (params?: UsageSummaryRequest, signal?: AbortSignal) => Promise<UsageSummary>;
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
    getMode: (signal?: AbortSignal) => Promise<ApprovalModeResult>;
    getSessionMode: (
      sessionId: SessionId,
      signal?: AbortSignal,
    ) => Promise<SessionApprovalModeResult>;
    setPlanMode: (sessionId: SessionId, enabled: boolean) => MutationPromise<void>;
    setMode: (mode: ApprovalMode) => MutationPromise<ApprovalModeResult>;
    listRules: (sessionId?: SessionId, signal?: AbortSignal) => Promise<ListApprovalRulesResult>;
    setRule: (params: SetApprovalRuleRequest) => MutationPromise<void>;
    forgetRule: (params: ForgetApprovalRuleRequest) => MutationPromise<void>;
  };
}

function bindWorkspace(call: WireCall, ref: WorkspaceRef): WorkspaceMethods {
  const workspace = Object.freeze({ path: ref.path });

  return {
    ref: workspace,
    checkout: {
      get: (signal) => call("workspace.checkout.get", { workspace }, { signal }),
    },
    changes: {
      list: (signal) =>
        call("workspace.changes.list", { workspace }, signal ? { signal } : undefined),
    },
    diff: {
      get: (params, signal) => call("workspace.diff.get", { ...params, workspace }, { signal }),
    },
    files: {
      list: (params, signal) =>
        call("workspace.files.list", { ...params, workspace }, signal ? { signal } : undefined),
      read: (params, signal) => call("workspace.files.read", { ...params, workspace }, { signal }),
    },
    hooks: {
      list: (signal) => call("hooks.list", { workspace }, { signal }),
    },
    skills: {
      listDiscovered: (signal) => call("skills.discovered.list", { workspace }, { signal }),
      getDiscovered: (name, signal) =>
        call("skills.discovered.get", { workspace, name }, { signal }),
      listProposals: (signal) => call("skills.proposals.list", { workspace }, { signal }),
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

  const runCommands = createRunCommands(wire, mutationJournal, capabilities);

  const openWorkspace = async (
    ref?: WorkspaceRef,
    signal?: AbortSignal,
  ): Promise<WorkspaceMethods> => {
    signal?.throwIfAborted();
    const resolved = ref ?? (await call("workspaces.resolve", {}, { signal })).ref;
    signal?.throwIfAborted();
    return bindWorkspace(call, resolved);
  };

  return {
    runtime: {
      discover: (signal) => call("runtime.discover", {}, { signal }),
      pendingCommands: () => mutationJournal.pendingRuntimeCommands(),
      retryCommand: wire.retryCommand,
    },
    sessions: {
      shells: {
        list: (sessionId, signal) => call("sessions.shells.list", { sessionId }, { signal }),
        subscribe: async (params, signal) => {
          const stream = streamShellOutput(params, signal);
          const result = await callOrDispose(stream, () =>
            call("sessions.shells.subscribe", params, {
              signal: stream.signal,
              observe: stream.observe,
            }),
          );
          return { result, events: stream.events };
        },
        stop: (params, signal) => call("sessions.shells.stop", params, { signal }),
        release: (params, signal) => call("sessions.shells.release", params, { signal }),
      },
      list: (query, signal) => call("sessions.list", query ?? {}, { signal }),
      get: (sessionId, signal) => call("sessions.get", { sessionId }, { signal }),
      snapshot: (params, signal) => call("sessions.snapshot", params, { signal }),
      trajectory: (query, signal) => call("sessions.trajectory", query, { signal }),
      create: (params, signal) => call("sessions.create", params ?? {}, { signal }),
      update: (params) => call("sessions.update", params),
      delete: (sessionId) => call("sessions.delete", { sessionId }),
      previewFork: (params, signal) => call("sessions.fork.preview", params, { signal }),
      fork: (params) => call("sessions.fork", params),
      rollback: (params) => call("sessions.rollback", params),
      export: (sessionId, format, signal) =>
        call("sessions.export", { sessionId, format }, { signal }),
      exportTrajectory: (params, signal) => call("sessions.exportTrajectory", params, { signal }),
      import: (artifact, signal) => call("sessions.import", { artifact }, { signal }),
    },
    projects: {
      background: {
        get: (projectId, signal) => call("projects.background.get", { projectId }, { signal }),
        setPolicy: (params, signal) => call("projects.background.setPolicy", params, { signal }),
      },
      list: (query, signal) => call("projects.list", query ?? {}, { signal }),
      get: (projectId, signal) => call("projects.get", { projectId }, { signal }),
      create: (params) => call("projects.create", params),
      update: (params) => call("projects.update", params),
    },
    modelInvocations: {
      endpoints: (query, signal) => call("modelInvocations.endpoints", query, { signal }),
      list: (query, signal) => call("modelInvocations.list", query, { signal }),
    },
    runs: {
      recoverCommands: (signal) => runCommands.recover(signal),
      getAcceptance: (params, signal) => call("runs.getAcceptance", params, { signal }),
      start: (params, signal) => runCommands.open("runs.start", params, signal),
      resume: (params, signal) => runCommands.open("runs.resume", params, signal),
      subscribe: (params, signal, options) =>
        runCommands.attach(signal, (callOptions) =>
          call("runs.subscribe", params, { ...callOptions, lastEventId: options?.lastEventId }),
        ),
      cancel: (runId, reason) => call("runs.cancel", { runId, reason }),
      steer: (runId, expectedSegmentId, input) =>
        runCommands.steer({ runId, expectedSegmentId, input }),
      get: (runId, signal) => call("runs.get", { runId }, { signal }),
      list: (query, signal) => call("runs.list", query ?? {}, signal ? { signal } : undefined),
    },
    plan: {
      get: (sessionId, signal) => call("plan.get", { sessionId }, signal ? { signal } : undefined),
    },
    runtimeEvents: createRuntimeEventFeed(
      async (params, signal) => {
        const stream = streamRuntimeEvents(signal);
        const result = await callOrDispose(stream, () =>
          call(RUNTIME_SUBSCRIBE_METHOD, params, {
            signal: stream.signal,
            observe: stream.observe,
          }),
        );
        return { result, events: stream.events };
      },
      () => capabilities?.()?.runtimeTopics,
    ),
    interrupts: {
      list: (query, signal) =>
        call("interrupts.list", query ?? {}, signal ? { signal } : undefined),
    },
    items: {
      list: (params, signal) => call("items.list", params, signal ? { signal } : undefined),
    },
    workspaces: {
      resolve: (ref, signal) => call("workspaces.resolve", ref ? { ref } : {}, { signal }),
      list: (signal) => call("workspaces.list", {}, { signal }),
      open: openWorkspace,
      tasks: {
        list: (request, signal) => call("workspaces.tasks.list", request, { signal }),
        create: (request, signal) => call(CREATE_TASK_WORKTREE, request, { signal }),
        preview: (id, signal) => call("workspaces.tasks.handoff.preview", { id }, { signal }),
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
      listLibrary: (signal) => call("skills.library.list", {}, { signal }),
      archive: (name) => call("skills.library.archive", { name }),
      restore: (name) => call("skills.library.restore", { name }),
    },
    mcp: {
      list: (signal) => call("mcp.servers.list", {}, { signal }),
      create: (params) => call("mcp.servers.create", params),
      update: (params) => call("mcp.servers.update", params),
      delete: (target) => call("mcp.servers.delete", target),
      test: (params, signal) => call("mcp.servers.test", params, { signal }),
      listTools: (server, signal) => call("mcp.tools.list", server ? { server } : {}, { signal }),
      toolExposure: (server, signal) => call("mcp.tools.exposure", { server }, { signal }),
      setToolExposure: (params) => call("mcp.tools.setExposure", params),
      reconnect: (server) => call("mcp.servers.reconnect", { server }),
      authorizationAttempts: {
        create: (server, signal) =>
          call("mcp.authorizationAttempts.create", { server }, { signal }),
        get: (attemptId, signal) =>
          call("mcp.authorizationAttempts.get", { attemptId }, { signal }),
      },
    },
    plugins: {
      listBrowserRetention: (signal) => call("plugins.listBrowserRetention", {}, { signal }),
      openBrowserRealm: (request, signal) => call("plugins.openBrowserRealm", request, { signal }),
      acquireComponent: (request, signal) => call("plugins.acquireComponent", request, { signal }),
      closeBrowserRealm: (request, signal) =>
        call("plugins.closeBrowserRealm", request, { signal }),
      getCommand: (request, signal) => call("plugins.getCommand", request, { signal }),
      retireCommand: (request, signal) => call("plugins.retireCommand", request, { signal }),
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
      listProviders: (signal) => call("plugins.listProviders", {}, { signal }),
      listCompositions: (signal) => call("plugins.listCompositions", {}, { signal }),
      setComposition: (request, signal) => call("plugins.setComposition", request, { signal }),
      resolveComposition: (request, signal) =>
        call("plugins.resolveComposition", request, { signal }),
      selectProvider: (request, signal) => call("plugins.selectProvider", request, { signal }),
      readResource: (request, signal) => call("plugins.readResource", request, { signal }),
      readLocale: (request, signal) => call("plugins.readLocale", request, { signal }),
      resolvePoint: (request, signal) => call("plugins.resolvePoint", request, { signal }),
      resolveRequirements: (request, signal) =>
        call("plugins.resolveRequirements", request, { signal }),
      call: (request, options) => call("plugins.call", request, options),
      list: (signal) => call("plugins.list", {}, { signal }),
      install: (params) => call("plugins.install", params),
      stage: (params) => call("plugins.stage", params),
      select: (params) => call("plugins.select", params),
      setReleaseTracking: (params) => call("plugins.setReleaseTracking", params),
      configure: (params) => call("plugins.configure", params),
      setEnablement: (params) => call("plugins.setEnablement", params),
      uninstall: (installationId) => call("plugins.uninstall", { installationId }),
    },
    providers: {
      list: (signal) => call("providers.list", {}, { signal }),
      update: (params) => call("providers.update", params),
      test: (provider, signal) => call("providers.test", { provider }, { signal }),
    },
    models: {
      list: (provider, signal) => call("models.list", { provider }, { signal }),
      getUtilityRole: (signal) => call("models.getUtilityRole", {}, { signal }),
      setUtilityRole: (params) => call("models.setUtilityRole", params),
      getEmbeddingRole: (signal) => call("models.getEmbeddingRole", {}, { signal }),
      setEmbeddingRole: (params) => call("models.setEmbeddingRole", params),
    },
    usage: {
      session: (sessionId, signal) => call("usage.session", { sessionId }, { signal }),
      summary: (params, signal) => call("usage.summary", params ?? {}, { signal }),
    },
    goals: {
      get: (sessionId, signal) => call("goals.get", { sessionId }, { signal }),
      start: (params, signal) => call("goals.start", params, { signal }),
      update: ({ sessionId, incarnationId, objective }, signal) =>
        call("goals.update", { sessionId, incarnationId, objective }, { signal }),
      clear: ({ sessionId, incarnationId }, signal) =>
        call("goals.clear", { sessionId, incarnationId }, { signal }),
      stop: ({ sessionId, incarnationId }, signal) =>
        call("goals.stop", { sessionId, incarnationId }, { signal }),
      resume: ({ sessionId, incarnationId }, signal) =>
        call("goals.resume", { sessionId, incarnationId }, { signal }),
    },
    feedback: {
      create: (params) => call("feedback.create", params),
    },
    approval: {
      getMode: (signal) => call("approval.getMode", {}, { signal }),
      getSessionMode: (sessionId, signal) =>
        call("approval.getSessionMode", { sessionId }, { signal }),
      setPlanMode: (sessionId, enabled) => call("approval.setPlanMode", { sessionId, enabled }),
      setMode: (mode) => call("approval.setMode", { mode }),
      listRules: (sessionId, signal) => call("approval.listRules", { sessionId }, { signal }),
      setRule: (params) => call("approval.setRule", params),
      forgetRule: (params) => call("approval.forgetRule", params),
    },
  };
}
