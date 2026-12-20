import { createMemoryTransport } from "@flame/runtime-client/testing";
import { RUNTIME_WATCH_METHOD, type Transport, type TransportRequest } from "@flame/runtime-client";
import {
  type Policy,
  NOTIFICATIONS_RUNTIME_EVENT,
  type RuntimeSubscribeRequest,
  type RPCFailureData,
  type ResolveWorkspaceRequest,
  type Workspace,
  type MCPServer,
  type MCPServerID,
  type Diff,
  type GetDiffRequest,
  type CallPluginRequest,
  type GetModelRoleRequest,
  type ListModelsRequest,
  type SessionCard,
  type GetSessionRequest,
  type ServerCapabilities,
  type SetApprovalModeRequest,
  type SetPlanModeRequest,
  type SkillDetail,
  type SkillDetailRequest,
  type SkillProposalRef,
  type UsageReportRequest,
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
  approval: Policy;
  planning: Set<string>;
  models: VisualModelFacts;
  mcpServers: MCPServer[];
  skillDocuments: SkillDetail[];
  memoryPages: VisualMemoryPages;
  sessionCatalog: readonly SessionCard[];
  readDiff: (signal?: AbortSignal, request?: GetDiffRequest) => Promise<Diff>;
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

function visualMode(approval: Policy, planOnly: boolean) {
  return {
    base: approval.mode,
    version: "plan-" + String(planOnly),
    planOnly,
    rulesVersion: approval.rulesVersion,
    gates: approval.gates,
    restrictions: planOnly ? ["planOnly"] : [],
  };
}

const RECORDED_RESPONSES: Partial<Record<TransportRequest["method"], RecordedResponse>> = {
  "workspaces.resolve": (params) => {
    const { locator } = params as ResolveWorkspaceRequest;
    if (locator.kind === "hostPath" && locator.path !== VISUAL_WORKSPACE_PATH)
      throw new Error(`Visual Runtime has no recorded workspace "${locator.path}"`);
    return {
      id: "visual_workspace",
      version: "visual_1",
      name: "Visual workspace",
      root: { id: "visual_workspace", label: "Visual workspace", hostPath: VISUAL_WORKSPACE_PATH },
      state: "ready",
      kind: "local",
      isolationAvailable: false,
      sessionCount: 0,
    } satisfies Workspace;
  },
  "changes.diff": (params, { readDiff }, signal) => readDiff(signal, params as GetDiffRequest),
  "runtime.describe": (_, { capabilities }) => ({ ...discovery, ...capabilities }),
  "workspaces.list": (params, { sessionCatalog }) => {
    const selected = (params as { workspaceId?: string }).workspaceId;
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
  "sessions.list": (_, { sessionCatalog }) => ({ items: sessionCatalog }),
  "sessions.get": (params, { sessionCatalog }) => {
    const id = (params as GetSessionRequest).sessionId;
    const session = sessionCatalog.find((candidate) => candidate.session.id === id);
    if (!session) throw new Error(`Visual Runtime has no Session named "${id}"`);
    return {
      card: session,
      preferences: { version: "visual-preference-" + id, favorite: session.favorite },
      defaults: { version: "visual-defaults-" + id },
    };
  },
  "trajectory.list": (_, { snapshot }) => ({ items: visualTrajectory(snapshot) }),
  "usage.report": () => VISUAL_USAGE,
  "skills.discover": (_, { skillDocuments }) => visualSkillDiscovery(skillDocuments),
  "skills.get": (params, { skillDocuments }) => {
    const { name } = params as SkillDetailRequest;
    const document = skillDocuments.find((item) => item.name === name);
    if (!document) throw new Error(`Visual Skills has no document named "${name}"`);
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
  "mcp.tools": (params) => ({
    items: [
      {
        server: (params as { server: MCPServerID }).server,
        name: "read_workspace_files",
        description: "Read files from the current workspace without changing them.",
        modelName: "read_workspace_files",
        nameConflicts: [],
      },
    ],
  }),
  "mcp.exposure": (params) => ({
    server: (params as { server: MCPServerID }).server,
    disabledTools: [],
  }),
  "plugins.list": () => ({ items: VISUAL_PACKAGES }),
  "bindings.roles": () => ({ items: VISUAL_PLUGIN_PROVIDERS }),
  "rules.list": () => structuredClone(VISUAL_APPROVAL_RULES),
  "policy.get": (_, { approval }) => ({ ...approval }),
  "policy.effective": (params, { approval, planning }) =>
    visualMode(approval, planning.has((params as GetSessionRequest).sessionId)),
  "policy.setPlanMode": (params, { approval, planning }) => {
    const { sessionId, enabled } = params as SetPlanModeRequest;
    if (enabled) planning.add(sessionId);
    else planning.delete(sessionId);
    return visualMode(approval, enabled);
  },
  "policy.setMode": (params, { approval }) => {
    approval.mode = (params as SetApprovalModeRequest).mode;
    approval.version = crypto.randomUUID();
    return { ...approval };
  },
  "hooks.list": () => structuredClone(VISUAL_HOOKS),
  [RUNTIME_WATCH_METHOD]: () => ({}),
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
    sessionCatalog?: readonly SessionCard[];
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
  const approval = structuredClone(approvalSample) as Policy;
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
        request.method === "usage.report" &&
        Date.parse((request.params as UsageReportRequest | undefined)?.from ?? "") >
          Date.now() - 8 * 86400000;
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
      } else if (request.method === "skills.proposals") {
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
        const index = skillProposals.items.findIndex(
          (proposal) =>
            proposal.scope === captured.scope &&
            proposal.name === captured.name &&
            proposal.revision === captured.revision,
        );
        if (index < 0) throw new Error("Visual Skills has no matching proposal revision");
        skillProposals.items.splice(index, 1);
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
      if (request.method === RUNTIME_WATCH_METHOD && !signal?.aborted) {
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
