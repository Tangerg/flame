import type { DraftPart } from "@/features/agent/public/contentBlock";
import type { AgentDependencies } from "@/features/agent/application/agentDependencies";
import { selectInputTarget } from "./inputTarget";
import { steerRunningTurn } from "./steering";
import type { AgentInputSettlement } from "./inputSubmission";

export function submitAgentInput(
  agentAccess: AgentDependencies,
  sessionId: string,
  input: DraftPart[],
  rowKey?: string,
): Promise<AgentInputSettlement> | null {
  const session = agentAccess.view.getSession(sessionId);
  if (!session?.actions || input.length === 0) return null;
  if (agentAccess.commands.current().isEditingSession(sessionId)) return null;
  const target = selectInputTarget(session);
  if (target.kind === "blocked") return null;
  if (target.kind === "steer") {
    return steerRunningTurn(agentAccess, { ...target, sessionId, input });
  }
  return session.actions.send(input, rowKey);
}

export async function submitCapturedAgentInput(
  agentAccess: AgentDependencies,
  sessionId: string,
  input: DraftPart[],
  signal: AbortSignal,
): Promise<AgentInputSettlement> {
  signal.throwIfAborted();
  const submission = submitAgentInput(agentAccess, sessionId, input);
  if (!submission) throw new Error("source session is not ready to accept input");
  return submission;
}
