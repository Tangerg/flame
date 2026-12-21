import { useCallback } from "react";
import { useAgentDependencies } from "../agentContext";
import { type AgentRuntimeGateway } from "../runtimeGateway";
import { createSessionInWorkspace, type CreateSessionOptions } from "./createSession";
import { editAgentSession } from "./editSession";
import { reportSessionError } from "./reportSessionError";
import { forkSession } from "./forkSession";

export function useCreateSession() {
  const agent = useAgentDependencies();
  return useCallback(
    (options: CreateSessionOptions) => createSessionInWorkspace(agent, options),
    [agent],
  );
}

export function useSetSessionModel() {
  const agent = useAgentDependencies();
  return useCallback(
    async (input: Parameters<AgentRuntimeGateway["setSessionModel"]>[0]) => {
      const owner = agent.commands.current();
      try {
        await editAgentSession(owner, input.sessionId, () => agent.runtime.setSessionModel(input));
      } catch (error) {
        if (owner.isCurrent()) reportSessionError(agent.notifications, "model", error);
      }
    },
    [agent],
  );
}

export function useSessionFork() {
  const agent = useAgentDependencies();
  return {
    preview: useCallback(
      (id: string, signal?: AbortSignal) => {
        const owner = agent.commands.current();
        return owner.run(() => agent.runtime.previewSessionFork(id, signal));
      },
      [agent],
    ),
    listWorktrees: useCallback(
      (workspaceId: string, signal?: AbortSignal) => {
        const owner = agent.commands.current();
        return owner.run(() => agent.runtime.listAvailableTaskWorktrees(workspaceId, signal));
      },
      [agent],
    ),
    confirm: useCallback(
      (request: Parameters<AgentRuntimeGateway["forkSession"]>[0]) =>
        forkSession(agent, request, "caller"),
      [agent],
    ),
  };
}
