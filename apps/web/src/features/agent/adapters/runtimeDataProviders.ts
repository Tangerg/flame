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
  type ApprovalRuleSummary,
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
      const pending = await runtimeClient().interrupts.list(undefined, signal).autoPagingToArray();
      if (connectionGeneration() !== generation) throw new GenerationRetiredError("pending_inputs_read");
      return {
        generation,
        items: pending.flatMap(({ sessionId, rootRunId, interrupts }) =>
          interrupts.map(({ itemId, runId, ...interrupt }): PendingRunInput => ({
            sessionId,
            itemId,
            childRunId: runId === rootRunId ? null : runId,
            ...(interrupt.type === "question"
              ? {
                  type: interrupt.type,
                  prompt: interrupt.payload.question.fields[0]?.prompt ?? "",
                }
              : {
                  type: interrupt.type,
                  tool: {
                    name: interrupt.payload.tool.name,
                    title: interrupt.payload.tool.title,
                    category: interrupt.payload.tool.category,
                  },
                }),
          })),
        ),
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
    read: (approval: FlameClient["approval"]) => Promise<T>,
  ): Promise<T> {
    if (connectionGeneration() !== generation) throw new GenerationRetiredError("approval_read");
    const value = await read(runtimeClient().approval);
    if (connectionGeneration() !== generation) throw new GenerationRetiredError("approval_read");
    return value;
  }
  ctx.add(DATA_PROVIDER, {
    key: APPROVAL_MODE_KEY,
    fetcher: (params, signal) =>
      readPolicy(requiredParams<RuntimeConnectionGeneration>(APPROVAL_MODE_KEY, params), (approval) =>
        approval.getMode(signal),
      ),
  });
  ctx.add(DATA_PROVIDER, {
    key: SESSION_APPROVAL_MODE_KEY,
    fetcher: (params, signal) => {
      const { generation, sessionId } = requiredParams<SessionApprovalModeQuery>(
        SESSION_APPROVAL_MODE_KEY,
        params,
      );
      return readPolicy(generation, (approval) =>
        approval.getSessionMode(asSessionId(sessionId), signal),
      );
    },
  });
  ctx.add(DATA_PROVIDER, {
    key: APPROVAL_RULES_KEY,
    fetcher: async (params, signal) => {
      const query = requiredParams<ApprovalRulesQuery>(APPROVAL_RULES_KEY, params);
      return (
        await readPolicy(query.generation, (approval) =>
          approval.listRules(query.sessionId ? asSessionId(query.sessionId) : undefined, signal),
        )
      ).rules.map((rule): ApprovalRuleSummary => ({
        id: rule.id,
        scope: rule.scope,
        tool: { ...rule.tool },
        modelName: rule.modelName,
        stale: rule.stale,
        subject: rule.subject,
        dir: rule.dir,
        decision: rule.decision,
      }));
    },
  });
}
