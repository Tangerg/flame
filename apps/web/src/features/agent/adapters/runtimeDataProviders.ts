import { type Contributor } from "@/extensions/definePlugin";
import { DATA_PROVIDER, requiredParams } from "@/extensions/dataProvider";
import { asSessionId, type FlameClient } from "@flame/runtime-client";
import {
  APPROVAL_MODE_KEY,
  APPROVAL_RULES_KEY,
  SESSION_APPROVAL_MODE_KEY,
  type ApprovalRulesQuery,
  type ApprovalRuleSummary,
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
  registerApprovalPolicyDataProviders(ctx, runtimeClient);
}

export function registerApprovalPolicyDataProviders(
  ctx: Contributor,
  runtimeClient: () => FlameClient,
): void {
  ctx.add(DATA_PROVIDER, {
    key: APPROVAL_MODE_KEY,
    fetcher: (_params, signal) => runtimeClient().approval.getMode(signal),
  });
  ctx.add(DATA_PROVIDER, {
    key: SESSION_APPROVAL_MODE_KEY,
    fetcher: (params, signal) =>
      runtimeClient().approval.getSessionMode(
        asSessionId(requiredParams<string>(SESSION_APPROVAL_MODE_KEY, params)),
        signal,
      ),
  });
  ctx.add(DATA_PROVIDER, {
    key: APPROVAL_RULES_KEY,
    fetcher: async (params, signal) => {
      const query = requiredParams<ApprovalRulesQuery>(APPROVAL_RULES_KEY, params);
      return (
        await runtimeClient().approval.listRules(
          query.sessionId ? asSessionId(query.sessionId) : undefined,
          signal,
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
