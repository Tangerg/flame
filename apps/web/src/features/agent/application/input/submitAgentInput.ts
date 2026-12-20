import type { DraftPart } from "@/features/agent/public/contentBlock";
import { type AgentDependencies } from "@/features/agent/application/agentDependencies";
import { type AgentRunStartOptions } from "@/features/agent/public/runOptions";
import { selectCurrentRootRun } from "@/features/agent/application/view/runTree";
import { steerRunningTurn } from "./steering";
import { type AgentInputSettlement } from "./inputSubmission";

export function submitAgentInput(
  agentAccess: AgentDependencies,
  sessionId: string,
  input: DraftPart[],
  options: AgentRunStartOptions = {},
): Promise<AgentInputSettlement> | null {
  const session = agentAccess.view.getSession(sessionId);
  if (!session?.send || input.length === 0 || session.openingCommands.length) return null;
  if (agentAccess.commands.current().isEditingSession(sessionId)) return null;
  const root = selectCurrentRootRun(session.view);
  if (root?.status === "waiting") return null;
  if (root?.status === "running") {
    if (!root.actions.steer.allowed || !root.actions.steer.condition || !session.view.historyId)
      return null;
    return steerRunningTurn(agentAccess, {
      sessionId,
      runId: root.id,
      condition: root.actions.steer.condition.token,
      historyId: session.view.historyId,
      input,
    });
  }
  return session.send(input, options);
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
