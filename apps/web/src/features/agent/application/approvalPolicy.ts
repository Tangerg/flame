import { type AgentDependencies } from "@/features/agent/application/agentDependencies";
import { type Rule } from "@/features/agent/application/approvalPolicyQueries";
import {
  APPROVAL_MODE_KEY,
  APPROVAL_RULES_KEY,
  SESSION_APPROVAL_MODE_KEY,
} from "@/features/agent/application/approvalPolicyQueries";
import {
  type SetApprovalModeRequest,
  type SetPlanModeRequest,
  type EffectiveMode,
  type Policy,
} from "@flame/runtime-client/wire";
import { replaceCachedRead } from "@/lib/queryClient";

import { type AgentCommandOwner } from "@/features/agent/application/agentCommandOwner";
type ApprovalActions = Pick<AgentDependencies, "commands" | "runtime">;

export function setApprovalMode(
  agentAccess: ApprovalActions,
  request: SetApprovalModeRequest,
): Promise<Policy> {
  return changeMode(agentAccess, () => agentAccess.runtime.setApprovalMode(request));
}

export function setPlanMode(
  agentAccess: ApprovalActions,
  request: SetPlanModeRequest,
): Promise<EffectiveMode> {
  return changeMode(agentAccess, () => agentAccess.runtime.setPlanMode(request));
}

function changeMode<T>(agentAccess: ApprovalActions, execute: () => Promise<T>): Promise<T> {
  const owner = agentAccess.commands.current();
  return owner.serializeApprovalMode(async () => {
    try {
      return await owner.run(execute);
    } finally {
      await Promise.all([
        refreshPolicy(owner, APPROVAL_MODE_KEY),
        refreshPolicy(owner, SESSION_APPROVAL_MODE_KEY),
      ]);
    }
  });
}

export function forgetRules(
  agentAccess: ApprovalActions,
  rules: readonly Pick<Rule, "id" | "version">[],
): Promise<void> {
  const owner = agentAccess.commands.current();
  const runtime = agentAccess.runtime;
  return owner.serializeApprovalRules(async () => {
    try {
      for (const { id, version } of rules) {
        await owner.run(() => runtime.forgetApprovalRule(id, version));
        owner.assertCurrent();
      }
    } finally {
      void refreshPolicy(owner, APPROVAL_RULES_KEY);
    }
  });
}

function refreshPolicy(owner: AgentCommandOwner, queryKey: string): Promise<void> | undefined {
  return owner.isCurrent() ? replaceCachedRead({ queryKey: [queryKey] }) : undefined;
}
