import { type AgentDependencies } from "@/features/agent/application/agentDependencies";
import { type Rule } from "@/features/agent/application/approvalPolicyQueries";
import { type SetApprovalModeRequest, type Policy } from "@flame/runtime-client/wire";

type ApprovalActions = Pick<AgentDependencies, "commands" | "runtime">;

export function setApprovalMode(
  agentAccess: ApprovalActions,
  request: SetApprovalModeRequest,
): Promise<Policy> {
  const owner = agentAccess.commands.current();
  return owner.serializeApprovalMode(() =>
    owner.run(() => agentAccess.runtime.setApprovalMode(request)),
  );
}

export function forgetRules(
  agentAccess: ApprovalActions,
  rules: readonly Pick<Rule, "id" | "version">[],
): Promise<void> {
  const owner = agentAccess.commands.current();
  const runtime = agentAccess.runtime;
  return owner.serializeApprovalRules(async () => {
    for (const { id, version } of rules) {
      await owner.run(() => runtime.forgetApprovalRule(id, version));
      owner.assertCurrent();
    }
  });
}
