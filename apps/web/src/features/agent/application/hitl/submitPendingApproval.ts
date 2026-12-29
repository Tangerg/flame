import type { AgentDependencies } from "@/features/agent/application/agentDependencies";
import type { ApprovalDecision } from "@/features/agent/domain/hitl";
import { selectOpenRequests } from "@/features/agent/application/view/openRequests";

export function submitPendingApproval(
  agent: AgentDependencies,
  decision: ApprovalDecision,
): boolean {
  const sessionId = agent.state.getActiveSessionId();
  const entry = agent.view.getSession(sessionId);
  if (!entry) return false;
  let found = false;
  for (const request of selectOpenRequests(entry.view).values()) {
    if (request.kind !== "approval") continue;
    found = true;
    if (agent.answers.state(sessionId, request.id) !== "unsubmitted") continue;
    const actions = agent.approvalActions.find(request.id);
    if (!actions) return agent.answers.stage(request, { decision });
    if (decision === "allow") {
      actions.approve();
    } else {
      actions.decline();
    }
    return true;
  }
  return found;
}
