import { createMemoryTransport } from "@flame/runtime-client/testing";
import {
  RUNTIME_SUBSCRIBE_METHOD,
  type Transport,
  type TransportRequest,
} from "@flame/runtime-client";
import {
  type ApprovalModeResult,
  NOTIFICATIONS_RUNTIME_EVENT,
  type RuntimeSubscribeRequest,
  type RPCFailureData,
  type ResolveWorkspaceRequest,
  type WorkspaceInfo,
  type MCPServer,
  type MCPServerID,
  type Diff,
  type GetDiffRequest,
  type CallPluginRequest,
  type ListModelsRequest,
  type Session,
  type GetSessionRequest,
  type ServerCapabilities,
  type SetApprovalModeRequest,
  type SetPlanModeRequest,
  type SkillDetail,
  type SkillDetailRequest,
  type SkillProposalRef,
  type UsageSummaryRequest,
  PROBLEM_CODES,
} from "@flame/runtime-client/wire";
import {
  VISUAL_MEMORY_PAGE,
  VISUAL_USER_MEMORY_PAGE,
  VISUAL_SCHEDULES_PAGE,
  VISUAL_USAGE,
  VISUAL_USAGE_REPORTS,
  VISUAL_PACKAGES,
  VISUAL_PLUGIN_PROVIDERS,
} from "./componentSnapshots";
import { stringifyJSON } from "@frame/sdk/json";
import {
  type MethodInputs as MemoryInputs,
  type MethodOutputs as MemoryOutputs,
} from "../../../../plugins/memory/package/io.github.tangerg.flame/contracts/methods.generated";
import { type MethodInputs as UsageReportInputs } from "../../../../plugins/usagereports/component/methods.generated";
import { VISUAL_MODEL_FACTS, type VisualModelFacts } from "./runtimeSnapshots";
import { VISUAL_WORKSPACE_PATH } from "./agentFixtureFacts";
import { VISUAL_DIRECTORY_PATH } from "./workspaceFixtureStates";
import discovery from "@flame/runtime-client/testing/samples/method.discover.resp.json";
import approvalSample from "@flame/runtime-client/testing/samples/approvalMode.resp.json";
import { visualTrajectory } from "./trajectorySnapshot";
import { VISUAL_HOOKS } from "./hookSnapshot";
import { VISUAL_APPROVAL_RULES } from "./approvalRulesSnapshot";
import { type RuntimeAgentSessionSnapshot } from "./agentSessionSnapshots";
import {
  VISUAL_SKILL_DOCUMENTS,
  VISUAL_SKILL_LIBRARY,
  VISUAL_SKILL_PROPOSALS,
  visualSkillDiscovery,
} from "./skillSnapshots";
import { METHODS as MEMORY_METHODS } from "../../../../plugins/memory/component/methods";
import { METHODS as SCHEDULE_METHODS } from "../../../../plugins/schedules/component/methods";
import { METHODS as USAGE_REPORT_METHODS } from "../../../../plugins/usagereports/contracts/methods";

export const VISUAL_REMOVE_SCHEDULE_EVENT = "flame:visual-remove-schedule";

type VisualMemoryPages = Readonly<
  Record<
    MemoryInputs[typeof MEMORY_METHODS.list]["scope"],
    MemoryOutputs[typeof MEMORY_METHODS.list]
  >
>;

function pluginCallResult(call: CallPluginRequest, memoryPages: VisualMemoryPages) {
  switch (call.route.method) {
    case MEMORY_METHODS.list: {
      const input = JSON.parse(call.input ?? "") as Partial<
        MemoryInputs[typeof MEMORY_METHODS.list]
      > | null;
      const scope = input?.scope;
      if (scope === "project") return { output: JSON.stringify(memoryPages.project) };
      if (scope === "user") return { output: JSON.stringify(memoryPages.user) };
      throw new Error(`Visual memory has no page for scope "${String(scope)}"`);
    }
    // stringifyJSON keeps bigint tokens exact and an absent cost absent.
    case USAGE_REPORT_METHODS.list: {
      const reports = VISUAL_USAGE_REPORTS.map(({ id, period, observedAt, since }) => ({
        id,
        period,
        observedAt,
        since,
      }));
      return { output: stringifyJSON({ reports }) };
    }
    case USAGE_REPORT_METHODS.get: {
      const input = JSON.parse(call.input ?? "") as Partial<
        UsageReportInputs[typeof USAGE_REPORT_METHODS.get]
      > | null;
      const id = input?.id;
      const report = VISUAL_USAGE_REPORTS.find((candidate) => candidate.id === id);
      if (!report) throw new Error(`Visual usage reports has no report "${String(id)}"`);
      return { output: stringifyJSON(report) };
    }
    default:
      throw new Error(`Visual plugin has no response for "${call.route.method}"`);
  }
}

interface VisualRuntimeFacts {
  snapshot: RuntimeAgentSessionSnapshot;
  capabilities: ServerCapabilities;
  approval: ApprovalModeResult;
  planning: Set<string>;
  models: VisualModelFacts;
  mcpServers: MCPServer[];
  skillDocuments: SkillDetail[];
  memoryPages: VisualMemoryPages;
  sessionCatalog: readonly Session[];
  readDiff: (signal?: AbortSignal, request?: GetDiffRequest) => Promise<Diff>;
}

// Mutations the recorded Runtime refuses so a screen shows its failure path.
const REFUSED_METHODS: ReadonlySet<string> = new Set([
  "models.setUtilityRole",
  "models.setEmbeddingRole",
  "mcp.servers.test",
  "mcp.servers.create",
  "mcp.servers.update",
  "mcp.servers.delete",
  "mcp.servers.reconnect",
  "mcp.tools.setExposure",
]);

type RecordedResponse = (
  params: unknown,
  facts: VisualRuntimeFacts,
  signal?: AbortSignal,
) => unknown;

const RECORDED_RESPONSES: Partial<Record<TransportRequest["method"], RecordedResponse>> = {
  "workspaces.resolve": (params) => {
    const ref = (params as ResolveWorkspaceRequest | undefined)?.ref;
    if (ref !== undefined && ref.path !== VISUAL_WORKSPACE_PATH)
      throw new Error(`Visual Runtime has no recorded workspace "${ref.path}"`);
    return {
      ref: { path: VISUAL_WORKSPACE_PATH },
      repositoryRoot: VISUAL_WORKSPACE_PATH,
      availability: "available",
    } satisfies WorkspaceInfo;
  },
  "workspace.diff.get": (params, { readDiff }, signal) =>
    readDiff(signal, params as GetDiffRequest),
  "runtime.discover": (_, { capabilities }) => ({ ...discovery, capabilities }),
  "sessions.list": (_, { sessionCatalog }) => ({ data: sessionCatalog }),
  "sessions.get": (params, { sessionCatalog }) => {
    const id = (params as GetSessionRequest).sessionId;
    const session = sessionCatalog.find((candidate) => candidate.id === id);
    if (!session) throw new Error(`Visual Runtime has no Session named "${id}"`);
    return session;
  },
  "sessions.trajectory": (_, { snapshot }) => ({ data: visualTrajectory(snapshot) }),
  "usage.summary": () => VISUAL_USAGE,
  "skills.discovered.list": (_, { skillDocuments }) => visualSkillDiscovery(skillDocuments),
  "skills.discovered.get": (params, { skillDocuments }) => {
    const { name } = params as SkillDetailRequest;
    const document = skillDocuments.find((item) => item.name === name);
    if (!document) throw new Error(`Visual Skills has no document named "${name}"`);
    return document;
  },
  "skills.library.list": () => VISUAL_SKILL_LIBRARY,
  "providers.list": (_, { models }) => ({ data: models.providers }),
  "models.list": (params, { models }) => {
    const { provider } = params as ListModelsRequest;
    return { data: models.models.filter((model) => model.provider === provider) };
  },
  "models.getUtilityRole": (_, { models }) => models.utility,
  "models.getEmbeddingRole": (_, { models }) => models.embedding,
  "mcp.servers.list": (_, { mcpServers }) => ({ data: mcpServers }),
  "mcp.tools.list": (params) => ({
    data: [
      {
        server: (params as { server: MCPServerID }).server,
        name: "read_workspace_files",
        description: "Read files from the current workspace without changing them.",
        modelName: "read_workspace_files",
        nameConflicts: [],
      },
    ],
  }),
  "mcp.tools.exposure": (params) => ({
    server: (params as { server: MCPServerID }).server,
    disabledTools: [],
  }),
  "plugins.list": () => ({ data: VISUAL_PACKAGES }),
  "plugins.listProviders": () => ({ data: VISUAL_PLUGIN_PROVIDERS }),
  "approval.listRules": () => structuredClone(VISUAL_APPROVAL_RULES),
  "approval.getMode": (_, { approval }) => ({ ...approval }),
  "approval.getSessionMode": (params, { approval, planning }) => ({
    mode: planning.has((params as GetSessionRequest).sessionId) ? "plan" : approval.mode,
  }),
  "approval.setPlanMode": (params, { planning }) => {
    const { sessionId, enabled } = params as SetPlanModeRequest;
    if (enabled) planning.add(sessionId);
    else planning.delete(sessionId);
    return {};
  },
  "approval.setMode": (params, { approval }) => {
    approval.mode = (params as SetApprovalModeRequest).mode;
    return { ...approval };
  },
  "hooks.list": () => structuredClone(VISUAL_HOOKS),
  [RUNTIME_SUBSCRIBE_METHOD]: () => ({}),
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
  readDiff: (signal?: AbortSignal, request?: GetDiffRequest) => Promise<Diff>,
  configuration: {
    acceptSkillProposals?: boolean;
    failUsageRefresh?: boolean;
    modelFacts?: VisualModelFacts;
    mcpServers?: MCPServer[];
    skillDocuments?: readonly SkillDetail[];
    memoryPages?: VisualMemoryPages;
    sessionCatalog?: readonly Session[];
  } = {},
): Transport & { removeSchedule(id: string): void; notifyDirectoryChange(): void } {
  const transport = createMemoryTransport();
  const skillDocuments = structuredClone([
    ...(configuration.skillDocuments ?? VISUAL_SKILL_DOCUMENTS),
  ]);
  const memoryPages = structuredClone(
    configuration.memoryPages ?? { project: VISUAL_MEMORY_PAGE, user: VISUAL_USER_MEMORY_PAGE },
  );
  const skillProposals = structuredClone(VISUAL_SKILL_PROPOSALS);
  const models = structuredClone(configuration.modelFacts ?? VISUAL_MODEL_FACTS);
  const mcpServers = structuredClone(configuration.mcpServers ?? []);
  const schedules = structuredClone(VISUAL_SCHEDULES_PAGE);
  const watches = new Map<
    TransportRequest["id"],
    { topics: RuntimeSubscribeRequest["topics"]; signal?: AbortSignal }
  >();
  const eventStreamMetadata = { eventStream: { cursor: undefined, idSet: false } };
  let sequence = 0;
  let refuseSevenDayRead = configuration.failUsageRefresh === true;
  const publish = (type: "plugins.dataChanged" | "files.changed") => {
    sequence += 1;
    const event =
      type === "files.changed"
        ? {
            type,
            sequence,
            workspace: { path: VISUAL_WORKSPACE_PATH },
            paths: [VISUAL_DIRECTORY_PATH],
          }
        : { type, sequence };
    for (const [rpcId, watch] of watches) {
      if (watch.signal?.aborted || !watch.topics.includes(type)) continue;
      transport.inject(
        { jsonrpc: "2.0", method: NOTIFICATIONS_RUNTIME_EVENT, params: { event } },
        eventStreamMetadata,
        rpcId,
      );
    }
  };
  const planning = new Set<string>();
  const approval = structuredClone(approvalSample) as ApprovalModeResult;
  return {
    recv: transport.recv,
    close() {
      watches.clear();
      return transport.close();
    },
    notifyDirectoryChange() {
      publish("files.changed");
    },
    removeSchedule(id) {
      const index = schedules.rows.findIndex((row) => row.id === id);
      if (index < 0) throw new Error(`visual schedules has no record named "${id}"`);
      schedules.rows.splice(index, 1);
      publish("plugins.dataChanged");
    },
    async send(request, signal, options) {
      signal?.throwIfAborted();
      const refusedUsageRefresh =
        refuseSevenDayRead &&
        request.method === "usage.summary" &&
        (request.params as UsageSummaryRequest | undefined)?.sinceDays === 7;
      if (refusedUsageRefresh || REFUSED_METHODS.has(request.method)) {
        if (refusedUsageRefresh) refuseSevenDayRead = false;
        const problem = refusedUsageRefresh ? "internal_error" : "method_not_found";
        await transport.send(request, signal, options);
        transport.inject({
          jsonrpc: "2.0",
          id: request.id,
          error: {
            code: PROBLEM_CODES[problem],
            message: problem,
            data: {
              problem: {
                type: problem,
                detail: refusedUsageRefresh
                  ? "The recorded Usage refresh was refused."
                  : `Visual Runtime has no response for "${request.method}"`,
              },
            } satisfies RPCFailureData,
          },
        });
        return;
      }
      let result: unknown;
      if (
        request.method === "plugins.call" &&
        (request.params as CallPluginRequest).route.method === SCHEDULE_METHODS.list
      ) {
        result = { output: JSON.stringify(schedules) };
      } else if (request.method === "skills.proposals.list") {
        result = structuredClone(skillProposals);
      } else if (
        configuration.acceptSkillProposals &&
        (request.method === "skills.proposals.approve" ||
          request.method === "skills.proposals.reject")
      ) {
        const captured = structuredClone(request.params as SkillProposalRef);
        if (captured.workspace.path !== VISUAL_WORKSPACE_PATH) {
          throw new Error("Visual Skills cannot decide a proposal in another workspace");
        }
        const index = skillProposals.data.findIndex(
          (proposal) =>
            proposal.scope === captured.scope &&
            proposal.name === captured.name &&
            proposal.revision === captured.revision,
        );
        if (index < 0) throw new Error("Visual Skills has no matching proposal revision");
        skillProposals.data.splice(index, 1);
        result = {};
      } else {
        result = await resultFor(
          request,
          {
            snapshot,
            capabilities,
            approval,
            planning,
            models,
            mcpServers,
            skillDocuments,
            memoryPages,
            sessionCatalog: configuration.sessionCatalog ?? [],
            readDiff,
          },
          signal,
        );
      }
      await transport.send(request, signal, options);
      if (request.method === RUNTIME_SUBSCRIBE_METHOD && !signal?.aborted) {
        watches.set(request.id, {
          topics: [...(request.params as RuntimeSubscribeRequest).topics],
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
