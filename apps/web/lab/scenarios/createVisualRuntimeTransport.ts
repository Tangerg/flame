import { createMemoryTransport } from "@flame/runtime-client/testing";
import { RUNTIME_WATCH_METHOD, type Transport, type TransportRequest } from "@flame/runtime-client";
import {
  type Policy,
  CATALOG_INVALIDATE,
  type WatchRuntimeRequest,
  type FailureData,
  type ResolveWorkspaceRequest,
  type Workspace,
  type Diff,
  type GetDiffRequest,
  type ListChangesRequest,
  type ComparisonMode,
  type CallPluginRequest,
  type ChooseRoleRequest,
  type ConfigurePluginRequest,
  type InstallPluginRequest,
  type ReleaseID,
  type RestartBackendRequest,
  type SelectPluginRequest,
  type SetPluginEnablementRequest,
  type SetPluginManagementRequest,
  type StagePluginRequest,
  type SetPluginReleaseTrackingRequest,
  type UninstallPluginRequest,
  type CommandLookup,
  type GetBackgroundRequest,
  type UpdateProjectRequest,
  type UpdateSessionRequest,
  type GetCommandRequest,
  type Receipt,
  type GetModelRoleRequest,
  type MCPAuthorizationRequest,
  type MCPServerDraft,
  type MCPServerTarget,
  type PutRuleRequest,
  type RuleTarget,
  type SetBackgroundPolicyRequest,
  type SetHookTrustRequest,
  type TestMCPServerRequest,
  type UpdateMCPServerRequest,
  type ListModelsRequest,
  type ListProvidersRequest,
  type RoleModel,
  type TestProviderRequest,
  type UpdateProviderRequest,
  type ListRunsRequest,
  type SessionCard,
  type SessionInfo,
  type CreateSessionRequest,
  type GetSessionRequest,
  type GetItemRequest,
  type GetRunRequest,
  type RunDetail,
  type GetModelCallRequest,
  type ListTrajectoryRequest,
  type FeedbackRequest,
  type Annotation,
  type ServerCapabilities,
  type SetApprovalModeRequest,
  type Source,
  type Resolved,
  type ResolveBindingsRequest,
  type UsageReportRequest,
  type CreateTaskRequest,
  type HandoffRequest,
  type HistoryPreview,
  type HistoryProposal,
  type Confirmation,
  type ListSessionsRequest,
  type ListTasksRequest,
  type ListWorkspacesRequest,
  type TaskKey,
  type ToolSwitch,
  type WorkspaceRequest,
  PROBLEM_CODES,
  PROBLEM_RECOVERY,
} from "@flame/runtime-client/wire";
import {
  VISUAL_FILE_WATCH_BINDING,
  VISUAL_MEMORY_BINDING,
  VISUAL_CONSOLE_BINDING,
  VISUAL_NATIVE_SESSIONS_BINDING,
  VISUAL_PULL_REQUESTS_BINDING,
  VISUAL_ARTIFACT_BINDING,
  VISUAL_ARTIFACT_REQUIREMENT,
  VISUAL_DOCUMENTS_BINDING,
  VISUAL_RESEARCH_BINDING,
  VISUAL_SCHEDULES_BINDING,
  VISUAL_USAGE_REPORTS_BINDING,
  VISUAL_PACKAGES,
  VISUAL_PLUGIN_PROVIDERS,
} from "./componentSnapshots";

import { VISUAL_MODEL_FACTS } from "./runtimeSnapshots";
import { VISUAL_WORKSPACE_ID, VISUAL_WORKSPACE_PATH } from "./agentFixtureFacts";
import { VISUAL_DIRECTORY_PATH } from "./workspaceFixtureStates";
import discovery from "@flame/runtime-client/testing/samples/method.runtime.describe.resp.json";
import approvalSample from "@flame/runtime-client/testing/samples/method.policy.get.resp.json";
import { visualAnswer, visualCalls, visualRunTotals, visualTrajectory } from "./trajectorySnapshot";
import { VisualBackground, type VisualBackgroundState } from "./backgroundArchive";
import { VisualHooks, type VisualHookState } from "./hookArchive";
import { VisualLostReply, VisualRefusal } from "./visualRefusal";
import type { VisualShellSessions } from "./installVisualShellFixture";
import { VISUAL_PROJECTS, VisualSchedules, type VisualScheduleCommand } from "./scheduleSnapshot";
import { VisualPullRequests, type VisualPullRequestState } from "./pullRequestArchive";
import { visualWorkInbox } from "./workInboxSnapshot";
import { VisualDocuments, type VisualDocumentState } from "./documentArchive";
import { VisualResearch, type VisualResearchState } from "./researchArchive";
import { VisualNativeSessions, type VisualNativeSessionState } from "./nativeSessionArchive";
import { visualCheckout, VisualWorktrees, type VisualWorktreeState } from "./worktreeSnapshot";
import {
  VISUAL_FOLLOWED_SESSION,
  VisualFileWatch,
  type VisualFileWatchState,
} from "./fileWatchSnapshot";
import { visualUsage } from "./usageSnapshot";
import { type RuntimeAgentSessionSnapshot, unresolvedEffects } from "./agentSessionSnapshots";
import { VisualSkills, type VisualSkillState } from "./skillArchive";
import { VisualMcp, type VisualMcpState } from "./mcpArchive";
import { VisualTools, type VisualToolState } from "./toolArchive";
import { VisualPlugins, type VisualPluginState } from "./pluginArchive";
import { VisualMemory, type VisualMemoryState } from "./memoryArchive";
import {
  type VisualModelFacts,
  VisualProviders,
  type VisualProviderState,
} from "./providerArchive";
import { type VisualArchiveState, VisualUsageReports } from "./usageReportArchive";

interface VisualRuntimeFacts {
  snapshot: RuntimeAgentSessionSnapshot;
  capabilities: ServerCapabilities;
  approval: Policy;
  providers: VisualProviders;
  tools: VisualTools;
  mcp: VisualMcp;
  background: VisualBackground;
  hooks: VisualHooks;
  plugins?: VisualPlugins;
  skills: VisualSkills;
  sessionCatalog: readonly SessionCard[];
  worktrees?: VisualWorktrees;
  readDiff: (signal?: AbortSignal, mode?: ComparisonMode) => Promise<Diff>;
}

const KNOWN_FOLDERS = [
  VISUAL_WORKSPACE_PATH,
  "/Users/visual/orbit-notes",
  "/Users/visual/design tokens",
].map((path) => `workspace-${path}`);

function recordedWorktrees({ worktrees }: VisualRuntimeFacts): VisualWorktrees {
  if (!worktrees) throw new Error("This visual Runtime has no recorded worktrees");
  return worktrees;
}

function managedPlugins({ plugins }: VisualRuntimeFacts): VisualPlugins {
  if (!plugins) throw new Error("This visual Runtime has only the plugins of its views");
  return plugins;
}

type RecordedResponse = (
  params: unknown,
  facts: VisualRuntimeFacts,
  signal?: AbortSignal,
) => unknown;

function visualMode(approval: Policy) {
  return {
    base: approval.mode,
    version: "visual-session-mode",
    planOnly: false,
    gates: approval.gates,
    restrictions: [],
  };
}

const RECORDED_RESPONSES: Partial<Record<TransportRequest["method"], RecordedResponse>> = {
  "workspaces.resolve": (params) => {
    const { locator } = params as ResolveWorkspaceRequest;
    if (locator.kind === "hostPath" && locator.path !== VISUAL_WORKSPACE_PATH)
      throw new Error(`Visual Runtime has no recorded workspace "${locator.path}"`);
    return {
      id: VISUAL_WORKSPACE_ID,
      version: "visual_1",
      name: "Visual workspace",
      root: { id: VISUAL_WORKSPACE_ID, label: "Visual workspace", hostPath: VISUAL_WORKSPACE_PATH },
      state: "ready",
      kind: "local",
      isolationAvailable: false,
      sessionCount: 0,
    } satisfies Workspace;
  },
  "changes.list": async (params, { readDiff }, signal) => {
    const { comparison, files } = await readDiff(signal, (params as ListChangesRequest).mode);
    return { comparison, items: files?.map(({ change }) => change) ?? [] };
  },
  "changes.diff": async (params, { readDiff }, signal) => {
    const { mode, changeIds, format } = params as GetDiffRequest;
    if (format !== "unified") throw new Error("Unknown visual comparison");
    const diff = await readDiff(signal, mode);
    return {
      ...diff,
      files: diff.files?.filter(({ change }) => !changeIds || changeIds.includes(change.id)),
    };
  },
  "runtime.describe": (_, { capabilities }) => ({ ...discovery, ...capabilities }),
  "workspaces.list": (params, { sessionCatalog, worktrees }) => {
    const selected = (params as ListWorkspacesRequest).workspaceId;
    const recorded = selected && worktrees?.workspace(selected);
    if (recorded) return { items: [recorded] };
    const visited = sessionCatalog.map((v) => v.session.workspaceId);
    const ids = new Set(
      (visited.length ? visited : KNOWN_FOLDERS).filter(
        (id): id is string => Boolean(id) && (!selected || id === selected),
      ),
    );
    return {
      items: [...ids].map((id) => {
        const source = worktrees?.workspace(id);
        if (source) return source;
        const path = id.slice("workspace-".length);
        return {
          id,
          version: "initial",
          root: { id, hostPath: path, label: path },
          name: path,
          kind: "local",
          state: "ready",
          sessionCount: sessionCatalog.filter((v) => v.session.workspaceId === id).length,
          isolationAvailable: false,
        } satisfies Workspace;
      }),
    };
  },
  "workspaces.checkout": (params) => visualCheckout((params as WorkspaceRequest).workspaceId),
  "shells.list": () => ({ items: [] }),
  "requests.list": (_, { snapshot }) => ({ items: snapshot.requests ?? [] }),
  "tasks.list": (params, facts) => recordedWorktrees(facts).list(params as ListTasksRequest),
  "tasks.create": (params, facts) => recordedWorktrees(facts).create(params as CreateTaskRequest),
  "tasks.previewHandoff": (params, facts) => recordedWorktrees(facts).preview(params as TaskKey),
  "tasks.handoff": (params, facts) => recordedWorktrees(facts).handoff(params as HandoffRequest),
  "tasks.release": (params, facts) => recordedWorktrees(facts).release(params as TaskKey),
  "sessions.list": (params, { sessionCatalog, worktrees }) => {
    const { workspaceId } = (params ?? {}) as ListSessionsRequest;
    if (!workspaceId) return { items: sessionCatalog };
    if (worktrees?.workspace(workspaceId)?.kind === "task")
      return worktrees.sessions(params as ListSessionsRequest);
    return { items: sessionCatalog.filter(({ session }) => session.workspaceId === workspaceId) };
  },
  "sessions.get": (params, { sessionCatalog, snapshot, approval }) => {
    const id = (params as GetSessionRequest).sessionId;
    const root = snapshot.runs.find((run) => run.sessionId === id && run.rootRunId === run.id);
    const session =
      sessionCatalog.find((candidate) => candidate.session.id === id) ??
      (root &&
        ({
          session: {
            id,
            historyId: root.historyId,
            version: "visual_7",
            title: "Agent",
            workspaceId: VISUAL_WORKSPACE_ID,
            createdAt: root.createdAt,
            lastActivityAt: root.createdAt,
            updatedAt: root.createdAt,
            isolated: false,
          },
          activity: root.status === "finished" ? "idle" : root.status,
          preferences: { version: "visual-preference-" + id, favorite: false },
          openRequests: snapshot.requests?.length ?? 0,
          hasFailedChild: false,
        } satisfies SessionCard));
    if (!session)
      throw new VisualRefusal("not_found", `Visual Runtime has no Session named "${id}"`);
    return {
      card: session,
      annotationCount: String(
        visualTrajectory(snapshot).reduce(
          (total, entry) => total + (entry.sessionId === id ? entry.annotations.length : 0),
          0,
        ),
      ),
      current: {
        policy: visualMode(approval),
        start:
          session.activity === "idle" ? { condition: "visual-start" } : { reason: "session_busy" },
        unresolved: unresolvedEffects(snapshot.items),
      },
      defaults: { version: "visual-defaults-" + id },
    } satisfies SessionInfo;
  },
  "items.get": (params, { snapshot }) =>
    snapshot.items.find((item) => item.id === (params as GetItemRequest).itemId),
  "runs.get": (params, { snapshot }) => {
    const { runId } = params as GetRunRequest;
    const run = snapshot.runs.find((candidate) => candidate.id === runId);
    if (!run) throw new Error(`Visual Runtime has no Run named "${runId}"`);
    return {
      run: { ...run, ...visualRunTotals(snapshot, run) },
      effects: snapshot.items.flatMap(({ runId: owner, body }) =>
        owner === runId && body.type === "tool" ? body.effects : [],
      ),
      localCallsUsed: 0,
      options: {},
      requiredCount: 0,
      requiredFeatures: [],
    } satisfies RunDetail;
  },
  "modelCalls.get": (params, { snapshot }) => {
    const { callId } = params as GetModelCallRequest;
    const call = visualCalls(snapshot).find(({ id }) => id === callId);
    if (!call) throw new Error(`Visual Runtime has no model call named "${callId}"`);
    return call;
  },
  "trajectory.list": (params, { snapshot }) => {
    const { cursor, limit = 25 } = params as ListTrajectoryRequest;
    const records = visualTrajectory(snapshot);
    const start = Number(cursor ?? 0);
    const end = start + limit;
    return {
      items: records.slice(start, end),
      next: end < records.length ? String(end) : undefined,
    };
  },
  "usage.report": (params, { sessionCatalog }) =>
    visualUsage(
      (params ?? {}) as UsageReportRequest,
      sessionCatalog.map(({ session }) => session.id),
    ),
  "skills.discover": (_, { skills }) => skills.discover(),
  "skills.get": (params, { skills }) => skills.get(params as Parameters<typeof skills.get>[0]),
  "skills.library": (_, { skills }) => skills.library(),
  "skills.proposals": (_, { skills }) => skills.proposals(),
  "skills.setState": (params, { skills }) =>
    skills.setState(params as Parameters<typeof skills.setState>[0]),
  "skills.review": (params, { skills }) =>
    skills.review(params as Parameters<typeof skills.review>[0]),
  "providers.list": (params, { providers }) => providers.list(params as ListProvidersRequest),
  "providers.update": (params, { providers }) => providers.update(params as UpdateProviderRequest),
  "providers.test": (params, { providers }) => providers.test(params as TestProviderRequest),
  "models.list": (params, { providers }) => providers.models(params as ListModelsRequest),
  "models.role": (params, { providers }) => providers.role(params as GetModelRoleRequest),
  "models.setRole": (params, { providers }) => providers.setRole(params as RoleModel),
  "host.executables": (_, { mcp }) => mcp.programs(),
  "tools.list": (_, { tools }) => tools.list(),
  "tools.setEnabled": (params, { tools }) => tools.setEnabled(params as ToolSwitch),
  "mcp.servers": (_, { mcp }) => mcp.servers(),
  "mcp.test": (params, { mcp }) => mcp.test(params as TestMCPServerRequest),
  "mcp.create": (params, { mcp }) => mcp.create(params as MCPServerDraft),
  "mcp.update": (params, { mcp }) => mcp.update(params as UpdateMCPServerRequest),
  "mcp.delete": (params, { mcp }) => mcp.delete(params as MCPServerTarget),
  "mcp.reconnect": (params, { mcp }) => mcp.reconnect(params as MCPServerTarget),
  "mcp.authorize": (params, { mcp }) => mcp.authorize(params as MCPServerTarget),
  "mcp.authorization": (params, { mcp }) => mcp.authorization(params as MCPAuthorizationRequest),
  "plugins.list": (_, { plugins }) =>
    plugins?.list() ?? { items: VISUAL_PACKAGES.map((row) => row.installation) },
  "plugins.release": (params, { plugins }) => {
    const selected = params as ReleaseID;
    if (plugins) return plugins.release(selected);
    const record = VISUAL_PACKAGES.find(
      (row) =>
        row.release.installationId === selected.installationId &&
        row.release.release === selected.release,
    );
    if (!record) throw new Error("unknown fixture release");
    return record.release;
  },
  "plugins.catalog": (_, facts) => managedPlugins(facts).catalog(),
  "plugins.install": (params, facts) =>
    managedPlugins(facts).install(params as InstallPluginRequest),
  "plugins.setEnabled": (params, facts) =>
    managedPlugins(facts).setEnabled(params as SetPluginEnablementRequest),
  "plugins.configure": (params, facts) =>
    managedPlugins(facts).configure(params as ConfigurePluginRequest),
  "plugins.stage": (params, facts) => managedPlugins(facts).stage(params as StagePluginRequest),
  "plugins.select": (params, facts) => managedPlugins(facts).select(params as SelectPluginRequest),
  "plugins.track": (params, facts) =>
    managedPlugins(facts).track(params as SetPluginReleaseTrackingRequest),
  "plugins.setManagement": (params, facts) =>
    managedPlugins(facts).setManagement(params as SetPluginManagementRequest),
  "plugins.uninstall": (params, facts) =>
    managedPlugins(facts).uninstall(params as UninstallPluginRequest),
  "backends.list": (_, { plugins }) => plugins?.backends() ?? { items: [] },
  "backends.restart": (params, facts) =>
    managedPlugins(facts).restartBackend(params as RestartBackendRequest),
  "bindings.roles": (_, { plugins }) => plugins?.roles() ?? { items: VISUAL_PLUGIN_PROVIDERS },
  "bindings.choose": (params, facts) => managedPlugins(facts).choose(params as ChooseRoleRequest),
  "bindings.resolve": (params, facts) => {
    const { kind, owner } = params as ResolveBindingsRequest;
    if (kind !== "requirements" || !owner)
      throw new Error("Only recorded contribution requirements can be resolved.");
    if (
      !facts.plugins &&
      owner.installationId === VISUAL_RESEARCH_BINDING.installationId &&
      owner.release === VISUAL_RESEARCH_BINDING.release &&
      owner.contributionId === VISUAL_RESEARCH_BINDING.contributionId &&
      owner.contractDigest === VISUAL_RESEARCH_BINDING.contractDigest &&
      owner.contract === VISUAL_RESEARCH_BINDING.contract
    )
      return {
        ready: true,
        bindings: [],
        version: "1",
        requirements: [
          {
            id: VISUAL_ARTIFACT_REQUIREMENT.id,
            state: "satisfied",
            bindings: [VISUAL_ARTIFACT_BINDING],
          },
        ],
      } satisfies Resolved;
    return managedPlugins(facts).requirements(owner);
  },
  "rules.list": (_, { tools }) => tools.rules(),
  "rules.put": (params, { tools }) => tools.put(params as PutRuleRequest),
  "rules.remove": (params, { tools }) => tools.remove(params as RuleTarget),
  "policy.get": (_, { approval }) => ({ ...approval }),
  "policy.effective": (_, { approval }) => visualMode(approval),
  "policy.setMode": (params, { approval }) => {
    approval.mode = (params as SetApprovalModeRequest).mode;
    approval.version = crypto.randomUUID();
    return { ...approval };
  },
  "projects.background": (params, { background }) =>
    background.read(params as GetBackgroundRequest),
  "projects.setBackground": (params, { background }) =>
    background.save(params as SetBackgroundPolicyRequest),
  "hooks.list": (_, { hooks }) => hooks.list(),
  "hooks.setTrust": (params, { hooks }) => hooks.setTrust(params as SetHookTrustRequest),
  [RUNTIME_WATCH_METHOD]: (params) => ({
    topics: (params as WatchRuntimeRequest).topics,
    readyAt: new Date().toISOString(),
  }),
};

function resultFor(
  request: TransportRequest,
  facts: VisualRuntimeFacts,
  signal?: AbortSignal,
): unknown {
  const respond = RECORDED_RESPONSES[request.method];
  if (!respond) throw new Error(`Visual Runtime has no response for "${request.method}"`);
  return respond(request.params, facts, signal);
}

export function createVisualRuntimeTransport(
  snapshot: RuntimeAgentSessionSnapshot,
  capabilities: ServerCapabilities,
  readDiff: (signal?: AbortSignal, mode?: ComparisonMode) => Promise<Diff>,
  configuration: {
    failUsageRefresh?: boolean;
    interruptTrajectory?: boolean;
    feedback?: string;
    modelFacts?: VisualModelFacts;
    providers?: VisualProviderState;
    tools?: VisualToolState;
    mcp?: VisualMcpState;
    hooks?: VisualHookState;
    /** What the Plugins page manages. Other pages need only the plugins of their views. */
    plugins?: { state?: VisualPluginState };
    skills?: { long?: boolean; state?: VisualSkillState };
    memory?: { long?: boolean; state?: VisualMemoryState };
    shell?: VisualShellSessions;
    fork?: string | null;
    worktrees?: VisualWorktreeState;
    fileWatch?: VisualFileWatchState;
    usageReports?: VisualArchiveState;
    scheduleCommand?: VisualScheduleCommand;
    pullRequests?: VisualPullRequestState;
    nativeSessions?: VisualNativeSessionState;
    workInbox?: "ready" | "interrupted";
    research?: VisualResearchState;
    documents?: VisualDocumentState;
    consoleUnavailable?: string;
    background?: VisualBackgroundState;
  } = {},
): Transport & { notifyDirectoryChange(): void } {
  const transport = createMemoryTransport();
  const projects = new Map(VISUAL_PROJECTS.map((project) => [project.id, project]));
  const unanswered = new Map<
    string,
    { result: CommandLookup; beforeResult?: VisualLostReply["beforeResult"] }
  >();
  const watches = new Map<
    TransportRequest["id"],
    { topics: WatchRuntimeRequest["topics"]; signal?: AbortSignal }
  >();
  let refuseSevenDayRead = configuration.failUsageRefresh === true;
  let interruptTrajectory = configuration.interruptTrajectory;
  let feedback = configuration.feedback;
  const annotations: Annotation[] = [];
  const publish = (
    name:
      | "workspace"
      | "sessions"
      | "projects"
      | "contribution"
      | "tasks"
      | "skills"
      | "tools"
      | "mcp"
      | "policy"
      | "models"
      | "hooks"
      | "background"
      | "plugins"
      | "backends"
      | "bindings",
    source?: Source,
  ) => {
    for (const [rpcId, watch] of watches) {
      if (watch.signal?.aborted) continue;
      for (const topic of watch.topics) {
        if (topic.name !== name) continue;
        if (name === "workspace" && topic.workspaceId !== VISUAL_WORKSPACE_ID) continue;
        if (
          name === "contribution" &&
          (topic.source?.installationId !== source?.installationId ||
            topic.source?.release !== source?.release ||
            topic.source?.contributionId !== source?.contributionId)
        )
          continue;
        const params = {
          topic,
          at: new Date().toISOString(),
          ...(name === "workspace" ? { changedPaths: [VISUAL_DIRECTORY_PATH] } : {}),
        };
        transport.inject({ jsonrpc: "2.0", method: CATALOG_INVALIDATE, params }, undefined, rpcId);
      }
    }
  };
  const approval = structuredClone(approvalSample) as Policy;
  const worktrees = configuration.worktrees
    ? new VisualWorktrees(() => publish("tasks"), configuration.worktrees)
    : undefined;
  let forkScenario = configuration.fork;
  if (forkScenario && worktrees)
    configuration.shell?.includeWorktrees(worktrees, forkScenario === "labels");
  let forkReview: HistoryPreview | undefined;
  let listedTrees = false;
  const fileWatch =
    configuration.fileWatch &&
    new VisualFileWatch(configuration.fileWatch, () =>
      publish("contribution", VISUAL_FILE_WATCH_BINDING),
    );
  const usageReports = new VisualUsageReports(configuration.usageReports ?? "saved", () =>
    publish("contribution", VISUAL_USAGE_REPORTS_BINDING),
  );
  const schedules = new VisualSchedules(configuration.scheduleCommand, () =>
    publish("contribution", VISUAL_SCHEDULES_BINDING),
  );
  const pullRequests = new VisualPullRequests(configuration.pullRequests, () =>
    publish("contribution", VISUAL_PULL_REQUESTS_BINDING),
  );
  const nativeSessions = new VisualNativeSessions(configuration.nativeSessions, () =>
    publish("contribution", VISUAL_NATIVE_SESSIONS_BINDING),
  );
  const inbox = configuration.workInbox
    ? visualWorkInbox(snapshot, configuration.workInbox, () => publish("sessions"))
    : undefined;
  const research = new VisualResearch(configuration.research, () =>
    publish("contribution", VISUAL_RESEARCH_BINDING),
  );
  const memory = new VisualMemory(configuration.memory ?? {}, () =>
    publish("contribution", VISUAL_MEMORY_BINDING),
  );
  const skills = new VisualSkills(configuration.skills ?? {}, () => publish("skills"));
  const tools = new VisualTools(configuration.tools, publish);
  const mcp = new VisualMcp(configuration.mcp, tools, () => publish("mcp"));
  const hooks = new VisualHooks(configuration.hooks, () => publish("hooks"));
  const background = new VisualBackground(configuration.background, () => publish("background"));
  const plugins = configuration.plugins && new VisualPlugins(configuration.plugins.state, publish);
  const providers = new VisualProviders(
    configuration.modelFacts ?? VISUAL_MODEL_FACTS,
    configuration.providers,
    () => publish("models"),
  );
  const backends = new Map<string, { call(request: CallPluginRequest): unknown }>([
    [VISUAL_MEMORY_BINDING.installationId, memory],
    [VISUAL_SCHEDULES_BINDING.installationId, schedules],
    [VISUAL_PULL_REQUESTS_BINDING.installationId, pullRequests],
    [VISUAL_NATIVE_SESSIONS_BINDING.installationId, nativeSessions],
    [
      VISUAL_CONSOLE_BINDING.installationId,
      {
        call() {
          throw new VisualRefusal(
            "plugin_unavailable",
            configuration.consoleUnavailable ?? "Lab cannot start local processes.",
          );
        },
      },
    ],
    [
      VISUAL_DOCUMENTS_BINDING.installationId,
      new VisualDocuments(configuration.documents, () =>
        publish("contribution", VISUAL_DOCUMENTS_BINDING),
      ),
    ],
    [VISUAL_RESEARCH_BINDING.installationId, research],
    [VISUAL_USAGE_REPORTS_BINDING.installationId, usageReports],
    ...(fileWatch ? [[VISUAL_FILE_WATCH_BINDING.installationId, fileWatch] as const] : []),
  ]);
  const answer = async (request: TransportRequest, signal?: AbortSignal): Promise<unknown> => {
    if (feedback && request.method === "trajectory.list") {
      if (feedback === "unread") {
        feedback = "ready";
        throw new VisualRefusal("unavailable", "Feedback is unavailable.");
      }
      const { itemId } = request.params as ListTrajectoryRequest;
      const item = visualTrajectory(snapshot).find((row) => row.itemId === itemId);
      return { items: item ? [{ ...item, annotations: [...annotations] }] : [] };
    }
    if (feedback && request.method === "feedback.record") {
      const { historyId, ...opinion } = request.params as FeedbackRequest;
      const reply = snapshot.items.find((item) => item.id === opinion.target.id);
      if (
        !reply ||
        reply.historyId !== historyId ||
        reply.evidenceDigest !== opinion.digest ||
        opinion.supersedesId !== annotations.at(-1)?.id
      )
        throw new VisualRefusal("source_changed", "The reply or its feedback changed.", true);
      const note: Annotation = {
        ...opinion,
        author: { kind: "owner", id: "local" },
        createdAt: new Date().toISOString(),
        id: crypto.randomUUID(),
      };
      annotations.push(note);
      if (feedback === "lost") {
        feedback = "ready";
        throw VisualLostReply.checking(note);
      }
      return note;
    }
    if (
      configuration.interruptTrajectory &&
      request.method === "trajectory.list" &&
      (request.params as ListTrajectoryRequest).cursor
    ) {
      if (interruptTrajectory) {
        interruptTrajectory = false;
        throw new VisualRefusal("unavailable", "The next trajectory page is unavailable.");
      }
      await new Promise((resolve) => setTimeout(resolve, 1500));
    }
    if (
      refuseSevenDayRead &&
      request.method === "usage.report" &&
      Date.parse((request.params as UsageReportRequest | undefined)?.from ?? "") >
        Date.now() - 8 * 86400000
    ) {
      refuseSevenDayRead = false;
      throw new VisualRefusal("internal", "The recorded Usage refresh was refused.");
    }
    if (worktrees) {
      if (request.method === "sessions.create") {
        const { workspaceId } = request.params as CreateSessionRequest;
        const card = worktrees.startSession(workspaceId, "");
        return worktrees.reply({
          card,
          annotationCount: "0",
          defaults: { version: "visual-defaults-" + card.session.id },
          current: {
            policy: visualMode(approval),
            start: { condition: "visual-start" },
            unresolved: [],
          },
        } satisfies SessionInfo);
      }
      if (request.method === "history.preview") {
        const proposal = request.params as HistoryProposal;
        if (proposal.kind !== "fork") throw new Error("Only session forks have a recorded preview");
        if (forkScenario === "unread") {
          forkScenario = undefined;
          throw new VisualRefusal("unavailable", "Preview unavailable");
        }
        forkReview = worktrees.previewFork(proposal, snapshot.runs.length);
        return forkReview;
      }
      if (configuration.shell && request.method === "history.fork") {
        const { preview } = request.params as Confirmation;
        if (!forkReview || preview.id !== forkReview.preview.id || forkScenario === "expired") {
          forkScenario = undefined;
          throw new VisualRefusal("preview_expired", "Preview expired", true);
        }
        const copy = configuration.shell.fork(forkReview, worktrees);
        if (forkScenario === "lost") {
          forkScenario = undefined;
          throw new VisualLostReply(copy);
        }
        return copy;
      }
      if (request.method === "tasks.list") {
        if (forkScenario === "empty") return { items: [], sources: [] };
        if (listedTrees && forkScenario === "moved") {
          worktrees.move();
          forkScenario = undefined;
        }
        listedTrees = true;
      }
    }
    if (configuration.shell && request.method === "sessions.update") {
      return configuration.shell.update(request.params as UpdateSessionRequest);
    }
    if (request.method === "sessions.get")
      configuration.shell?.beforeRead((request.params as GetSessionRequest).sessionId);
    if (request.method === "projects.list") return { items: [...projects.values()] };
    if (request.method === "projects.update") {
      const { projectId, version, ...changes } = request.params as UpdateProjectRequest;
      const project = projects.get(projectId);
      if (!project) throw new VisualRefusal("not_found", "Project not found", true);
      if (project.version !== version)
        throw new VisualRefusal("version_conflict", "The project changed since it was read.", true);
      const updated = {
        ...project,
        ...changes,
        version: String(Number(version) + 1),
        updatedAt: new Date().toISOString(),
      };
      projects.set(projectId, updated);
      publish("projects");
      return updated;
    }
    if (request.method === "commands.get") {
      const { key } = request.params as GetCommandRequest;
      const reply = unanswered.get(key);
      return (await reply?.beforeResult?.(key)) ?? reply?.result ?? { key, state: "absent" };
    }
    if (request.method === "plugins.call") {
      const call = request.params as CallPluginRequest;
      const backend = backends.get(call.source.installationId);
      if (!backend) throw new Error(`Visual plugin has no response for "${call.operation}"`);
      return { output: await backend.call(call) };
    }
    if (inbox && request.method === "sessions.list")
      return inbox.page(request.params as ListSessionsRequest);
    if (inbox && request.method === "requests.list") return inbox.requests();
    if (inbox && request.method === "runs.list") {
      const { rootRunId } = request.params as ListRunsRequest;
      if (!rootRunId) throw new Error("The inbox records only individual run reads");
      return inbox.run(rootRunId);
    }
    if (fileWatch && request.method === "runs.list") {
      const { sessionId } = request.params as ListRunsRequest;
      if (sessionId === "session-deleted")
        throw new VisualRefusal("not_found", "session not found");
      return { items: fileWatch.runs(sessionId) };
    }
    return resultFor(
      request,
      {
        snapshot,
        capabilities,
        approval,
        providers,
        tools,
        mcp,
        background,
        hooks,
        plugins,
        skills,
        sessionCatalog:
          configuration.shell?.catalog ??
          inbox?.sessions ??
          (fileWatch ? [VISUAL_FOLLOWED_SESSION] : []),
        worktrees,
        readDiff,
      },
      signal,
    );
  };
  return {
    content: {
      stage: transport.content.stage,
      read: async (content, signal, scope) =>
        visualAnswer(snapshot, content) ??
        worktrees?.patch(content) ??
        transport.content.read(content, signal, scope),
    },
    recv: transport.recv,
    close() {
      watches.clear();
      return transport.close();
    },
    notifyDirectoryChange() {
      publish("workspace");
    },
    async send(request, signal, options) {
      signal?.throwIfAborted();
      let result: unknown;
      try {
        const kept = options?.command && unanswered.get(options.command.key)?.result.decision;
        result = kept ? kept.value : await answer(request, signal);
      } catch (error) {
        if (error instanceof VisualLostReply && options?.command) {
          const { key } = options.command;
          const { source, operation } =
            request.method === "plugins.call" ? (request.params as CallPluginRequest) : {};
          const receipt: Receipt = {
            scope: capabilities.scope,
            key,
            method: request.method,
            requestId: String(request.id),
            decidedAt: new Date().toISOString(),
            refs: [],
            source,
            operation,
          };
          unanswered.set(key, {
            beforeResult: error.beforeResult,
            result: {
              key,
              state: "accepted",
              receipt,
              ...(error.value === undefined
                ? { outcome: "unconfirmed", body: { state: "redacted", refs: [] } }
                : {
                    outcome: "done",
                    body: { state: "included", refs: [] },
                    decision: { state: "done", receipt, value: error.value },
                  }),
            },
          });
          error = new VisualRefusal("internal", error.message);
        }
        if (!(error instanceof VisualRefusal)) throw error;
        const { code, message, recorded, plugin } = error;
        await transport.send(request, signal, options);
        transport.inject({
          jsonrpc: "2.0",
          id: request.id,
          error: {
            code: PROBLEM_CODES[code],
            message,
            data: {
              code,
              recovery: PROBLEM_RECOVERY[code],
              ...(PROBLEM_RECOVERY[code] === "wait" && { retryAfterMs: 1000 }),
              message,
              recorded,
              plugin,
            } satisfies FailureData,
          },
        });
        return;
      }
      await transport.send(request, signal, options);
      if (request.method === RUNTIME_WATCH_METHOD && !signal?.aborted) {
        watches.set(request.id, {
          topics: [...(request.params as WatchRuntimeRequest).topics],
          signal,
        });
        signal?.addEventListener("abort", () => watches.delete(request.id), { once: true });
      }
      transport.inject(
        { jsonrpc: "2.0", id: request.id, result },
        { streamed: watches.has(request.id) },
      );
    },
  };
}
