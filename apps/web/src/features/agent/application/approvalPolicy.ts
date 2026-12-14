import { type AgentDependencies } from "@/features/agent/application/agentDependencies";
import { type ApprovalRuleSummary } from "@/features/agent/application/approvalPolicyQueries";
import {
  APPROVAL_MODE_KEY,
  APPROVAL_RULES_KEY,
  SESSION_APPROVAL_MODE_KEY,
} from "@/features/agent/application/approvalPolicyQueries";
import { type ApprovalMode, type ApprovalModeResult } from "@flame/runtime-client/wire";
import { replaceCachedRead } from "@/lib/queryClient";

import { type AgentCommandOwner } from "@/features/agent/application/agentCommandOwner";
type ApprovalActions = Pick<AgentDependencies, "commands" | "runtime">;

export function setApprovalMode(
  agentAccess: ApprovalActions,
  mode: ApprovalMode,
): Promise<ApprovalModeResult> {
  return changeMode(agentAccess, () => agentAccess.runtime.setApprovalMode(mode));
}

export function setPlanMode(
  agentAccess: ApprovalActions,
  sessionId: string,
  enabled: boolean,
): Promise<void> {
  return changeMode(agentAccess, () => agentAccess.runtime.setPlanMode(sessionId, enabled));
}

function changeMode<T>(agentAccess: ApprovalActions, execute: () => Promise<T>): Promise<T> {
  const owner = agentAccess.commands.current();
  return owner.serializeApprovalMode(async () => {
    try {
      return await owner.settle(execute());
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
  rules: readonly Pick<ApprovalRuleSummary, "id" | "decision">[],
): Promise<void> {
  const owner = agentAccess.commands.current();
  const runtime = agentAccess.runtime;
  return owner.serializeApprovalRules(async () => {
    try {
      for (const { id, decision } of rules) {
        await owner.settle(runtime.forgetApprovalRule(id, decision));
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
