import { createMemoryTransport } from "@flame/runtime-client/testing";
import { RUNTIME_WATCH_METHOD, type Transport, type TransportRequest } from "@flame/runtime-client";
import {
  type Policy,
  CATALOG_INVALIDATE,
  type WatchRuntimeRequest,
  type FailureData,
  type ResolveWorkspaceRequest,
  type Workspace,
  type MCPServer,
  type Diff,
  type GetDiffRequest,
  type ListChangesRequest,
  type ComparisonMode,
  type CallPluginRequest,
  type CommandLookup,
  type GetCommandRequest,
  type Receipt,
  type GetModelRoleRequest,
  type ListModelsRequest,
  type ListRunsRequest,
  type SessionCard,
  type SessionInfo,
  type GetSessionRequest,
  type GetItemRequest,
  type GetRunRequest,
  type RunDetail,
  type ListAttemptsRequest,
  type ListInvocationsRequest,
  type ListTrajectoryRequest,
  type ServerCapabilities,
  type SetApprovalModeRequest,
  type SkillDetail,
  type Source,
  type SkillDetailRequest,
  type ReviewSkillRequest,
  type UsageReportRequest,
  type CreateTaskRequest,
  type HandoffRequest,
  type ListSessionsRequest,
  type ListTasksRequest,
  type ListWorkspacesRequest,
  type TaskKey,
  type WorkspaceRequest,
  PROBLEM_CODES,
  PROBLEM_RECOVERY,
} from "@flame/runtime-client/wire";
import {
  VISUAL_MEMORY_PAGE,
  VISUAL_USER_MEMORY_PAGE,
  VISUAL_FILE_WATCH_BINDING,
  VISUAL_SCHEDULES_BINDING,
  VISUAL_USAGE_REPORTS,
  VISUAL_PACKAGES,
  VISUAL_PLUGIN_PROVIDERS,
} from "./componentSnapshots";

import {
  type MethodInputs as MemoryInputs,
  type MethodOutputs as MemoryOutputs,
} from "../../../../plugins/memory/package/io.github.tangerg.flame/contracts/methods.generated";
import { type MethodInputs as UsageReportInputs } from "../../../../plugins/usagereports/component/methods.generated";
import { VISUAL_MODEL_FACTS, type VisualModelFacts } from "./runtimeSnapshots";
import { VISUAL_WORKSPACE_ID, VISUAL_WORKSPACE_PATH } from "./agentFixtureFacts";
import { VISUAL_DIRECTORY_PATH } from "./workspaceFixtureStates";
import discovery from "@flame/runtime-client/testing/samples/method.runtime.describe.resp.json";
import approvalSample from "@flame/runtime-client/testing/samples/method.policy.get.resp.json";
import {
  visualAttempts,
  visualCalls,
  visualRunTotals,
  visualTrajectory,
} from "./trajectorySnapshot";
import { VISUAL_HOOKS } from "./hookSnapshot";
import { VisualLostReply, VisualRefusal } from "./visualRefusal";
import { VISUAL_PROJECTS, VisualSchedules, type VisualScheduleCommand } from "./scheduleSnapshot";
import { VisualWorktrees } from "./worktreeSnapshot";
import {
  VISUAL_FOLLOWED_SESSION,
  VisualFileWatch,
  type VisualFileWatchState,
} from "./fileWatchSnapshot";
import { visualUsage } from "./usageSnapshot";
import { VISUAL_APPROVAL_RULES } from "./approvalRulesSnapshot";
import { type RuntimeAgentSessionSnapshot } from "./agentSessionSnapshots";
import {
  VISUAL_SKILL_DOCUMENTS,
  VISUAL_SKILL_LIBRARY,
  VISUAL_SKILL_PROPOSALS,
  visualSkillDiscovery,
} from "./skillSnapshots";
import { METHODS as MEMORY_METHODS } from "../../../../plugins/memory/component/methods";
import { METHODS as USAGE_REPORT_METHODS } from "../../../../plugins/usagereports/contracts/methods";

type VisualMemoryPages = Readonly<
  Record<
    MemoryInputs[typeof MEMORY_METHODS.list]["scope"],
    MemoryOutputs[typeof MEMORY_METHODS.list]
  >
>;

type VisualMemoryItem = MemoryOutputs[typeof MEMORY_METHODS.list]["rows"][number];

// The backend's page order: pending first, then pinned, then the latest change.
function memoryOrder(left: VisualMemoryItem, right: VisualMemoryItem) {
  return (
    right.status.localeCompare(left.status) ||
    Number(right.pinned) - Number(left.pinned) ||
    right.updatedAt.localeCompare(left.updatedAt)
  );
}

function changeMemory({ operation, input }: CallPluginRequest, pages: VisualMemoryPages) {
  const updatedAt = new Date().toISOString();
  if (operation === MEMORY_METHODS.add) {
    const { scope, content } = input as MemoryInputs[typeof MEMORY_METHODS.add];
    const item: VisualMemoryItem = {
      id: `mem_${crypto.randomUUID().replaceAll("-", "")}`,
      revision: 1,
      scope,
      project: "",
      content,
      origin: "user",
      status: "active",
      pinned: false,
      sessionId: "",
      day: "",
      createdAt: updatedAt,
      updatedAt,
    };
    pages[scope].rows.push(item);
    pages[scope].rows.sort(memoryOrder);
    return { item, changed: true };
  }
  const { id, ...change } = input as { id: string } & Partial<
    Pick<VisualMemoryItem, "content" | "pinned"> & { decision: "approve" | "reject" }
  >;
  const { rows } =
    Object.values(pages).find((page) => page.rows.some((item) => item.id === id)) ?? {};
  const index = rows?.findIndex((item) => item.id === id) ?? -1;
  const item = rows?.[index];
  if (!rows || !item) throw new Error(`Visual memory has no item "${id}"`);
  if (operation === MEMORY_METHODS.delete || change.decision === "reject") {
    rows.splice(index, 1);
    return {};
  }
  const { content = item.content, pinned = item.pinned } = change;
  rows[index] = {
    ...item,
    revision: Number(item.revision) + 1,
    content,
    pinned,
    status: "active",
    updatedAt,
  };
  const changed = rows[index];
  rows.sort(memoryOrder);
  return operation === MEMORY_METHODS.review ? {} : changed;
}

function pluginCallResult(call: CallPluginRequest, memoryPages: VisualMemoryPages) {
  switch (call.operation) {
    case MEMORY_METHODS.list: {
      const input = call.input as Partial<MemoryInputs[typeof MEMORY_METHODS.list]> | null;
      const scope = input?.scope;
      if (scope === "project") return { output: memoryPages.project };
      if (scope === "user") return { output: memoryPages.user };
      throw new Error(`Visual memory has no page for scope "${String(scope)}"`);
    }
    case MEMORY_METHODS.add:
    case MEMORY_METHODS.update:
    case MEMORY_METHODS.review:
    case MEMORY_METHODS.delete:
      return { output: changeMemory(call, memoryPages) };
    case USAGE_REPORT_METHODS.list: {
      const reports = VISUAL_USAGE_REPORTS.map(({ id, period, observedAt, since }) => ({
        id,
        period,
        observedAt,
        since,
      }));
      return { output: { reports } };
    }
    case USAGE_REPORT_METHODS.get: {
      const input = call.input as Partial<
        UsageReportInputs[typeof USAGE_REPORT_METHODS.get]
      > | null;
      const id = input?.id;
      const report = VISUAL_USAGE_REPORTS.find((candidate) => candidate.id === id);
      if (!report) throw new Error(`Visual usage reports has no report "${String(id)}"`);
      return { output: report };
    }
    default:
      throw new Error(`Visual plugin has no response for "${call.operation}"`);
  }
}

interface VisualRuntimeFacts {
  snapshot: RuntimeAgentSessionSnapshot;
  comparisons: Map<string, Diff>;
  capabilities: ServerCapabilities;
  approval: Policy;
  models: VisualModelFacts;
  mcpServers: MCPServer[];
  skillDocuments: SkillDetail[];
  memoryPages: VisualMemoryPages;
  sessionCatalog: readonly SessionCard[];
  worktrees?: VisualWorktrees;
  readDiff: (signal?: AbortSignal, mode?: ComparisonMode) => Promise<Diff>;
}

function recordedWorktrees({ worktrees }: VisualRuntimeFacts): VisualWorktrees {
  if (!worktrees) throw new Error("This visual Runtime has no recorded worktrees");
  return worktrees;
}

// Mutations the recorded Runtime refuses so a screen shows its failure path.
const REFUSED_METHODS: ReadonlySet<string> = new Set([
  "models.setRole",
  "mcp.test",
  "mcp.create",
  "mcp.update",
  "mcp.delete",
  "mcp.reconnect",
  "mcp.setExposure",
]);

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
    rulesVersion: approval.rulesVersion,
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
  "changes.list": async (params, { readDiff, comparisons }, signal) => {
    const { mode } = params as ListChangesRequest;
    const diff = await readDiff(signal, mode);
    const { comparison, files } = diff;
    comparisons.set(comparison.revision, diff);
    return { comparison, items: files?.map(({ change }) => change) ?? [] };
  },
  "changes.diff": (params, { comparisons }) => {
    const { comparison, changeIds, format } = params as GetDiffRequest;
    const diff = comparisons.get(comparison.revision);
    if (!diff || format !== "unified") throw new Error("Unknown visual comparison");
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
    const ids = new Set(
      sessionCatalog
        .map((v) => v.session.workspaceId)
        .filter((id): id is string => Boolean(id) && (!selected || id === selected)),
    );
    return {
      items: [...ids].map((id) => {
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
  "workspaces.checkout": (params, facts) =>
    recordedWorktrees(facts).checkout((params as WorkspaceRequest).workspaceId),
  "projects.list": () => ({ items: VISUAL_PROJECTS }),
  "tasks.list": (params, facts) => recordedWorktrees(facts).list(params as ListTasksRequest),
  "tasks.create": (params, facts) => recordedWorktrees(facts).create(params as CreateTaskRequest),
  "tasks.previewHandoff": (params, facts) => recordedWorktrees(facts).preview(params as TaskKey),
  "tasks.handoff": (params, facts) => recordedWorktrees(facts).handoff(params as HandoffRequest),
  "tasks.release": (params, facts) => recordedWorktrees(facts).release(params as TaskKey),
  "sessions.list": (params, { sessionCatalog, worktrees }) => {
    const { workspaceId } = (params ?? {}) as ListSessionsRequest;
    return {
      items: workspaceId && worktrees ? worktrees.sessions(workspaceId) : sessionCatalog,
    };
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
          favorite: false,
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
        start: { allowed: session.activity === "idle" },
      },
      preferences: { version: "visual-preference-" + id, favorite: session.favorite },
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
      run,
      ...visualRunTotals(snapshot, run),
      effects: run.outcome?.unresolved ?? [],
      localCallsUsed: 0,
      options: {},
      requiredCount: 0,
      requiredFeatures: [],
      steps: 0,
    } satisfies RunDetail;
  },
  "invocations.list": (params, { snapshot }) => ({
    items: visualCalls(snapshot).filter(
      (call) => call.runId === (params as ListInvocationsRequest).runId,
    ),
  }),
  "invocations.attempts": (params, { snapshot }) => ({
    items: visualAttempts(snapshot, (params as ListAttemptsRequest).callId),
  }),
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
  "skills.discover": (_, { skillDocuments }) => visualSkillDiscovery(skillDocuments),
  "skills.get": (params, { skillDocuments }) => {
    const { skillId, version } = params as SkillDetailRequest;
    const document = skillDocuments.find((item) => item.id === skillId && item.version === version);
    if (!document) throw new Error(`Visual Skills has no matching document "${skillId}"`);
    return document;
  },
  "skills.library": () => VISUAL_SKILL_LIBRARY,
  "providers.list": (_, { models }) => ({ items: models.providers }),
  "models.list": (params, { models }) => {
    const { provider } = params as ListModelsRequest;
    return { items: models.models.filter((model) => model.provider === provider) };
  },
  "models.role": (params, { models }) => models[(params as GetModelRoleRequest).role],
  "mcp.servers": (_, { mcpServers }) => ({ items: mcpServers }),
  "host.executables": (_, { mcpServers }) => ({
    items: mcpServers.flatMap((server) =>
      server.connection.transport === "stdio" ? [server.connection.executable] : [],
    ),
  }),
  "tools.list": () => ({ items: [] }),
  "mcp.tools": (params) => {
    const { serverId } = params as { serverId: string };
    const id = "visual-mcp-read";
    const name = "read_workspace_files";
    return {
      items: [
        {
          id,
          serverId,
          name,
          description: "Read files from the current workspace without changing them.",
          modelName: name,
          conflicts: [],
          available: true,
          exposure: { serverId, toolId: id, version: "v1", enabled: true, effective: true },
        },
      ],
    };
  },
  "plugins.list": () => ({ items: VISUAL_PACKAGES.map((row) => row.installation) }),
  "plugins.release": (params) => {
    const selected = params as import("@flame/runtime-client/wire").ReleaseID;
    const record = VISUAL_PACKAGES.find(
      (row) =>
        row.release.installationId === selected.installationId &&
        row.release.release === selected.release,
    );
    if (!record) throw new Error("unknown fixture release");
    return record.release;
  },
  "bindings.roles": () => ({ items: VISUAL_PLUGIN_PROVIDERS }),
  "rules.list": () => structuredClone(VISUAL_APPROVAL_RULES),
  "policy.get": (_, { approval }) => ({ ...approval }),
  "policy.effective": (_, { approval }) => visualMode(approval),
  "policy.setMode": (params, { approval }) => {
    approval.mode = (params as SetApprovalModeRequest).mode;
    approval.version = crypto.randomUUID();
    return { ...approval };
  },
  "hooks.list": () => structuredClone(VISUAL_HOOKS),
  [RUNTIME_WATCH_METHOD]: (params) => ({
    topics: (params as WatchRuntimeRequest).topics,
    readyAt: new Date().toISOString(),
  }),
  "plugins.call": (params, { memoryPages }) =>
    pluginCallResult(params as CallPluginRequest, memoryPages),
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
    acceptSkillProposals?: boolean;
    failUsageRefresh?: boolean;
    modelFacts?: VisualModelFacts;
    mcpServers?: MCPServer[];
    skillDocuments?: readonly SkillDetail[];
    memoryPages?: VisualMemoryPages;
    sessionCatalog?: readonly SessionCard[];
    worktrees?: boolean;
    fileWatch?: VisualFileWatchState;
    scheduleCommand?: VisualScheduleCommand;
  } = {},
): Transport & { notifyDirectoryChange(): void } {
  const transport = createMemoryTransport();
  const comparisons = new Map<string, Diff>();
  const skillDocuments = structuredClone([
    ...(configuration.skillDocuments ?? VISUAL_SKILL_DOCUMENTS),
  ]);
  const memoryPages = structuredClone(
    configuration.memoryPages ?? { project: VISUAL_MEMORY_PAGE, user: VISUAL_USER_MEMORY_PAGE },
  );
  const skillProposals = structuredClone(VISUAL_SKILL_PROPOSALS);
  const models = structuredClone(configuration.modelFacts ?? VISUAL_MODEL_FACTS);
  const mcpServers = structuredClone(configuration.mcpServers ?? []);
  const unanswered = new Map<string, CommandLookup>();
  const watches = new Map<
    TransportRequest["id"],
    { topics: WatchRuntimeRequest["topics"]; signal?: AbortSignal }
  >();
  const eventStreamMetadata = { eventStream: { cursor: undefined, idSet: false } };
  let refuseSevenDayRead = configuration.failUsageRefresh === true;
  const publish = (name: "workspace" | "contribution" | "tasks", source?: Source) => {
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
        transport.inject(
          { jsonrpc: "2.0", method: CATALOG_INVALIDATE, params },
          eventStreamMetadata,
          rpcId,
        );
      }
    }
  };
  const approval = structuredClone(approvalSample) as Policy;
  const worktrees = configuration.worktrees
    ? new VisualWorktrees(() => publish("tasks"))
    : undefined;
  const fileWatch =
    configuration.fileWatch &&
    new VisualFileWatch(configuration.fileWatch, () =>
      publish("contribution", VISUAL_FILE_WATCH_BINDING),
    );
  const schedules = new VisualSchedules(configuration.scheduleCommand, () =>
    publish("contribution", VISUAL_SCHEDULES_BINDING),
  );
  const answer = (request: TransportRequest, signal?: AbortSignal): unknown => {
    if (REFUSED_METHODS.has(request.method))
      throw new VisualRefusal(
        "method_not_found",
        `Visual Runtime has no response for "${request.method}"`,
      );
    if (
      refuseSevenDayRead &&
      request.method === "usage.report" &&
      Date.parse((request.params as UsageReportRequest | undefined)?.from ?? "") >
        Date.now() - 8 * 86400000
    ) {
      refuseSevenDayRead = false;
      throw new VisualRefusal("internal", "The recorded Usage refresh was refused.");
    }
    if (request.method === "commands.get") {
      const { key } = request.params as GetCommandRequest;
      return unanswered.get(key) ?? { key, state: "absent" };
    }
    if (
      request.method === "plugins.call" &&
      (request.params as CallPluginRequest).source.installationId ===
        VISUAL_SCHEDULES_BINDING.installationId
    )
      return { output: schedules.call(request.params as CallPluginRequest) };
    if (
      fileWatch &&
      request.method === "plugins.call" &&
      (request.params as CallPluginRequest).source.installationId ===
        VISUAL_FILE_WATCH_BINDING.installationId
    )
      return { output: fileWatch.call(request.params as CallPluginRequest) };
    if (fileWatch && request.method === "runs.list") {
      const { sessionId } = request.params as ListRunsRequest;
      if (sessionId === "session-deleted")
        throw new VisualRefusal("not_found", "session not found");
      return { items: fileWatch.runs(sessionId) };
    }
    if (request.method === "skills.proposals") return structuredClone(skillProposals);
    if (configuration.acceptSkillProposals && request.method === "skills.review")
      return decideProposal(structuredClone(request.params as ReviewSkillRequest));
    return resultFor(
      request,
      {
        snapshot,
        comparisons,
        capabilities,
        approval,
        models,
        mcpServers,
        skillDocuments,
        memoryPages,
        sessionCatalog:
          configuration.sessionCatalog ?? (fileWatch ? [VISUAL_FOLLOWED_SESSION] : []),
        worktrees,
        readDiff,
      },
      signal,
    );
  };
  const decideProposal = (captured: ReviewSkillRequest) => {
    if (captured.workspaceId !== VISUAL_WORKSPACE_ID)
      throw new Error("Visual Skills cannot decide a proposal in another workspace");
    const index = skillProposals.items.findIndex(
      (proposal) =>
        proposal.id === captured.proposalId &&
        proposal.version === captured.version &&
        proposal.author.installationId === captured.author.installationId &&
        proposal.digest === captured.digest,
    );
    if (index < 0) throw new Error("Visual Skills has no matching proposal revision");
    skillProposals.items.splice(index, 1);
    return {
      proposalId: captured.proposalId,
      version: "decided",
      decision: captured.decision === "approve" ? "approved" : "rejected",
      state: captured.decision === "approve" ? "published" : "notRequired",
      effects: [],
    };
  };
  return {
    content: {
      stage: transport.content.stage,
      read: async (content, signal, scope) =>
        worktrees ? worktrees.patch(content) : transport.content.read(content, signal, scope),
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
        result = await answer(request, signal);
      } catch (error) {
        if (error instanceof VisualLostReply && options?.command) {
          const { key } = options.command;
          const { source, operation } = request.params as CallPluginRequest;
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
            key,
            state: "accepted",
            receipt,
            outcome: "done",
            body: { state: "included", refs: [] },
            decision: { state: "done", receipt, value: error.value },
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
        watches.has(request.id) ? eventStreamMetadata : undefined,
      );
    },
  };
}
