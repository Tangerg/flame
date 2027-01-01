import type { Contributor } from "@/extensions/definePlugin";
import { DATA_PROVIDER, requiredParams } from "@/extensions/dataProvider";
import { asSessionId, type FlameClient } from "@flame/runtime-client";
import type { Request } from "@flame/runtime-client/wire";
import type { RuntimeConnectionGeneration } from "@/features/connection/public/services";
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
} from "@/features/agent/application/approvalPolicyQueries";
import {
  AGENT_SESSIONS_KEY,
  AGENT_SESSION_SUMMARY_KEY,
} from "@/features/agent/application/session/sessionQueries";
import { readRuntimeSessionSummaries, readRuntimeSessionSummary } from "./runtimeSessionSummary";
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
  registerPendingInputDataProvider(ctx, runtimeClient, connectionGeneration);
  registerApprovalPolicyDataProviders(ctx, runtimeClient, connectionGeneration);
}

export function registerPendingInputDataProvider(
  ctx: Contributor,
  runtimeClient: () => FlameClient,
  connectionGeneration: () => RuntimeConnectionGeneration | null,
): void {
  ctx.add(DATA_PROVIDER, {
    key: PENDING_RUN_INPUTS_KEY,
    follows: ["requests"],
    fetcher: async (_params, signal): Promise<PendingRunInputRead> => {
      const { generation, value: pending } = await readWithin(
        connectionGeneration,
        "pending_inputs_read",
        () => runtimeClient().requests.list(undefined, signal).autoPagingToArray(),
      );
      return { generation, items: pending.map(pendingRunInput) };
    },
  });
}

function pendingRunInput(request: Request): PendingRunInput {
  const { sessionId, itemId, runId, rootRunId } = request;
  const place = { sessionId, itemId, childRunId: runId === rootRunId ? null : runId };
  if (request.kind === "question") {
    const { asker, fields } = request.options;
    // Without questions there is a message that asks for consent.
    return { ...place, type: "question", prompt: asker?.message || fields[0]!.prompt };
  }
  if (request.kind !== "approval") return { ...place, type: request.kind };
  const { tool, title, targetLabel } = request.options.proposal;
  // Only a built-in tool names what it acts on; the label of others is their own name.
  const target = tool.origin === "builtin" && targetLabel !== tool.name ? targetLabel : undefined;
  return { ...place, type: "approval", tool: { name: tool.name, title, source: tool }, target };
}

// An answer that comes after its connection is gone can already be out of date.
async function readWithin<T>(
  connectionGeneration: () => RuntimeConnectionGeneration | null,
  owner: string,
  read: () => Promise<T>,
) {
  const generation = connectionGeneration();
  if (!generation) throw new GenerationRetiredError(owner);
  const value = await read();
  if (connectionGeneration() !== generation) throw new GenerationRetiredError(owner);
  return { generation, value };
}

export function registerApprovalPolicyDataProviders(
  ctx: Contributor,
  runtimeClient: () => FlameClient,
  connectionGeneration: () => RuntimeConnectionGeneration | null,
): void {
  const readPolicy = async <T>(read: (client: FlameClient) => Promise<T>) =>
    (await readWithin(connectionGeneration, "approval_read", () => read(runtimeClient()))).value;
  ctx.add(DATA_PROVIDER, {
    key: APPROVAL_MODE_KEY,
    follows: ["policy"],
    fetcher: (_params, signal) => readPolicy((client) => client.approval.getMode(signal)),
  });
  ctx.add(DATA_PROVIDER, {
    key: SESSION_APPROVAL_MODE_KEY,
    follows: ["policy"],
    fetcher: (params, signal) =>
      readPolicy((client) =>
        client.approval.getSessionMode(
          asSessionId(requiredParams<string>(SESSION_APPROVAL_MODE_KEY, params)),
          signal,
        ),
      ),
  });
  ctx.add(DATA_PROVIDER, {
    key: APPROVAL_RULES_KEY,
    follows: ["policy"],
    fetcher: (params, signal) =>
      readPolicy((client) =>
        client.rules
          .list(requiredParams<ApprovalRulesQuery>(APPROVAL_RULES_KEY, params), signal)
          .autoPagingToArray(),
      ),
  });
}
