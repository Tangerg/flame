import { type Contributor } from "@/extensions/definePlugin";
import { DATA_PROVIDER, requiredParams } from "@/extensions/dataProvider";
import { asSessionId, type FlameClient } from "@flame/runtime-client";
import { type RuntimeConnectionGeneration } from "@/features/connection/public/services";
import { GenerationRetiredError } from "@/lib/asyncOwnership";
import {
  PENDING_RUN_INPUTS_KEY,
  type PendingRunInput,
  type PendingRunInputRead,
} from "@/features/agent/application/run/pendingInputs";
import {
  APPROVAL_MODE_KEY,
  APPROVAL_RULES_KEY,
  SESSION_APPROVAL_MODE_KEY,
  type ApprovalRulesQuery,
  type SessionApprovalModeQuery,
} from "@/features/agent/application/approvalPolicyQueries";
import {
  AGENT_SESSIONS_KEY,
  AGENT_SESSION_SUMMARY_KEY,
} from "@/features/agent/application/session/sessionQueries";
import {
  readRuntimeSessionSummaries,
  readRuntimeSessionSummary,
} from "@/features/agent/adapters/runtimeSessionSummary";
export function registerAgentDataProviders(
  ctx: Contributor,
  runtimeClient: () => FlameClient,
  connectionGeneration: () => RuntimeConnectionGeneration | null,
): void {
  ctx.add(DATA_PROVIDER, {
    key: AGENT_SESSIONS_KEY,
    fetcher: (_params, signal) => readRuntimeSessionSummaries(runtimeClient(), signal),
  });
  ctx.add(DATA_PROVIDER, {
    key: AGENT_SESSION_SUMMARY_KEY,
    fetcher: (params, signal) =>
      readRuntimeSessionSummary(
        runtimeClient(),
        requiredParams<string>(AGENT_SESSION_SUMMARY_KEY, params),
        signal,
      ),
  });
  ctx.add(DATA_PROVIDER, {
    key: PENDING_RUN_INPUTS_KEY,
    fetcher: async (_params, signal): Promise<PendingRunInputRead> => {
      const generation = connectionGeneration();
      if (!generation) throw new GenerationRetiredError("pending_inputs_read");
      const pending = await runtimeClient().requests.list(undefined, signal).autoPagingToArray();
      if (connectionGeneration() !== generation)
        throw new GenerationRetiredError("pending_inputs_read");
      return {
        generation,
        items: pending.map((request): PendingRunInput => ({
          sessionId: request.sessionId,
          itemId: request.itemId,
          childRunId: request.runId === request.rootRunId ? null : request.runId,
          ...(request.kind === "approval"
            ? {
                type: "approval",
                tool: {
                  name: request.options.proposal.tool.name,
                  source: request.options.proposal.tool,
                },
              }
            : { type: "question", prompt: request.prompt }),
        })),
      };
    },
  });
  registerApprovalPolicyDataProviders(ctx, runtimeClient, connectionGeneration);
}

export function registerApprovalPolicyDataProviders(
  ctx: Contributor,
  runtimeClient: () => FlameClient,
  connectionGeneration: () => RuntimeConnectionGeneration | null,
): void {
  async function readPolicy<T>(
    generation: RuntimeConnectionGeneration,
    read: (client: FlameClient) => Promise<T>,
  ): Promise<T> {
    if (connectionGeneration() !== generation) throw new GenerationRetiredError("approval_read");
    const value = await read(runtimeClient());
    if (connectionGeneration() !== generation) throw new GenerationRetiredError("approval_read");
    return value;
  }
  ctx.add(DATA_PROVIDER, {
    key: APPROVAL_MODE_KEY,
    fetcher: (params, signal) =>
      readPolicy(requiredParams<RuntimeConnectionGeneration>(APPROVAL_MODE_KEY, params), (client) =>
        client.approval.getMode(signal),
      ),
  });
  ctx.add(DATA_PROVIDER, {
    key: SESSION_APPROVAL_MODE_KEY,
    fetcher: (params, signal) => {
      const { generation, sessionId } = requiredParams<SessionApprovalModeQuery>(
        SESSION_APPROVAL_MODE_KEY,
        params,
      );
      return readPolicy(generation, (client) =>
        client.approval.getSessionMode(asSessionId(sessionId), signal),
      );
    },
  });
  ctx.add(DATA_PROVIDER, {
    key: APPROVAL_RULES_KEY,
    fetcher: async (params, signal) => {
      const query = requiredParams<ApprovalRulesQuery>(APPROVAL_RULES_KEY, params);
      return readPolicy(query.generation, (client) =>
        client.rules.list({ sessionId: query.sessionId }, signal).autoPagingToArray(),
      );
    },
  });
}
